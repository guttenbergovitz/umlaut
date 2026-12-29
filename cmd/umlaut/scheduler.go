package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

const localScheduleInterval = 5 * time.Second

// scheduleLoop is the local single-process due-work runner (ADR 0073, amending ADR 0046 for Lambda).
// Each run also retries pending public copies (ADR 0070).
// It runs once at start-up for overdue items and then every interval. It is never started on Lambda,
// where an EventBridge rule invokes the worker Lambda every minute.
type scheduleLoop struct {
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func startScheduleLoop(parent context.Context, svc *content.Service, interval time.Duration) *scheduleLoop {
	if interval <= 0 {
		interval = localScheduleInterval
	}
	ctx, cancel := context.WithCancel(parent)
	l := &scheduleLoop{cancel: cancel}
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		runOnce := func() {
			if _, err := svc.ApplyDueSchedules(ctx, time.Now().UTC(), 50); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "scheduled publication tick failed", "err", err)
			}
			if err := svc.ReconcilePublic(ctx); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "retry of pending public copies failed", "err", err)
			}
		}
		runOnce()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runOnce()
			}
		}
	}()
	return l
}

// Stop cancels the loop and waits for the goroutine to exit, so shutdown leaks no goroutines.
func (l *scheduleLoop) Stop() {
	l.cancel()
	l.wg.Wait()
}
