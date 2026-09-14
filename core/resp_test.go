package core_test

import (
	"reflect"
	"testing"

	"github.com/Abin-Antu/redis_db/core"
)

func TestSimpleString(t *testing.T) {
	cases := map[string]string{
		"+ok\r\n": "ok",
		"+OK\r\n": "OK",
	}
	for k, v := range cases {
		value, err := core.Decode([]byte(k))
		if err != nil {
			t.Fatalf("Decode(%q): %v", k, err)
		}
		if v != value {
			t.Fatalf("Decode(%q) = %v, want %v", k, value, v)
		}
	}
}

func TestError(t *testing.T) {
	cases := map[string]string{
		"-Error message\r\n": "Error message",
	}
	for k, v := range cases {
		value, err := core.Decode([]byte(k))
		if err != nil {
			t.Fatalf("Decode(%q): %v", k, err)
		}
		if v != value {
			t.Fatalf("Decode(%q) = %v, want %v", k, value, v)
		}
	}
}

func TestInt(t *testing.T) {
	cases := map[string]int64{
		":0\r\n":     0,
		":1000\r\n":  1000,
		":-1\r\n":    -1,
		":+42\r\n":   42,
	}
	for k, v := range cases {
		value, err := core.Decode([]byte(k))
		if err != nil {
			t.Fatalf("Decode(%q): %v", k, err)
		}
		if v != value {
			t.Fatalf("Decode(%q) = %v, want %v", k, value, v)
		}
	}
}

func TestBulkString(t *testing.T) {
	cases := map[string]interface{}{
		"$5\r\nhello\r\n": "hello",
		"$0\r\n\r\n":      "",
		"$-1\r\n":         nil,
	}
	for k, v := range cases {
		value, err := core.Decode([]byte(k))
		if err != nil {
			t.Fatalf("Decode(%q): %v", k, err)
		}
		if !reflect.DeepEqual(v, value) {
			t.Fatalf("Decode(%q) = %#v, want %#v", k, value, v)
		}
	}
}

func TestArray(t *testing.T) {
	value, err := core.Decode([]byte("*0\r\n"))
	if err != nil {
		t.Fatalf("Decode empty array: %v", err)
	}
	arr, ok := value.([]interface{})
	if !ok || len(arr) != 0 {
		t.Fatalf("Decode(*0) = %#v, want empty []interface{}", value)
	}

	cases := map[string]interface{}{
		"*-1\r\n": nil,
		"*2\r\n$5\r\nhello\r\n$5\r\nworld\r\n": []interface{}{"hello", "world"},
		"*3\r\n:1\r\n:2\r\n:3\r\n":             []interface{}{int64(1), int64(2), int64(3)},
		"*2\r\n+OK\r\n$-1\r\n":                 []interface{}{"OK", nil},
	}
	for k, v := range cases {
		value, err := core.Decode([]byte(k))
		if err != nil {
			t.Fatalf("Decode(%q): %v", k, err)
		}
		if !reflect.DeepEqual(v, value) {
			t.Fatalf("Decode(%q) = %#v, want %#v", k, value, v)
		}
	}
}
