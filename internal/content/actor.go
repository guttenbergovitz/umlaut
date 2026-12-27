package content

import "context"

type actorKey struct{}

// WithActor names who is writing, for the history (ADR 0011). The name is what history shows.
func WithActor(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, actorKey{}, name)
}

// Actor is the writer named on ctx, or empty when the write has none.
func Actor(ctx context.Context) string {
	name, _ := ctx.Value(actorKey{}).(string)
	return name
}
