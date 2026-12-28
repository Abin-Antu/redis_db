# redis_db

A small Redis-style database built to learn Go. The server parses the Redis Serialization Protocol (RESP) over TCP, handles concurrent clients, and expires keys in the background. Data is stored in memory and is lost when the server exits.

## Quick start

Install Go 1.26.3 or later and have `redis-cli` available to try the examples.

```sh
git clone https://github.com/Abin-Antu/redis_db.git
cd redis_db
go run ./server.go/
```

Run these commands in a second terminal.

```sh
redis-cli -p 7379 PING                       # PONG
redis-cli -p 7379 SET greeting hello EX 60   # OK
redis-cli -p 7379 GET greeting               # hello
redis-cli -p 7379 TTL greeting               # seconds remaining
```

## Supported commands

| Command | Behavior |
| --- | --- |
| `PING` | Checks the connection. |
| `SET key value [EX seconds\|PX milliseconds]` | Stores a string with an optional expiration. |
| `GET key` | Reads a string. Missing or expired keys return null. |
| `TTL key` | Reports seconds remaining, `-1` for a key with no expiration, or `-2` for a missing or expired key. |

## Configuration

| Flag | Default | Purpose |
| --- | --- | --- |
| `-host` | `0.0.0.0` | TCP address to bind. |
| `-port` | `7379` | TCP port. Use `0` to let the OS choose. |
| `-shutdown-timeout` | `5s` | Time allowed to finish sending replies after shutdown starts. |

```sh
go run ./server.go/ -host 127.0.0.1 -port 6380 -shutdown-timeout 2s
```

## Development

Run the tests with `go test -race ./...`. See [ARCHITECTURE.md](ARCHITECTURE.md) for a walkthrough of request handling, expiration, and graceful shutdown.
