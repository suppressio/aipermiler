package mistral

import (
	"github.com/suppressio/aipermiler/gocore/internal/secrets"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// NewForTest points the provider at a fake Mistral API base URL.
func NewForTest(store secrets.Store, baseURL string) *Provider {
	p := New(store)
	p.baseURL = baseURL
	return p
}

// MapForTest maps the subscription and budget responses to usage.
func MapForTest(subscription, budget []byte) (usage.Usage, error) {
	return mapResponse(subscription, budget)
}
