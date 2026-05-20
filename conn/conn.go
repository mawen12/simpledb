package conn

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/luigitni/simpledb/sql"
	"github.com/luigitni/simpledb/tx"
)

type db interface {
	Exec(x tx.Transaction, cmd sql.Command) (fmt.Stringer, error)
	NewTx() tx.Transaction
}

type toStringer string

func (s toStringer) String() string {
	return string(s)
}

func Listen(ctx context.Context, port string, db db) error {
	l, err := net.Listen("tcp4", port)
	if err != nil {
		return err
	}
	defer l.Close()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			// 等待客户端连接
			conn, err := l.Accept()
			if err != nil {
				return err
			}

			// 异步处理客户端连接
			go handleConn(ctx, conn, db)
		}
	}
}

// handleConn 并发执行
func handleConn(ctx context.Context, conn net.Conn, db db) {
	defer conn.Close()

	// 向客户端打招呼
	greet(conn)

	// 创建 session
	session := session{
		id: nextSessionID(),
		db: db,
	}

	for {
		// 持续读取，直到遇到 ;
		cmd, err := bufio.NewReader(conn).ReadString(';')
		if err != nil {
			fmt.Fprintf(conn, "Error reading command: %s", err)
		}

		// 去除末尾的 ;
		cmd = cmd[:len(cmd)-1]
		// 去除前后空格
		cmd = strings.TrimSpace(cmd)

		// 核心处理
		out, err := session.processInput(ctx, cmd)

		// 处理结果
		if errors.Is(err, io.EOF) { // 读取到末尾，回写输出，断开 session
			fmt.Fprint(conn, out)

			return
		} else if errors.Is(err, sql.ErrInvalidSyntax) { // 非法格式，回写输出，不断开 session
			fmt.Fprint(conn, "Invalid syntax")
		} else if err != nil { // 未知错误，回写输出，断开 session
			fmt.Fprint(conn, err)

			return
		} else { // 正常结果，回写结果
			fmt.Fprint(conn, out)
		}

		// 再次回写 \n>
		fmt.Fprint(conn, "\n> ")
	}
}

func greet(conn net.Conn) {
	const msg = "Hello user! Thanks for using SimpleDB!\n> "
	fmt.Fprint(conn, msg)
}
