package main

import (
	"errors"
	"io"
	"log"
	"net"
	"strconv"
	"strings"

	"github.com/Abin-Antu/redis_db/config"
	"github.com/Abin-Antu/redis_db/core"
)

func commandReply(value interface{}) string {
	args, ok := value.([]interface{})
	if !ok || len(args) == 0 {
		return "-ERR expected a command array\r\n"
	}
	name, ok := args[0].(string)
	if !ok {
		return "-ERR expected a command name\r\n"
	}
	if !strings.EqualFold(name, "PING") {
		return "-ERR unknown command\r\n"
	}
	if len(args) != 1 {
		return "-ERR wrong number of arguments for 'ping' command\r\n"
	}
	return "+PONG\r\n"
}

func handleClient(conn net.Conn) {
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
			if _, err := io.WriteString(conn, commandReply(value)); err != nil {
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
	address := net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	log.Printf("listening on %s", listener.Addr())

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Print(err)
			return
		}
		go handleClient(conn)
	}
}
