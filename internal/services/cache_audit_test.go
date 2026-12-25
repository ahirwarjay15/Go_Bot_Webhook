package services

import (
	"testing"
	"time"
)

func TestCacheEvictsExpiredOrder(t *testing.T) {
	linkCacheMu.Lock()
	for i := 0; i < 1500; i++ {
		linkCacheOrder = append(linkCacheOrder, "expired")
	}
	linkCache["expired"] = cacheEntry{expires: time.Now().Add(-time.Second)}
	linkCacheMu.Unlock()
	cacheSet("valid", "fixture")
	linkCacheMu.Lock()
	defer linkCacheMu.Unlock()
	if len(linkCacheOrder) > linkCacheMaxEntries {
		t.Fatal(len(linkCacheOrder))
	}
}
