package content

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Publish, unpublish, restore and discard are read-modify-write operations. Each waits for the write
// lock, so a concurrent write cannot be lost between its read and its write.
func TestPublishUnpublishRestoreDiscard_WaitForTheWriteLock(t *testing.T) {
	s := newService(t)
	rec, err := s.Create(t.Context(), "articles", map[string]any{"title": "First"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	ops := map[string]func(){
		"publish":   func() { _, _ = s.Publish(t.Context(), "articles", rec.ID) },
		"unpublish": func() { _, _ = s.Unpublish(t.Context(), "articles", rec.ID) },
		"restore":   func() { _, _ = s.Restore(t.Context(), "articles", rec.ID, 1) },
		"discard":   func() { _, _ = s.Discard(t.Context(), "articles", rec.ID) },
	}

	s.writeMu.Lock()
	done := make(chan string, len(ops))
	for name, op := range ops {
		go func() {
			op()
			done <- name
		}()
	}
	select {
	case name := <-done:
		s.writeMu.Unlock()
		t.Fatalf("%s returned while another write held the lock", name)
	case <-time.After(100 * time.Millisecond):
	}
	s.writeMu.Unlock()
	for range ops {
		<-done
	}
}

type busyLocker struct{}

func (busyLocker) Lock(context.Context) (func(), error) { return nil, ErrBusy }

// A write that cannot take the shared lock changes nothing and leaves the process lock free.
func TestSharedLock_BusyRefusesTheWrite(t *testing.T) {
	s := newService(t)
	s.SetLocker(busyLocker{})
	for range 2 {
		if _, err := s.Create(t.Context(), "articles", map[string]any{"title": "x"}); !errors.Is(err, ErrBusy) {
			t.Fatalf("Create = %v, want ErrBusy", err)
		}
	}
}
