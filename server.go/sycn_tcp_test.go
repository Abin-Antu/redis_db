package main

import (
	"bufio"
	"io"
	"net"
	"testing"
	"time"

	"github.com/Abin-Antu/redis_db/core"
)

func TestPingReply(t *testing.T) {
	for _, name := range []string{"PING", "ping"} {
		value, _, err := core.DecodeOne([]byte("*1\r\n$4\r\n" + name + "\r\n"))
		if err != nil {
			t.Fatal(err)
		}
		if reply := commandReply(value); reply != "+PONG\r\n" {
			t.Errorf("reply to %s = %q, want +PONG", name, reply)
		}
	}
}

func TestHandleClientSplitAndPipelinedPing(t *testing.T) {
	server, client := net.Pipe()
	defer client.Close()
	go handleClient(server)
	if err := client.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}

	for _, part := range []string{"*1\r\n$4\r\nPI", "NG\r\n*1\r\n$4\r\nPING\r\n"} {
		if _, err := io.WriteString(client, part); err != nil {
			t.Fatal(err)
		}
	}

	reader := bufio.NewReader(client)
	for i := 0; i < 2; i++ {
		reply, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if reply != "+PONG\r\n" {
			t.Fatalf("reply %d = %q, want +PONG", i+1, reply)
		}
	}
}
