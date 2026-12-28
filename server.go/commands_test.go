package main

import (
	"testing"
	"time"
)

func TestStringCommandsAndExpiration(t *testing.T) {
	db := newStore()
	start := time.Unix(1, 0)
	now := start
	db.now = func() time.Time { return now }

	for _, step := range []struct {
		elapsed time.Duration
		command []interface{}
		want    string
	}{
		{0, []interface{}{"GET", "key"}, "$-1\r\n"},
		{0, []interface{}{"TTL", "key"}, ":-2\r\n"},
		{0, []interface{}{"set", "key", "value", "ex", "2"}, "+OK\r\n"},
		{0, []interface{}{"TTL", "key"}, ":2\r\n"},
		{time.Second, []interface{}{"get", "key"}, "$5\r\nvalue\r\n"},
		{time.Second, []interface{}{"SET", "key", "bad", "PX", "0"}, "-ERR invalid expire time in 'set' command\r\n"},
		{time.Second, []interface{}{"TTL", "key"}, ":1\r\n"},
		{2 * time.Second, []interface{}{"GET", "key"}, "$-1\r\n"},
		{2 * time.Second, []interface{}{"SET", "key", "", "PX", "250"}, "+OK\r\n"},
		{2 * time.Second, []interface{}{"GET", "key"}, "$0\r\n\r\n"},
		{2 * time.Second, []interface{}{"TTL", "key"}, ":0\r\n"},
		{2250 * time.Millisecond, []interface{}{"TTL", "key"}, ":-2\r\n"},
		{3 * time.Second, []interface{}{"SET", "key", "old", "EX", "1"}, "+OK\r\n"},
		{3 * time.Second, []interface{}{"SET", "key", "new"}, "+OK\r\n"},
		{5 * time.Second, []interface{}{"TTL", "key"}, ":-1\r\n"},
		{5 * time.Second, []interface{}{"GET", "key"}, "$3\r\nnew\r\n"},
	} {
		now = start.Add(step.elapsed)
		if reply := db.commandReply(step.command); reply != step.want {
			t.Errorf("command %v after %v returned %q, want %q", step.command, step.elapsed, reply, step.want)
		}
	}
}
