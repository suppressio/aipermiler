package glm

import (
	"github.com/suppressio/aipermiler/gocore/internal/secrets"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// NewForTest points the provider at a fake z.ai.
func NewForTest(store secrets.Store, baseURL string) *Provider {
	p := New(store)
	p.baseURL = baseURL
	return p
}

// MapForTest is the response → usage mapping.
func MapForTest(data []byte) (usage.Usage, error) { return mapResponse(data) }
