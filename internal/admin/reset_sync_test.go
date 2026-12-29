package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
)

type blockingMailer struct {
	entered   chan struct{}
	release   chan struct{}
	completed atomic.Int32
}

func (m *blockingMailer) Send(ctx context.Context, _ []string, _, _ string) error {
	close(m.entered)
	select {
	case <-m.release:
		m.completed.Add(1)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TestPasswordReset_SendCompletesBeforeHandlerReturns (umlaut-02c, ADR 0072):
// Lambda freezes instances after the handler returns, so password-reset mail must be sent BEFORE
// responding — never in a post-response goroutine.
func TestPasswordReset_SendCompletesBeforeHandlerReturns(t *testing.T) {
	ctx := context.Background()
	ids := identitytest.Service(memory.New())
	root, err := ids.Bootstrap(ctx, "root", "a long enough passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if err = ids.SetEmail(ctx, root, root.ID, "root@example.org"); err != nil {
		t.Fatal(err)
	}
	mailer := &blockingMailer{entered: make(chan struct{}), release: make(chan struct{})}
	h := admin.New(ids, nil, nil, admin.WithPasswordReset(mailer, "https://cms.example.org"), admin.WithResetFloor(10*time.Millisecond))

	done := make(chan *httptestResponse, 1)
	go func() {
		rec := send(t, h, http.MethodPost, "/admin/password-reset", url.Values{"login": {"root"}})
		done <- &httptestResponse{code: rec.Code}
	}()

	select {
	case <-mailer.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("mailer.Send was not started")
	}
	// While Send is still blocked on release, ServeHTTP must NOT have returned.
	select {
	case <-done:
		t.Fatal("ServeHTTP returned before mailer.Send finished (post-response goroutine still present)")
	case <-time.After(50 * time.Millisecond):
	}
	close(mailer.release)
	select {
	case res := <-done:
		if res.code != http.StatusOK {
			t.Fatalf("status = %d, want 200", res.code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ServeHTTP did not return after Send completed")
	}
	if mailer.completed.Load() != 1 {
		t.Fatalf("completed sends = %d, want 1 before response", mailer.completed.Load())
	}
}

type httptestResponse struct{ code int }

func TestPasswordReset_HoldsMinimumResponseFloorAlike(t *testing.T) {
	ctx := context.Background()
	ids := identitytest.Service(memory.New())
	root, err := ids.Bootstrap(ctx, "root", "a long enough passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if err = ids.SetEmail(ctx, root, root.ID, "root@example.org"); err != nil {
		t.Fatal(err)
	}
	mails := make(outbox, 4)
	floor := 100 * time.Millisecond
	h := admin.New(ids, nil, nil, admin.WithPasswordReset(mails, "https://cms.example.org"), admin.WithResetFloor(floor))

	for _, login := range []string{"nobody-at-all", "root"} {
		start := time.Now()
		rec := send(t, h, http.MethodPost, "/admin/password-reset", url.Values{"login": {login}})
		elapsed := time.Since(start)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", login, rec.Code)
		}
		if elapsed < floor {
			t.Errorf("response for %s took %v, shorter than floor %v", login, elapsed, floor)
		}
	}
}
