# redis_db

A small Redis-style server built to learn Go. It uses TCP, RESP, and an in-memory string store with key expiration.

## Run it

Requires Go 1.26.3 or later.

```sh
go run ./server.go
```

In another terminal, connect with `redis-cli`.

```sh
redis-cli -p 7379 PING
redis-cli -p 7379 SET greeting hello EX 60
redis-cli -p 7379 GET greeting
redis-cli -p 7379 TTL greeting
```

`SET` accepts `EX` for seconds and `PX` for milliseconds. Data lives in memory and is lost when the server exits.

Use `-host`, `-port`, and `-shutdown-timeout` to override the defaults of `0.0.0.0`, `7379`, and `5s`.

```sh
go run ./server.go -host 127.0.0.1 -port 6380 -shutdown-timeout 2s
```

Run the tests with `go test -race ./...`. See [ARCHITECTURE.md](ARCHITECTURE.md) for a walkthrough of request handling, expiration, and shutdown.
