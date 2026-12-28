package main

import (
	"container/list"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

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

func newStore() *store {
	return &store{entries: make(map[string]entry), now: time.Now}
}

func (db *store) commandReply(value interface{}) string {
	frame, ok := value.([]interface{})
	if !ok || len(frame) == 0 {
		return "-ERR expected a command array\r\n"
	}
	name, ok := frame[0].(string)
	if !ok {
		return "-ERR expected a command name\r\n"
	}
	args := make([]string, len(frame)-1)
	for i, value := range frame[1:] {
		arg, ok := value.(string)
		if !ok {
			return "-ERR expected a string argument\r\n"
		}
		args[i] = arg
	}

	name = strings.ToLower(name)
	switch name {
	case "ping":
		if len(args) == 0 {
			return "+PONG\r\n"
		}
	case "get", "ttl":
		if len(args) == 1 {
			return db.readKey(name, args[0])
		}
	case "set":
		if len(args) >= 2 {
			return db.setKey(args[0], args[1], args[2:])
		}
	default:
		return "-ERR unknown command\r\n"
	}
	return "-ERR wrong number of arguments for '" + name + "' command\r\n"
}

func (db *store) readKey(command, key string) string {
	db.mu.Lock()
	item, found := db.entries[key]
	var remaining time.Duration
	if found && !item.expiresAt.IsZero() {
		remaining = item.expiresAt.Sub(db.now())
		if remaining <= 0 {
			db.removeExpired(key, item)
			found = false
		}
	}
	db.mu.Unlock()

	if command == "get" {
		if !found {
			return "$-1\r\n"
		}
		return "$" + strconv.Itoa(len(item.value)) + "\r\n" + item.value + "\r\n"
	}
	if !found {
		return ":-2\r\n"
	}
	if item.expiresAt.IsZero() {
		return ":-1\r\n"
	}
	seconds := (remaining.Milliseconds() + 500) / 1000
	return ":" + strconv.FormatInt(seconds, 10) + "\r\n"
}

func (db *store) setKey(key, value string, options []string) string {
	var expiration time.Duration
	if len(options) > 0 {
		if len(options) != 2 {
			return "-ERR syntax error\r\n"
		}
		var unit time.Duration
		switch strings.ToLower(options[0]) {
		case "ex":
			unit = time.Second
		case "px":
			unit = time.Millisecond
		default:
			return "-ERR syntax error\r\n"
		}
		amount, err := strconv.ParseInt(options[1], 10, 64)
		if err != nil || amount > math.MaxInt64/int64(unit) {
			return "-ERR value is not an integer or out of range\r\n"
		}
		if amount <= 0 {
			return "-ERR invalid expire time in 'set' command\r\n"
		}
		expiration = time.Duration(amount) * unit
	}

	db.mu.Lock()
	item := entry{value: value}
	previous := db.entries[key]
	if expiration > 0 {
		item.expiresAt = db.now().Add(expiration)
		item.expirationNode = previous.expirationNode
		if item.expirationNode == nil {
			item.expirationNode = db.expiring.PushBack(key)
		}
	} else if previous.expirationNode != nil {
		db.expiring.Remove(previous.expirationNode)
	}
	db.entries[key] = item
	db.mu.Unlock()
	return "+OK\r\n"
}
