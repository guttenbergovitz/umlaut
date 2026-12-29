package webhook

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

const (
	defaultLocalConcurrency = 2
	defaultLocalQueueSize   = 256
	defaultMaxAttempts      = 4
)

var defaultBackoffs = []time.Duration{250 * time.Millisecond, 500 * time.Millisecond, time.Second}

// ErrLocalQueueFull is reported when the bounded local webhook queue cannot accept more work.
var ErrLocalQueueFull = errors.New("local webhook queue is full")

// LocalOptions tunes the bounded in-process worker pool.
type LocalOptions struct {
	Concurrency int
	QueueSize   int
	MaxAttempts int
	Backoff     []time.Duration
	Client      *http.Client
	Now         func() time.Time
}

type workItem struct {
	target     Target
	deliveryID string
	body       []byte
	createdAt  time.Time
	event      string
}

// Local is the bounded in-process ChangeNotifier used on SQLite and memory (ADR 0074). It has a fixed
// worker count and bounded queue, drains in-flight work on Close and never spawns per-event goroutines.
type Local struct {
	set         *Set
	history     HistoryStore
	backoffs    []time.Duration
	maxAttempts int
	client      *http.Client
	now         func() time.Time

	cancel context.CancelFunc
	jobs   chan workItem

	mu       sync.RWMutex
	isClosed bool
	wg       sync.WaitGroup
	closeOne sync.Once
}

var _ content.ChangeNotifier = (*Local)(nil)

// NewLocal starts the fixed worker pool. Call Close before process exit to drain and stop goroutines.
func NewLocal(ctx context.Context, set *Set, history HistoryStore, opts LocalOptions) *Local {
	if opts.Concurrency <= 0 {
		opts.Concurrency = defaultLocalConcurrency
	}
	if opts.QueueSize <= 0 {
		opts.QueueSize = defaultLocalQueueSize
	}
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = defaultMaxAttempts
	}
	if len(opts.Backoff) == 0 {
		opts.Backoff = defaultBackoffs
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: defaultRequestTimeout}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	ctx, cancel := context.WithCancel(ctx)
	l := &Local{
		set: set, history: history, backoffs: opts.Backoff, maxAttempts: opts.MaxAttempts,
		client: opts.Client, now: opts.Now, cancel: cancel, jobs: make(chan workItem, opts.QueueSize),
	}
	l.wg.Add(opts.Concurrency)
	for range opts.Concurrency {
		go l.worker(ctx)
	}
	return l
}

// NotifyPublicChange enqueues one delivery per matching target without making any HTTP call itself.
func (l *Local) NotifyPublicChange(ctx context.Context, ev content.PublicChange) error {
	targets := l.set.TargetsFor(ev)
	if len(targets) == 0 {
		return nil
	}
	body, err := payloadBytes(ev)
	if err != nil {
		return err
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.isClosed {
		return ErrLocalQueueFull
	}
	var fullErr error
	for _, t := range targets {
		now := l.now().UTC()
		item := workItem{target: t, deliveryID: NewDeliveryID(now), body: body, createdAt: now, event: ev.Event}
		select {
		case l.jobs <- item:
		default:
			fullErr = errors.Join(fullErr, ErrLocalQueueFull)
			_ = l.recordHistory(ctx, Delivery{
				ID: item.deliveryID, At: item.createdAt, Webhook: t.Name, Event: ev.Event,
				Status: StatusFailed, Attempts: 0, LastError: redactForTarget(ErrLocalQueueFull.Error(), t),
			})
		}
	}
	return fullErr
}

func (l *Local) worker(ctx context.Context) {
	defer l.wg.Done()
	for item := range l.jobs {
		l.runJob(ctx, item)
	}
}

func (l *Local) runJob(ctx context.Context, item workItem) {
	for attempt := 1; attempt <= l.maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return
		}
		sendErr := postOnce(ctx, l.client, item.target, item.body, item.deliveryID)
		if sendErr == nil {
			_ = l.recordHistory(ctx, Delivery{
				ID: item.deliveryID, At: item.createdAt, Webhook: item.target.Name, Event: item.event,
				Status: StatusDelivered, Attempts: attempt,
			})
			return
		}
		status := StatusRetrying
		if attempt >= l.maxAttempts {
			status = StatusFailed
		}
		_ = l.recordHistory(ctx, Delivery{
			ID: item.deliveryID, At: item.createdAt, Webhook: item.target.Name, Event: item.event,
			Status: status, Attempts: attempt, LastError: redactForTarget(sendErr.Error(), item.target),
		})
		if status == StatusFailed {
			return
		}
		backoff := l.backoffs[min(attempt-1, len(l.backoffs)-1)]
		timer := time.NewTimer(backoff)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return
		}
	}
}

func (l *Local) recordHistory(ctx context.Context, d Delivery) error {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := l.history.RecordDelivery(cctx, d); err != nil {
		return err
	}
	return nil
}

// Close stops accepting new deliveries, drains queued items and waits for workers to exit or ctx to end.
func (l *Local) Close(ctx context.Context) error {
	l.closeOne.Do(func() {
		l.mu.Lock()
		l.isClosed = true
		close(l.jobs)
		l.mu.Unlock()
	})
	done := make(chan struct{})
	go func() {
		l.wg.Wait()
		l.cancel()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		l.cancel()
		<-done
		return ctx.Err()
	}
}
