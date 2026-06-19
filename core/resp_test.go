package core_test

import (
	"testing"

	"github.com/Abin-Antu/redis_db/core"
)

func TestSimpleString(t *testing.T) {
	cases := map[string]string{
		"+ok\r\n": "ok",
	}
	for k, v := range cases {
		value, _ := core.Decode([]byte(k))
		if v != value {
			t.Fail()
		}
	}

}

func TestError(t *testing.T) {
	cases := map[string]string{
		"-Error message\r\n ": "Error message",
	}

	for k, v := range cases {
		value, _ := core.Decode([]byte(k))
		if v != value {
			t.Fatalf("it this worn")
		}

	}

}
