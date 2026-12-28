package main

import (
	"context"
	"time"
)

const (
	expirationInterval  = 100 * time.Millisecond
	expirationBatchSize = 20
)

func (db *store) runExpiration(ctx context.Context) {
	ticker := time.NewTicker(expirationInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			db.expireBatch(expirationBatchSize)
		}
	}
}

func (db *store) expireBatch(limit int) {
	db.mu.Lock()
	defer db.mu.Unlock()

	now := db.now()
	// Move live keys to the back so later passes reach every expiring key.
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
}

// removeExpired removes a key from both collections while db.mu is held.
func (db *store) removeExpired(key string, item entry) {
	delete(db.entries, key)
	db.expiring.Remove(item.expirationNode)
}
