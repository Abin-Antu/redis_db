package main

import (
	"context"
	"net"
	"sync"
	"time"
)

const shutdownTimeout = 5 * time.Second

func serve(ctx context.Context, listener net.Listener, drainTimeout time.Duration) error {
	// Closing the listener wakes Accept when a signal cancels the context.
	stopAccepting := context.AfterFunc(ctx, func() { listener.Close() })

	db := newStore()
	expirationCtx, stopExpiration := context.WithCancel(ctx)
	var workers sync.WaitGroup
	workers.Go(func() { db.runExpiration(expirationCtx) })

	var clientsMu sync.Mutex
	clients := make(map[net.Conn]struct{})
	var acceptErr error
	for ctx.Err() == nil {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() == nil {
				acceptErr = err
			}
			break
		}
		if ctx.Err() != nil {
			conn.Close()
			break
		}

		clientsMu.Lock()
		clients[conn] = struct{}{}
		clientsMu.Unlock()
		workers.Go(func() {
			defer func() {
				clientsMu.Lock()
				delete(clients, conn)
				clientsMu.Unlock()
			}()
			handleClient(conn, db)
		})
	}
	stopAccepting()
	listener.Close()
	stopExpiration()

	// Wake idle readers now and let handlers write replies for buffered commands
	// until the shared deadline. A timed-out write makes the handler close its connection.
	now := time.Now()
	writeDeadline := now.Add(drainTimeout)
	clientsMu.Lock()
	for conn := range clients {
		if err := conn.SetWriteDeadline(writeDeadline); err != nil {
			conn.Close()
			continue
		}
		if err := conn.SetReadDeadline(now); err != nil {
			conn.Close()
		}
	}
	clientsMu.Unlock()
	workers.Wait()
	return acceptErr
}
