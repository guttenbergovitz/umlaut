package content

import (
	"context"
	"fmt"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// ValidationError lists every problem with a record that was refused.
type ValidationError struct {
	Errors []schema.FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Errors))
	for _, fe := range e.Errors {
		parts = append(parts, fe.Error())
	}
	return "invalid record: " + strings.Join(parts, "; ")
}

// Service applies the content model to records.
type Service struct {
	model *schema.Model
	repo  Repository
}

// NewService returns a service that checks records against model and stores them in repo.
func NewService(model *schema.Model, repo Repository) *Service {
	return &Service{model: model, repo: repo}
}

// Create validates data against the collection and stores it as a draft.
func (s *Service) Create(ctx context.Context, typ string, data map[string]any) (Record, error) {
	return s.CreateOwned(ctx, typ, data, "")
}

// CreateOwned creates a record and records owner as its creator (ADR 0078 of the reference).
func (s *Service) CreateOwned(ctx context.Context, typ string, data map[string]any, owner string) (Record, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	if verr := checkData(coll, data); verr != nil {
		return Record{}, verr
	}
	rec := Record{Type: typ, Data: data, CreatedBy: owner}
	if coll.Singleton {
		return s.repo.InsertSingleton(ctx, rec)
	}
	return s.repo.Insert(ctx, rec)
}

// Singleton returns the one record of a singleton type, or ErrNotFound while it has none.
func (s *Service) Singleton(ctx context.Context, typ string) (Record, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	if !coll.Singleton {
		return Record{}, ErrNotSingleton
	}
	recs, err := s.repo.List(ctx, typ)
	if err != nil {
		return Record{}, err
	}
	if len(recs) == 0 {
		return Record{}, ErrNotFound
	}
	return recs[0], nil
}

// Update replaces the data of an existing record. The ID and the published state are
// kept. Data that does not match the model is refused and the stored record is unchanged.
func (s *Service) Update(ctx context.Context, typ, id string, data map[string]any) (Record, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	if verr := checkData(coll, data); verr != nil {
		return Record{}, verr
	}
	rec, err := s.repo.Get(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	rec.Data = data
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// Unpublish returns a record to draft. Admins can still read it.
func (s *Service) Unpublish(ctx context.Context, typ, id string) (Record, error) {
	if _, err := s.collection(typ); err != nil {
		return Record{}, err
	}
	rec, err := s.repo.Get(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	rec.Published = false
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// checkData reports every field that is undefined or does not match the collection.
func checkData(coll schema.Collection, data map[string]any) error {
	var problems []schema.FieldError
	for name := range data {
		if _, ok := coll.Fields[name]; !ok {
			problems = append(problems, schema.FieldError{Field: name, Message: "is not defined in the model"})
		}
	}
	problems = append(problems, coll.Validate(data)...)
	if len(problems) > 0 {
		return &ValidationError{Errors: problems}
	}
	return nil
}

// Get returns one record. With publicOnly set, drafts are reported as ErrNotFound.
func (s *Service) Get(ctx context.Context, typ, id string, publicOnly bool) (Record, error) {
	if _, err := s.collection(typ); err != nil {
		return Record{}, err
	}
	rec, err := s.repo.Get(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	if publicOnly && !rec.Published {
		return Record{}, ErrNotFound
	}
	return rec, nil
}

// Publish marks a record as published.
func (s *Service) Publish(ctx context.Context, typ, id string) (Record, error) {
	if _, err := s.collection(typ); err != nil {
		return Record{}, err
	}
	rec, err := s.repo.Get(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	rec.Published = true
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}

func (s *Service) collection(typ string) (schema.Collection, error) {
	coll, ok := s.model.Collections[typ]
	if !ok {
		return schema.Collection{}, fmt.Errorf("%w: %s", ErrUnknownType, typ)
	}
	return coll, nil
}
