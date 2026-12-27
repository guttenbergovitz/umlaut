package forms_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/forms"
	"github.com/guttenbergovitz/umlaut/internal/forms/contracttest"
)

func TestMemoryStore(t *testing.T) {
	contracttest.Run(t, func(*testing.T) forms.Store { return forms.NewMemoryStore() })
}
