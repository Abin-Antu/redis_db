package main

import (
	"testing"
	"time"
)

func TestExpireBatchVisitsKeysAcrossPasses(t *testing.T) {
	db := newStore()
	now := time.Unix(1, 0)
	db.now = func() time.Time { return now }
	db.setKey("live", "value", []string{"EX", "10"})
	db.setKey("first", "value", []string{"EX", "1"})
	db.setKey("second", "value", []string{"EX", "1"})
	db.setKey("permanent", "value", nil)

	now = now.Add(time.Second)
	db.expireBatch(2)
	if _, found := db.entries["first"]; found {
		t.Fatal("first expired key is still stored")
	}
	if _, found := db.entries["second"]; !found {
		t.Fatal("first pass examined more than two keys")
	}

	db.expireBatch(2)
	if _, found := db.entries["second"]; found {
		t.Fatal("second expired key is still stored")
	}
	for _, key := range []string{"live", "permanent"} {
		if _, found := db.entries[key]; !found {
			t.Errorf("unexpired key %q was removed", key)
		}
	}
	if count := db.expiring.Len(); count != 1 {
		t.Errorf("tracked expiration count = %d, want 1", count)
	}
}

func TestExpirationTrackingFollowsUpdatesAndPassiveDeletion(t *testing.T) {
	db := newStore()
	now := time.Unix(1, 0)
	db.now = func() time.Time { return now }
	db.setKey("extended", "old", []string{"EX", "1"})
	db.setKey("extended", "new", []string{"EX", "10"})
	db.setKey("cleared", "old", []string{"EX", "1"})
	db.setKey("cleared", "new", nil)
	db.setKey("passive", "old", []string{"EX", "1"})

	now = now.Add(time.Second)
	if reply := db.readKey("get", "passive"); reply != "$-1\r\n" {
		t.Fatalf("GET passive = %q, want null", reply)
	}
	if count := db.expiring.Len(); count != 1 {
		t.Fatalf("tracked expiration count = %d, want 1", count)
	}
	db.expireBatch(20)
	for _, key := range []string{"extended", "cleared"} {
		if item, found := db.entries[key]; !found || item.value != "new" {
			t.Errorf("updated key %q was not retained", key)
		}
	}
}
