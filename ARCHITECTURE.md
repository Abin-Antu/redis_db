# Redis DB architecture

This Go server accepts Redis-style commands over TCP and stores string values in memory. A useful reading order is [the TCP entry point](server.go/sycn_tcp.go#L52), [the RESP decoder](core/resp.go#L114), [the command handler](server.go/commands.go#L29), and [the expiration worker](server.go/expiration.go#L13).

## Server components

```mermaid
flowchart LR
    A[Client A] <--> HA[Connection goroutine A]
    B[Client B] <--> HB[Connection goroutine B]
    L["main<br/>TCP listener on 0.0.0.0:7379"] -->|accept and start| HA
    L -->|accept and start| HB

    HA -->|decode and dispatch requests| R["Request path<br/>core.DecodeOne → commandReply"]
    HB -->|decode and dispatch requests| R
    R -->|PING| P[Return PONG]
    R -->|SET| W["setKey<br/>Write value and optional deadline"]
    R -->|GET or TTL| G["readKey<br/>Look up key and check deadline"]

    L -->|start| T["Expiration goroutine<br/>100 ms ticker"]
    T -->|each tick| E["expireBatch<br/>Check up to 20 expiring keys"]

    W --> S
    G --> S
    E --> S
    subgraph DB[Shared in-memory store]
        S[sync.Mutex]
        S --> M["entries map<br/>Key → value, deadline, list element"]
        S --> Q["expiring list<br/>Keys with deadlines"]
        M -.->|entry points to its list element| Q
    end
```

Each client handler owns its connection and 4 KiB request buffer. The request path runs inside that handler's goroutine. All handlers and the expiration goroutine share the same store, whose mutex protects both the map and the expiration list. [TCP server](server.go/sycn_tcp.go) · [Commands and store](server.go/commands.go)

## Request and reply flow

```mermaid
sequenceDiagram
    participant C as TCP client
    participant H as handleClient
    participant D as core.DecodeOne
    participant R as commandReply
    participant S as Shared store

    C->>H: First chunk of SET session abc EX 10
    H->>D: Decode buffered bytes
    D-->>H: ErrIncomplete
    Note over H: Keep the partial request in the buffer
    C->>H: Remaining bytes of the request
    H->>D: Decode the complete RESP frame
    D-->>H: Command array and number of bytes consumed
    H->>R: Dispatch SET with key session and value abc
    R->>S: Lock, store value and deadline, track key, unlock
    R-->>H: RESP simple string +OK
    H-->>C: Write reply on the same connection
    Note over H: Advance past the frame and process any pipelined requests
```

`EX` takes seconds and `PX` takes milliseconds. A plain `SET` overwrites the value and clears its deadline. `GET` returns a bulk string or RESP null. `TTL` returns remaining seconds, `-1` for a key with no deadline, or `-2` for a missing or expired key. [RESP decoder](core/resp.go) · [Command dispatch](server.go/commands.go)

## Expiration flow

```mermaid
flowchart TD
    subgraph Passive[Passive expiration on GET or TTL]
        P1[Acquire store mutex and look up key] --> P2{Key exists?}
        P2 -->|No| P5[Unlock and return missing reply]
        P2 -->|Yes| P3{Deadline reached?}
        P3 -->|Yes| P4[Remove key from map and expiration list]
        P4 --> P5
        P3 -->|No deadline or still live| P6[Unlock and return value or TTL]
    end

    subgraph Active[Active expiration in the background]
        A1[100 ms tick] --> A2[Acquire store mutex and read current time]
        A2 --> A3[Budget is the smaller of 20 and the current list length]
        A3 --> A4{Any checks left?}
        A4 -->|Yes| A5[Look up the key at the front of the list]
        A5 --> A6{Deadline reached?}
        A6 -->|Yes| A7[Remove key from map and expiration list]
        A6 -->|No| A8[Move key to back of list]
        A7 --> A9[Use one check]
        A8 --> A9
        A9 --> A4
        A4 -->|No| A10[Unlock and wait for the next tick]
    end
```

For a two-check example, start with `[A, B, C]` where `A` is live and `B` has expired. Checking `A` rotates the list to `[B, C, A]`. Checking `B` deletes it and leaves `[C, A]`. The next pass starts with `C`. A `GET` or `TTL` can remove an expired key before the background worker reaches it. [Expiration worker](server.go/expiration.go) · [Expiration tests](server.go/expiration_test.go)

## Read the implementation in order

### 1. Start the listener and share the store

`main` parses `-host` and `-port`, which default to `config.Host` and `config.Port`. It calls `net.Listen` with that address and passes the listener to `serve`. `serve` creates the store once, starts `runExpiration` as a background goroutine, and enters the accept loop. For each connection, `workers.Go` starts a goroutine that calls `handleClient(conn, db)` using the same `db` pointer as the other clients.

The main goroutine can go back to `Accept` as soon as it starts the handler. A client waiting on `conn.Read` holds up its own handler. The store mutex comes into play when a command accesses shared data. [Server startup](server.go/sycn_tcp.go#L52) · [Accept loop](server.go/shutdown.go#L12) · [Address configuration](config/main.go)

### 2. Follow a TCP read into the RESP decoder

At the top of `handleClient`, `buffered` is the number of bytes left over from the previous read. A new read fills the space after those bytes.

```go
n, readErr := conn.Read(buffer[buffered:])
pending := buffer[:buffered+n]
```

For `SET session abc EX 10`, the request on the wire is shown below using `\r\n` to make each carriage return and line feed visible.

```text
*5\r\n$3\r\nSET\r\n$7\r\nsession\r\n$3\r\nabc\r\n$2\r\nEX\r\n$2\r\n10\r\n
```

`*5` tells `DecodeOne` to call `readArray` and decode five elements. Each `$` leads to `readBulkString`, which reads the declared number of bytes and checks the trailing CRLF. The decoded result is `[]interface{}{"SET", "session", "abc", "EX", "10"}`. Here, `session` is the key and `abc` is the value. `DecodeOne` also reports how many bytes the complete frame occupied.

- With a **split request**, `ErrIncomplete` breaks the inner loop. `copy(buffer[:], pending)` moves the leftover bytes to the start of the buffer for the next read.
- With **pipelined requests**, `pending = pending[consumed:]` moves to the next frame after the current reply is written. Both replies go back over the same connection in request order.
- A **malformed frame** gets a RESP error and the handler returns. A frame that fills all 4 KiB without completing gets a `command too large` error. `defer conn.Close()` closes the connection when the handler returns.

[Connection handler](server.go/sycn_tcp.go#L18) · [Bulk strings](core/resp.go#L58) · [Arrays](core/resp.go#L85)

### 3. Dispatch the command and understand the replies

`commandReply` checks that the frame is a nonempty array and that its arguments are strings. It converts the command name to lowercase before the `switch`, so `SET` and `set` follow the same branch. It leaves key names and values as supplied. [Dispatcher](server.go/commands.go#L29)

| Input | Function | Example wire reply |
|---|---|---|
| `PING` | `commandReply` | `+PONG\r\n` |
| `SET session abc EX 10` | `setKey` | `+OK\r\n` |
| `GET session` while the key is live | `readKey` | `$3\r\nabc\r\n` |
| `GET session` after expiration | `readKey` | `$-1\r\n` |
| `TTL session` with roughly 8 seconds left | `readKey` | `:8\r\n` |
| `TTL session` after a plain `SET session abc` | `readKey` | `:-1\r\n` |
| `TTL session` after expiration | `readKey` | `:-2\r\n` |

The leading reply byte is part of RESP. `+` starts a simple string, `$` starts a bulk string or null bulk reply, `:` starts an integer, and `-` starts an error. After dispatch finishes, `handleClient` writes the returned string to the socket. [Reply construction](server.go/commands.go#L67) · [Socket write](server.go/sycn_tcp.go#L36)

### 4. See why the store has a map and a list

```go
type entry struct {
	value          string
	expiresAt      time.Time
	expirationNode *list.Element
}

type store struct {
	mu       sync.Mutex
	entries  map[string]entry
	expiring list.List
	now      func() time.Time
}
```

The `entries` map answers “what value and deadline belong to this key?” The `expiring` list answers “which key should the background worker check next?” An entry with a deadline points to its list element so it can remove that element directly. Each expiring key has one list element. A key without a deadline has a zero `expiresAt` and a `nil` `expirationNode`.

`setKey` validates the expiration option before taking the mutex. It holds the mutex while changing the map and the list together.

| What `SET` does | What happens to expiration tracking |
|---|---|
| Writes a new deadline to a key that had none | Adds the key to the back of the list. |
| Replaces an existing deadline | Keeps the same list element and writes the new deadline to the map. |
| Writes a value with a plain `SET` after a timed `SET` | Removes the list element and stores the value with no deadline. |

For `SET session abc EX 10`, the code computes `db.now().Add(10 * time.Second)` in effect. `db.now` is `time.Now` during normal use. Tests provide their own clock so they can move across the deadline instantly. [Store types](server.go/commands.go#L12) · [SET implementation](server.go/commands.go#L96)

### 5. See how the two expiration paths cooperate

**Passive expiration.** `readKey` locks the store, looks up the key, and subtracts `db.now()` from its deadline. When the result is zero or negative, `removeExpired` deletes the map entry and its list element before the lock is released. `GET` then returns null, and `TTL` returns `-2`. For a live key with a deadline, `TTL` rounds the remaining time to the nearest whole second, so a key with 250 ms left can still be read even though `TTL` returns `0`. [Lookup and TTL](server.go/commands.go#L67)

**Active expiration.** `runExpiration` starts a 100 ms ticker. On a tick, `expireBatch` locks the same store and reads the clock once. It checks at most the smaller of 20 and the list length at the start of the pass.

```go
for range min(limit, db.expiring.Len()) {
	node := db.expiring.Front()
	key := node.Value.(string)
	item := db.entries[key]
	if now.Before(item.expiresAt) {
		db.expiring.MoveToBack(node)
		continue
	}
	db.removeExpired(key, item)
}
```

Imagine `[A, B, C]` holds the keys for `apple`, `banana`, and `cherry`, with `B` already expired. With a two-check budget, `A` takes the first slot and moves to the back. `B` takes the second slot and is removed. `C` is first in the next pass. The fixed budget limits how many keys the worker checks while holding the mutex. The 100 ms interval is how often a pass can start. A key deep in the list can wait for several passes, while `GET` and `TTL` enforce its deadline as soon as a client accesses it. [Ticker and batch loop](server.go/expiration.go#L8)

### 6. Follow a graceful shutdown

`signal.NotifyContext` cancels the server context when the process receives `SIGINT` (usually Ctrl+C) or `SIGTERM`. A callback closes the listening socket, which wakes the main goroutine if it is blocked in `Accept`. The expiration worker also receives cancellation and stops its ticker. [Signal handling](server.go/sycn_tcp.go#L52) · [Listener lifecycle](server.go/shutdown.go#L12) · [Expiration worker](server.go/expiration.go#L13)

`serve` tracks accepted connections in a map protected by `clientsMu`. During shutdown it sets an immediate read deadline to wake idle handlers and a shared write deadline based on `-shutdown-timeout`, which defaults to five seconds. A handler can finish complete requests already in its buffer. If the buffer ends in a partial request, the handler's next read ends at the deadline. If a client stops reading replies, the write deadline lets its handler exit and close the connection. `workers.Wait()` waits for all handlers and the expiration worker before `serve` returns. [Connection drain](server.go/shutdown.go#L49)

### 7. Follow it in the tests

| Test | What to look for |
|---|---|
| [`TestHandleClientSplitAndPipelinedPing`](server.go/sycn_tcp_test.go#L26) | The first write ends halfway through `PING`. The second finishes it and includes another request. The client reads two replies. |
| [`TestClientsShareStore`](server.go/sycn_tcp_test.go#L52) | One connection writes a value containing binary bytes. A separate connection reads it back from the same store. |
| [`TestStringCommandsAndExpiration`](server.go/commands_test.go#L8) | A fake clock advances across deadlines to check `EX`, `PX`, missing keys, and plain `SET` clearing an expiration. |
| [`TestExpireBatchVisitsKeysAcrossPasses`](server.go/expiration_test.go#L8) | The test inspects the map directly after each pass so the assertion itself cannot trigger passive cleanup. |
| [`TestExpirationTrackingFollowsUpdatesAndPassiveDeletion`](server.go/expiration_test.go#L40) | Extending or clearing a deadline preserves the updated value, and passive expiration removes the list element. |
| [`TestServeDrainsBufferedRepliesOnShutdown`](server.go/shutdown_test.go#L13) | Cancellation closes the listener and an idle connection. A second connection receives both of its buffered replies before it closes. |
| [`TestServeShutsDownWhenClientStopsReading`](server.go/shutdown_test.go#L45) | A client leaves its reply unread. The write deadline allows the server to shut down anyway. |

Run the suite with `go test -race ./...`. To follow a request in a debugger, start at `handleClient`, step into `core.DecodeOne`, and then follow `commandReply` into either `setKey` or `readKey`.
