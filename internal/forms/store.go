package forms

import (
	"context"
	"errors"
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
	Read      bool
}

// ErrNotFound means the form has no submission with this ID.
var ErrNotFound = errors.New("submission not found")

// Store keeps submissions.
type Store interface {
	// Add stores a submission and gives it an ID.
	Add(ctx context.Context, s Submission) (Submission, error)
	// List returns the submissions of a form, newest first.
	List(ctx context.Context, form string) ([]Submission, error)
	// Purge removes the submissions of a form made before the given time.
	Purge(ctx context.Context, form string, before time.Time) error
	// SetRead marks a submission read or unread.
	SetRead(ctx context.Context, form, id string, read bool) error
	// Delete removes one submission for good.
	Delete(ctx context.Context, form, id string) error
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

func (m *memoryStore) index(form, id string) int {
	return slices.IndexFunc(m.all, func(s Submission) bool { return s.Form == form && s.ID == id })
}

func (m *memoryStore) SetRead(_ context.Context, form, id string, read bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.index(form, id)
	if i < 0 {
		return ErrNotFound
	}
	m.all[i].Read = read
	return nil
}

func (m *memoryStore) Delete(_ context.Context, form, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.index(form, id)
	if i < 0 {
		return ErrNotFound
	}
	m.all = slices.Delete(m.all, i, i+1)
	return nil
}
