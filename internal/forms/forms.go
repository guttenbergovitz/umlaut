// Package forms defines public forms, takes their submissions and keeps them apart from content
// (ADR 0044, 0059).
package forms

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"net/mail"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// Honeypot is a field a person never sees. Only a program fills it in. No field name may start
// with an underscore, so it cannot collide with one.
const Honeypot = "_hp"

// Form is one declared form. Its fields are checked by the content validator.
type Form struct {
	Key           string
	Message       string
	RetentionDays int
	// Notify lists the addresses each submission is mailed to.
	Notify []string
	Fields schema.Collection
	// Source is the form as the forms file writes it.
	Source string
}

// Set holds the forms of one installation.
type Set struct{ forms map[string]Form }

// Get returns the form with this key.
func (s *Set) Get(key string) (Form, bool) {
	f, ok := s.forms[key]
	return f, ok
}

// Keys returns the form keys in order.
func (s *Set) Keys() []string { return slices.Sorted(maps.Keys(s.forms)) }

var allowed = map[schema.FieldType]bool{
	schema.Text: true, schema.Textarea: true, schema.Number: true, schema.Integer: true, schema.Email: true,
	schema.URL: true, schema.Boolean: true, schema.Date: true, schema.Datetime: true, schema.Select: true,
}

const defaultMessage = "Thank you."

// Load parses a forms file. Each form's fields are loaded as a content type of their own, so they
// follow the same rules as fields of content.
func Load(data []byte) (*Set, error) {
	var file struct {
		Forms map[string]struct {
			Message       string    `yaml:"message"`
			RetentionDays int       `yaml:"retention_days"`
			Notify        []string  `yaml:"notify"`
			Fields        yaml.Node `yaml:"fields"`
		} `yaml:"forms"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("parse forms: %w", err)
	}
	if len(file.Forms) == 0 {
		return nil, errors.New("the forms file declares no forms")
	}
	set := &Set{forms: map[string]Form{}}
	sources := schema.Definitions(data, "forms")
	for _, key := range slices.Sorted(maps.Keys(file.Forms)) {
		def := file.Forms[key]
		if def.RetentionDays <= 0 {
			return nil, fmt.Errorf("form %s: retention_days must say how long submissions are kept", key)
		}
		if def.Fields.Kind != yaml.MappingNode || len(def.Fields.Content) == 0 {
			return nil, fmt.Errorf("form %s: needs fields", key)
		}
		src, err := yaml.Marshal(map[string]any{"collections": map[string]any{key: map[string]any{"fields": &def.Fields}}})
		if err != nil {
			return nil, fmt.Errorf("form %s: %w", key, err)
		}
		model, err := schema.Load(src)
		if err != nil {
			return nil, fmt.Errorf("form %s: %w", key, err)
		}
		coll := model.Collections[key]
		for name, f := range coll.Fields {
			if strings.HasPrefix(name, "_") {
				return nil, fmt.Errorf("form %s field %s: names starting with _ are reserved", key, name)
			}
			if !allowed[f.Type] || (f.Multiple && f.Type != schema.Select) {
				return nil, fmt.Errorf("form %s field %s: type %s cannot be used in a form", key, name, f.Type)
			}
		}
		if def.Message == "" {
			def.Message = defaultMessage
		}
		var notify []string
		for _, to := range def.Notify {
			address, err := mail.ParseAddress(to)
			if err != nil {
				return nil, fmt.Errorf("form %s: notify %q: %w", key, to, err)
			}
			notify = append(notify, address.Address)
		}
		set.forms[key] = Form{Key: key, Message: def.Message, RetentionDays: def.RetentionDays, Notify: notify, Fields: coll, Source: sources[key]}
	}
	return set, nil
}
