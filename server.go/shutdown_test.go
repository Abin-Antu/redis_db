package main

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

func TestServeDrainsBufferedRepliesOnShutdown(t *testing.T) {
	listener, cancel, done := startPipeServer(t, shutdownTimeout)
	idle := listener.connect(t)
	active := listener.connect(t)
	const ping = "*1\r\n$4\r\nPING\r\n"
	if _, err := io.WriteString(active, ping+ping); err != nil {
		t.Fatal(err)
	}

	cancel()
	select {
	case <-listener.closed:
	case <-time.After(3 * time.Second):
		t.Fatal("listener did not close after cancellation")
	}
	if _, err := idle.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("read from idle connection = %v, want EOF", err)
	}
	const want = "+PONG\r\n+PONG\r\n"
	replies := make([]byte, len(want))
	if _, err := io.ReadFull(active, replies); err != nil {
		t.Fatal(err)
	}
	if string(replies) != want {
		t.Fatalf("replies = %q, want %q", replies, want)
	}
	if _, err := active.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("read after buffered replies = %v, want EOF", err)
	}
	waitForShutdown(t, done)
}

func TestServeShutsDownWhenClientStopsReading(t *testing.T) {
	listener, cancel, done := startPipeServer(t, 25*time.Millisecond)
	client := listener.connect(t)
	if _, err := io.WriteString(client, "*1\r\n$4\r\nPING\r\n"); err != nil {
		t.Fatal(err)
	}

	// net.Pipe writes block until the peer reads. Leave the PONG unread.
	cancel()
	waitForShutdown(t, done)
	if _, err := client.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("read after shutdown = %v, want EOF", err)
	}
}

func startPipeServer(t *testing.T, drainTimeout time.Duration) (*pipeListener, context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	listener := &pipeListener{incoming: make(chan net.Conn), closed: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- serve(ctx, listener, drainTimeout) }()
	return listener, cancel, done
}

func waitForShutdown(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v on shutdown", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}

type pipeListener struct {
	incoming  chan net.Conn
	closed    chan struct{}
	closeOnce sync.Once
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case <-l.closed:
		return nil, net.ErrClosed
	case conn := <-l.incoming:
		return conn, nil
	}
}

func (l *pipeListener) Close() error {
	l.closeOnce.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return &net.TCPAddr{} }

func (l *pipeListener) connect(t *testing.T) net.Conn {
	t.Helper()
	server, client := net.Pipe()
	t.Cleanup(func() { server.Close() })
	t.Cleanup(func() { client.Close() })
	if err := client.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	select {
	case l.incoming <- server:
	case <-time.After(3 * time.Second):
		t.Fatal("listener did not accept connection")
	}
	return client
}
