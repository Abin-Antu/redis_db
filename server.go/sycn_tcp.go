package main

import (
	"context"
	"errors"
	"flag"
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
	host := flag.String("host", config.Host, "TCP address to bind")
	port := flag.Int("port", config.Port, "TCP port (0 lets the operating system choose)")
	drainTimeout := flag.Duration("shutdown-timeout", shutdownTimeout, "maximum time to drain client replies on shutdown")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatalf("unexpected argument %q", flag.Arg(0))
	}
	if *port < 0 || *port > 65535 {
		log.Fatal("port must be between 0 and 65535")
	}
	if *drainTimeout < 0 {
		log.Fatal("shutdown-timeout must be non-negative")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	address := net.JoinHostPort(*host, strconv.Itoa(*port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("listening on %s", listener.Addr())

	if err := serve(ctx, listener, *drainTimeout); err != nil {
		log.Fatal(err)
	}
}
