package forms

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Submission is one filled in form.
type Submission struct {
	ID        string
	Form      string
	CreatedAt time.Time
	Data      map[string]any
}

// Store keeps submissions.
type Store interface {
	// Add stores a submission and gives it an ID.
	Add(ctx context.Context, s Submission) (Submission, error)
	// List returns the submissions of a form, newest first.
	List(ctx context.Context, form string) ([]Submission, error)
	// Purge removes the submissions of a form made before the given time.
	Purge(ctx context.Context, form string, before time.Time) error
}

type memoryStore struct {
	mu   sync.Mutex
	next int
	all  []Submission
}

// NewMemoryStore keeps submissions until the process ends.
func NewMemoryStore() Store { return &memoryStore{} }

func (m *memoryStore) Add(_ context.Context, s Submission) (Submission, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	s.ID = strconv.Itoa(m.next)
	m.all = append(m.all, s)
	return s, nil
}

func (m *memoryStore) List(_ context.Context, form string) ([]Submission, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Submission
	for _, s := range slices.Backward(m.all) {
		if s.Form == form {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *memoryStore) Purge(_ context.Context, form string, before time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.all = slices.DeleteFunc(m.all, func(s Submission) bool { return s.Form == form && s.CreatedAt.Before(before) })
	return nil
}
