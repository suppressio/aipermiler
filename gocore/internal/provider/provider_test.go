package provider_test

import (
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/provider"
)

// The real binary's registry: every provider a client can ask for, each run a
// fresh instance, with the capabilities the CLI's optional commands check.
func TestDefaultRegistry(t *testing.T) {
	t.Parallel()
	reg := provider.Default()
	for _, id := range []string{"claude", "codex", "copilot", "glm", "mistral"} {
		factory, ok := reg[id]
		if !ok {
			t.Fatalf("provider %q is not registered", id)
		}
		first, second := factory(), factory()
		if first.ID() != id || first == second {
			t.Errorf("%s: ID %q, same instance twice: %v", id, first.ID(), first == second)
		}
	}
	glm := reg["glm"]()
	if _, ok := glm.(provider.Validator); !ok {
		t.Error("glm: no Validator")
	}
	if glm.DisplayName() == "" || glm.AcceptsSecret() {
		t.Errorf("glm: display name %q, AcceptsSecret %v", glm.DisplayName(), glm.AcceptsSecret())
	}
	if _, ok := glm.(provider.TokenManager); !ok {
		t.Error("glm keeps its key in the keyring: it must be a TokenManager")
	}
	if _, ok := glm.(provider.RawReader); !ok {
		t.Error("glm must serve its raw response for the diagnostic report")
	}
	if _, ok := glm.(provider.Loginer); ok {
		t.Error("glm has no OAuth login")
	}
	mistral := reg["mistral"]()
	if _, ok := mistral.(provider.Validator); !ok {
		t.Error("mistral: no Validator")
	}
	if mistral.DisplayName() != "Mistral" || mistral.AcceptsSecret() {
		t.Errorf("mistral: display name %q, AcceptsSecret %v", mistral.DisplayName(), mistral.AcceptsSecret())
	}
	if _, ok := mistral.(provider.TokenManager); !ok {
		t.Error("mistral keeps its key in the keyring: it must be a TokenManager")
	}
	if _, ok := mistral.(provider.RawReader); !ok {
		t.Error("mistral must serve its raw response for the diagnostic report")
	}
	if _, ok := mistral.(provider.Loginer); ok {
		t.Error("mistral has no OAuth login")
	}
}
