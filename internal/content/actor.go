package content

import (
	"context"
	"time"
)

type actorKey struct{}

// WithActor names who is writing, for the history (ADR 0011). The name is what history shows.
func WithActor(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, actorKey{}, name)
}

// Stamp sets the change time and writer of a record about to be stored (ADR 0064). Stores call it.
func Stamp(ctx context.Context, rec *Record) {
	now := time.Now().UTC()
	rec.UpdatedAt, rec.UpdatedBy = &now, Actor(ctx)
}

// Actor is the writer named on ctx, or empty when the write has none.
func Actor(ctx context.Context) string {
	name, _ := ctx.Value(actorKey{}).(string)
	return name
}
