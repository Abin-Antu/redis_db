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
	db := newStore()
	for _, name := range []string{"PING", "ping"} {
		value, _, err := core.DecodeOne([]byte("*1\r\n$4\r\n" + name + "\r\n"))
		if err != nil {
			t.Fatal(err)
		}
		if reply := db.commandReply(value); reply != "+PONG\r\n" {
			t.Errorf("reply to %s = %q, want +PONG", name, reply)
		}
	}
}

func TestHandleClientSplitAndPipelinedPing(t *testing.T) {
	server, client := net.Pipe()
	defer client.Close()
	go handleClient(server, newStore())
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

func TestClientsShareStore(t *testing.T) {
	db := newStore()
	connect := func() net.Conn {
		t.Helper()
		server, client := net.Pipe()
		t.Cleanup(func() { client.Close() })
		go handleClient(server, db)
		if err := client.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
			t.Fatal(err)
		}
		return client
	}
	setClient, readClient := connect(), connect()
	for _, step := range []struct {
		client net.Conn
		frame  string
		want   string
	}{
		{setClient, "*3\r\n$3\r\nSET\r\n$3\r\nkey\r\n$4\r\n\x00\r\nX\r\n", "+OK\r\n"},
		{readClient, "*2\r\n$3\r\nGET\r\n$3\r\nkey\r\n", "$4\r\n\x00\r\nX\r\n"},
		{readClient, "*2\r\n$3\r\nTTL\r\n$3\r\nkey\r\n", ":-1\r\n"},
	} {
		if _, err := io.WriteString(step.client, step.frame); err != nil {
			t.Fatal(err)
		}
		reply := make([]byte, len(step.want))
		if _, err := io.ReadFull(step.client, reply); err != nil {
			t.Fatal(err)
		}
		if string(reply) != step.want {
			t.Fatalf("reply to %q = %q, want %q", step.frame, reply, step.want)
		}
	}
}
