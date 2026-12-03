package tenancy

import (
	"path/filepath"
	"testing"
	"time"
)

func TestPoolClosesTenantPoolsNobodyUses(t *testing.T) {
	pool := NewPool(2)
	t.Cleanup(func() { _ = pool.CloseAll() })
	dir := t.TempDir()
	busy := "sqlite:" + filepath.ToSlash(filepath.Join(dir, "busy.sqlite"))
	idle := "sqlite:" + filepath.ToSlash(filepath.Join(dir, "idle.sqlite"))

	for _, dsn := range []string{busy, idle} {
		if _, err := pool.Open(dsn); err != nil {
			t.Fatal(err)
		}
	}
	pool.conns[idle].lastUsed = time.Now().Add(-evictAfter)
	pool.lastSweep = time.Time{}

	if _, err := pool.Open(busy); err != nil {
		t.Fatal(err)
	}
	if pool.Len() != 1 {
		t.Fatalf("%d pools open, want only the one in use", pool.Len())
	}
	if _, ok := pool.conns[busy]; !ok {
		t.Fatal("the pool in use was closed")
	}
}
