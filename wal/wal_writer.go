package wal

import (
	"sync"

	"github.com/luigitni/simpledb/file"
	"github.com/luigitni/simpledb/storage"
)

// Write Ahead Log 实现
type WalWriter struct {
	fm           *file.FileManager
	logfile      string
	logpage      *storage.Page
	currentBlock storage.Block
	// 最新的Log Sequence Number（日志序列号）
	latestLSN int
	// 最近保存的日志序列号
	lastSavedLSN int
	sync.Mutex
}

func NewWalWriter(fm *file.FileManager, logfile string) *WalWriter {
	// 计算块数量
	logsize := fm.Size(logfile)

	logpage := storage.NewPage()

	man := &WalWriter{
		fm:           fm,
		logfile:      logfile,
		logpage:      logpage,
		latestLSN:    0,
		lastSavedLSN: 0,
	}

	if logsize == 0 {
		// empty log, create a new one
		man.currentBlock = man.appendNewBlock()
	} else {
		// 读取最新的块到页中
		man.currentBlock = storage.NewBlock(logfile, logsize-1)
		fm.Read(man.currentBlock, logpage)
	}

	return man
}

// flush writes the contents of the WAL page into the currentBlock
// and updates the lastSavedLSN id
func (man *WalWriter) flush() {
	man.fm.Write(man.currentBlock, man.logpage)
	man.lastSavedLSN = man.latestLSN
}

// Flush compares the requested Log Sequence Number
// with the latest that has been flushed to disk.
// If the requested LSN is greater than the latest dumped
// we need to access the disk and flush.
func (man *WalWriter) Flush(lsn int) {
	// 仅在请求的日志序列号大于最近已保存的时候，才需要访问磁盘然后刷新
	if lsn >= man.lastSavedLSN {
		man.flush()
	}
}

func (man *WalWriter) Iterator() *WalIterator {
	man.flush()
	p := iteratorPool.Get().(*storage.Page)
	return newWalIterator(p, man.fm, man.currentBlock)
}

// Append adds a record to the log page.
// If the record does not fit, flushes the current contents into the current block
// and creates a new one to append data to.
// The page writes data starting from the end of the buffer and uses the first file.IntBytes to write an header
// that keeps track of where to prepend new records:
// ------
// head of the buffer -> | recpos | . . . . . . . | existing records | <- end of the buffer
//
//	      ^--------------------^
//	file.IntBytes        value of recpos
//
// when a new record is inserted, its lenght is computed.
// if the record fits, its is prepended at the "recpos" index
// and recpos is updated.
// head of the buffer -> | recpos - sizeof(newRecord) | . . . . . .| sizeof(newRecord) | existing records | <- end of the buffer
//
//	      ^-----------------------------^
//	file.IntBytes               value of recpos
func (man *WalWriter) Append(records []byte) int {
	// 写操作加锁
	man.Lock()
	defer man.Unlock()

	// boundary contains the offset of the most recently added record
	// 从页头读取剩余可用空间
	spaceLeft := man.logpage.GetFixedLen(0, storage.SizeOfOffset).AsOffset()

	// 计算写入占用的空间
	recsize := storage.Offset(len(records))

	// 计算基于长度前缀法写入的内容占用的空间
	bytesneeded := recsize + storage.SizeOfInt

	// if the bytes needed to insert the record, PLUS the page header, are larger than the space left
	// the record won't fit.
	// In this case, flush the current page and move to the next block

	// 如果块剩余空间不足容纳写入的内容，则刷新当前页，并移动到下一个块
	// 此处的 storage.SizeOfOffset 是因为页头部占用了两个字节
	if bytesneeded+storage.SizeOfOffset > spaceLeft {
		man.flush()
		man.currentBlock = man.appendNewBlock()
		spaceLeft = man.logpage.GetFixedLen(0, storage.SizeOfOffset).AsOffset()
	}

	// compute the leading byte from where the record will start
	// 计算写入的其实位置
	recpos := spaceLeft - bytesneeded
	// note that the page is writing data starting from the end of the buffer
	// moving towards the head
	// 将日志内容写入到页中
	man.logpage.WriteRawVarlen(recpos, records)

	// update the header with the new position of the record
	// 更新页头的可用空间
	man.logpage.SetFixedlen(0,
		storage.SizeOfOffset,
		storage.IntegerToFixedLen[storage.Offset](storage.SizeOfOffset, recpos),
	)

	// todo: write the LSN into the record
	// do this when reworking the WAL
	// 序列编号+1
	man.latestLSN++
	return man.latestLSN
}

// appendNewBlock appends a new block-sized array to the logfile via the file manager and returns it's index
// It then writes the size of the block in the page first IntBytes (the page header?)
// We will use the header to keep track of where we are when prepending data to the page.
func (man *WalWriter) appendNewBlock() storage.Block {
	block := man.fm.Append(man.logfile)

	// write the size of the block into the page header
	// 将 block 的大小写入到页头部，占用2字节，即该块可用的空间大小
	man.logpage.SetFixedlen(
		0,
		storage.SizeOfOffset,
		storage.IntegerToFixedLen[storage.Offset](storage.SizeOfOffset, man.fm.BlockSize()),
	)

	// write the logpage into the newly created block
	// 将页内容写入到块对应的文件区域
	man.fm.Write(block, man.logpage)
	return block
}
