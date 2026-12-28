package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/Abin-Antu/redis_db/config"
	"github.com/Abin-Antu/redis_db/core"
)

func handleClient(conn net.Conn, db *store) {
	defer conn.Close()

	// Keep partial frames across reads and bound the buffer per client.
	var buffer [4096]byte
	buffered := 0
	for {
		n, readErr := conn.Read(buffer[buffered:])
		pending := buffer[:buffered+n]
		for len(pending) > 0 {
			value, consumed, err := core.DecodeOne(pending)
			if errors.Is(err, core.ErrIncomplete) {
				break
			}
			if err != nil {
				io.WriteString(conn, "-ERR invalid RESP command\r\n")
				return
			}
			if _, err := io.WriteString(conn, db.commandReply(value)); err != nil {
				return
			}
			pending = pending[consumed:]
		}
		if readErr != nil {
			return
		}
		if len(pending) == len(buffer) {
			io.WriteString(conn, "-ERR command too large\r\n")
			return
		}
		buffered = copy(buffer[:], pending)
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	address := net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("listening on %s", listener.Addr())

	if err := serve(ctx, listener, shutdownTimeout); err != nil {
		log.Fatal(err)
	}
}
