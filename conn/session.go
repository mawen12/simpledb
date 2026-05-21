package conn

import (
	"context"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/luigitni/simpledb/sql"
	"github.com/luigitni/simpledb/tx"
)

var currentSessionID int64

// 支持并发，创建64位的sessionId
func nextSessionID() int {
	v := atomic.AddInt64(&currentSessionID, 1)
	return int(v)
}

type sessionState uint8

const (
	sessionStateReady sessionState = iota
	sessionStateInTx
)

type sessionMode uint8

const (
	sessionModeDefault sessionMode = iota
	sessionModeStreamed
)

/*
支持两种事务模式:

	1.显示指定,通过 TCL 控制事务
	2.单请求,SQL过来时开启事务,SQL执行结束时,提交事务
*/
type session struct {
	id int
	db db
	// 会话模式,当 TCL 语句过来时,会更新该状态,内部创建的事务不影响
	// BEGIN -> sessionModeStreamed
	// ROLLBACK/COMMIT -> sessionModeDefault
	mode sessionMode
	// 会话状态,1.当 TCL 语句过来时,会更新该状态 2.没有指定 TCL,但是数据库默认在事务中执行,因此内部会在没有事务时创建一个新事务
	// BEGIN/NewTx -> sessionStateInTx
	// ROLLBACK/COMMIT -> sessionStateReady
	state     sessionState
	currentTx tx.Transaction
}

func (s *session) beginTx() error {
	// 不允许重复事务
	if s.state == sessionStateInTx {
		return fmt.Errorf("transaction already in progress")
	}

	s.mode = sessionModeStreamed
	// 标记为事务中
	s.state = sessionStateInTx
	// 创建一个事务
	s.currentTx = s.db.NewTx()

	return nil
}

// 提交事务
func (s *session) commitTx() error {
	// 事务状态检查
	if s.state != sessionStateInTx {
		return fmt.Errorf("no transaction in progress")
	}

	// 提交事务
	s.currentTx.Commit()

	s.mode = sessionModeDefault
	// 标记为已准备
	s.state = sessionStateReady
	// 清除事务
	s.currentTx = nil

	return nil
}

// 事务回滚
func (s *session) rollbackTx() error {
	// 事务状态检查
	if s.state != sessionStateInTx {
		return fmt.Errorf("no transaction in progress")
	}

	// 回滚事务
	s.currentTx.Rollback()
	s.mode = sessionModeDefault
	// 标记为已准备
	s.state = sessionStateReady
	// 清除事务
	s.currentTx = nil

	return nil
}

// tx 获取该会话上的事务,如果没有则创建一个
func (s *session) tx() tx.Transaction {
	if s.state == sessionStateInTx {
		return s.currentTx
	}

	s.currentTx = s.db.NewTx()
	s.state = sessionStateInTx

	return s.currentTx
}

// 非并发方法
func (s *session) processInput(ctx context.Context, cmd string) (fmt.Stringer, error) {
	switch cmd {
	// 对于 exit 命令，退出当前 session
	case "exit":
		return toStringer("bye!\n"), io.EOF
	default:
		// 记录开始时间，用于测量SQL执行耗时
		start := time.Now()

		// 使用 parse 解析SQL命令字符串
		parser := sql.NewParser(cmd)
		data, err := parser.Parse()
		if err != nil {
			return nil, err
		}

		switch data.Type() {
		// TCL 开始事务
		case sql.CommandTypeTCLBegin:
			if err := s.beginTx(); err != nil {
				return nil, err
			}

			return toStringer("OK\n"), nil
		// TCL 提交事务
		case sql.CommandTypeTCLCommit:
			if err := s.commitTx(); err != nil {
				return nil, err
			}

			return toStringer("OK\n"), nil
		// TCL 回滚
		case sql.CommandTypeTCLRollback:
			if err := s.rollbackTx(); err != nil {
				return nil, err
			}

			return toStringer("OK\n"), nil
		default:
			// 读取/开启事务
			x := s.tx()

			// 执行语句
			res, err := s.db.Exec(x, data)
			if err != nil {
				// 单请求范围
				if s.mode == sessionModeDefault {
					s.rollbackTx()
				}

				return nil, err
			}

			// 单请求范围
			if s.mode == sessionModeDefault {
				s.commitTx()
			}

			return timedResult{
				res:      res,
				duration: time.Since(start),
			}, nil
		}
	}
}
