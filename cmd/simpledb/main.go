package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/luigitni/simpledb/conn"
	"github.com/luigitni/simpledb/db"
)

const (
	port = ":8765"
)

// 生命周期接口
type hook interface {
	// 启动
	OnStart() error
	// 结束
	OnEnd() error
}

var hooks []hook

func main() {

	for _, h := range hooks {
		if err := h.OnStart(); err != nil {
			fmt.Printf("error starting hook: %s", err)
			os.Exit(1)
		}
	}

	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	for _, h := range hooks {
		h.OnEnd()
	}
	fmt.Println("shutting down...")
}

func run() error {
	db, err := db.NewDB()
	defer db.Close()

	if err != nil {
		return err
	}

	// 响应中断
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	ctx, canc := context.WithCancel(context.Background())
	go func() {
		if err := conn.Listen(ctx, port, db); err != nil {
			fmt.Fprintf(os.Stderr, "connection error: %s\n", err)
			// 向中断队列推送
			quit <- syscall.SIGTERM
		}
	}()

	// 等待
	<-quit
	canc()

	return nil
}
