package main

import (
	"fmt"
	"net"
)

func main() {
	conn, err := net.Dial("tcp4", ":8765")
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	conn.Write([]byte("SELECT id FROM user;")) // Select

	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil {
		panic(err)
	}

	fmt.Println(string(buf[:n]))
}
