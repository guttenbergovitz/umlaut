package content

import (
	"context"
	"strconv"
	"time"
)

// Public change notification events (ADR 0074). Emitted only when the public live state changes.
const (
	ChangePublished   = "record.published"
	ChangeUnpublished = "record.unpublished"
	ChangeRemoved     = "record.removed"
)

// PublicChange is one public-visible transition. Version is the unique monotonic marker of that
// transition; receivers deduplicate repeated deliveries of the same version.
type PublicChange struct {
	Event   string
	Type    string
	ID      string
	Version string
	At      time.Time
	Reason  string
}

// ChangeNotifier is notified after the database commit and outside the content write lock.
// Implementations record their own delivery/handoff failures in their history store; returning an
// error never rolls back or fails the committed content write.
type ChangeNotifier interface {
	NotifyPublicChange(ctx context.Context, change PublicChange) error
}

// SetChangeNotifier registers the change-notification sink. Nil disables notifications.
func (s *Service) SetChangeNotifier(n ChangeNotifier) { s.notifier = n }

func (s *Service) emitChange(ctx context.Context, ev PublicChange) {
	if s.notifier == nil {
		return
	}
	_ = s.notifier.NotifyPublicChange(ctx, ev)
}

func changeVersionString(v int64) string { return strconv.FormatInt(v, 10) }
