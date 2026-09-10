package connectors

import (
	"testing"

	"github.com/mydisha/keirouter/backend/internal/core"
)

func TestCatalogOnlyExposesGodenRouterProviders(t *testing.T) {
	want := []string{"antigravity", "custom-openai", "custom-anthropic"}
	if got := Catalog(); len(got) != len(want) {
		t.Fatalf("catalog has %d providers, want %d: %+v", len(got), len(want), got)
	}
	for _, id := range want {
		if _, ok := SpecByID(id); !ok {
			t.Errorf("catalog missing provider %q", id)
		}
	}
}

func TestSpecByAlias(t *testing.T) {
	spec, ok := SpecByAlias("ag")
	if !ok || spec.ID != "antigravity" {
		t.Fatalf("alias ag should resolve to antigravity, got %q ok=%v", spec.ID, ok)
	}
	if spec, ok := SpecByAlias("custom-openai"); !ok || spec.ID != "custom-openai" {
		t.Fatalf("id custom-openai should resolve, got %q ok=%v", spec.ID, ok)
	}
	if _, ok := SpecByAlias("ds"); ok {
		t.Fatal("alias ds must be stripped")
	}
}

func TestModelsByKind(t *testing.T) {
	// Every LLM model should belong to a provider that advertises the LLM kind.
	llms := ModelsByKind(core.ServiceLLM)
	if len(llms) == 0 {
		t.Fatal("expected at least one LLM model in catalog")
	}
	for _, pm := range llms {
		if pm.Model.Kind != core.ServiceLLM {
			t.Errorf("ModelsByKind(llm) returned non-llm model %q (%q)", pm.Model.ID, pm.Model.Kind)
		}
	}
}

func TestCatalogStripsNonGodenProviders(t *testing.T) {
	for _, id := range []string{"venice", "featherless", "openai", "anthropic", "claude", "gemini-cli"} {
		if _, ok := SpecByID(id); ok {
			t.Errorf("provider %q must be stripped from catalog", id)
		}
	}
}
func TestDrivableDialect(t *testing.T) {
	for _, d := range []core.Dialect{
		core.DialectOpenAI, core.DialectAnthropic, core.DialectGemini,
	} {
		if !DrivableDialect(d) {
			t.Errorf("dialect %q must be drivable", d)
		}
	}
	// Gemini OAuth-backed dialects remain drivable via cloudcode transport.
	for _, d := range []core.Dialect{
		core.DialectGeminiCLI, core.DialectAntigravity,
	} {
		if !DrivableDialect(d) {
			t.Errorf("dialect %q must be drivable", d)
		}
	}
	// An unknown dialect remains non-drivable.
	if DrivableDialect(core.Dialect("does-not-exist")) {
		t.Error("unknown dialect must not be drivable")
	}
}

func TestRegistryRegistersGodenRouterProviders(t *testing.T) {
	r := DefaultRegistry()
	for _, id := range []string{"antigravity", "custom-openai", "custom-anthropic"} {
		if !r.Has(id) {
			t.Errorf("registry should have connector for %q", id)
		}
	}
	for _, id := range []string{"openai", "anthropic", "gemini", "gemini-cli", "does-not-exist"} {
		if r.Has(id) {
			t.Errorf("registry should not have connector for stripped/unknown provider %q", id)
		}
	}
}
