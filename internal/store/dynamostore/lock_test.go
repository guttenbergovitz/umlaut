package dynamostore

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// newAuthStore opens an identity table on the test endpoint; it skips like newTestStore.
func newAuthStore(t *testing.T) *IdentityStore {
	t.Helper()
	store, _ := newTestStore(t)
	ids := NewIdentity(store.api, store.prefix+"_identity")
	if err := ids.EnsureIdentityTable(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ids.DeleteIdentityTable(context.Background()) })
	return ids
}

func TestDynamoRateLimit_CountsConcurrentFailuresAndCompacts(t *testing.T) {
	ids := newAuthStore(t)
	ctx := context.Background()
	now := time.Now()
	rl := NewRateLimitStore(ids, 20, time.Minute, func() time.Time { return now })

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if err := rl.RecordFailure(ctx, "ip|a"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if _, blocked, err := rl.Blocked(ctx, "ip|a"); err != nil || !blocked {
		t.Fatalf("after 20 concurrent failures Blocked = (%v, %v), want true", blocked, err)
	}
	// Past the window, one more failure drops the old ones.
	now = now.Add(2 * time.Minute)
	if err := rl.RecordFailure(ctx, "ip|a"); err != nil {
		t.Fatal(err)
	}
	got, err := rl.loadPruned(ctx, "ip|a", now.Add(-2*time.Minute))
	if err != nil || len(got) != 1 {
		t.Fatalf("stored failures = %d (%v), want 1 after compaction", len(got), err)
	}
}

func TestDynamoWriteLock_ExcludesAndExpires(t *testing.T) {
	ids := newAuthStore(t)
	ctx := context.Background()
	lock := NewWriteLock(ids)
	lock.Wait = 200 * time.Millisecond

	release, err := lock.Lock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, held := lock.Lock(ctx); !errors.Is(held, content.ErrBusy) {
		t.Fatalf("second Lock = %v, want ErrBusy", held)
	}
	release()
	release2, err := lock.Lock(ctx)
	if err != nil {
		t.Fatalf("Lock after release = %v", err)
	}
	release2()

	// A holder that never releases loses the lock when its lease ends.
	lock.Lease = 50 * time.Millisecond
	stale, err := lock.Lock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	lock.Lease = time.Minute
	next, err := lock.Lock(ctx)
	if err != nil {
		t.Fatalf("Lock after the lease ran out = %v", err)
	}
	stale() // must not release the new holder's lock
	if _, held := lock.Lock(ctx); !errors.Is(held, content.ErrBusy) {
		t.Fatalf("stale release freed the lock: %v", held)
	}
	next()
}
