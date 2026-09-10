package connectors

import (
	"testing"

	"github.com/mydisha/keirouter/backend/internal/core"
)

func TestCatalogHasCoreProviders(t *testing.T) {
	want := []string{"openai", "anthropic", "deepseek", "groq", "gemini", "openrouter"}
	for _, id := range want {
		if _, ok := SpecByID(id); !ok {
			t.Errorf("catalog missing provider %q", id)
		}
	}
}

func TestSpecByAlias(t *testing.T) {
	spec, ok := SpecByAlias("ds")
	if !ok || spec.ID != "deepseek" {
		t.Fatalf("alias ds should resolve to deepseek, got %q ok=%v", spec.ID, ok)
	}
	// id also resolves.
	if spec, ok := SpecByAlias("openai"); !ok || spec.ID != "openai" {
		t.Fatalf("id openai should resolve, got %q ok=%v", spec.ID, ok)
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

func TestFindModel(t *testing.T) {
	if _, ok := FindModel("openai", "gpt-4o"); !ok {
		t.Error("expected to find openai/gpt-4o")
	}
	if _, ok := FindModel("deepseek", "deepseek-v4-pro-max"); !ok {
		t.Error("expected to find deepseek/deepseek-v4-pro-max")
	}
	if _, ok := FindModel("deepseek", "deepseek-v4-pro-none"); !ok {
		t.Error("expected to find deepseek/deepseek-v4-pro-none")
	}
	if _, ok := FindModel("openai", "nonexistent-model"); ok {
		t.Error("expected miss for nonexistent model")
	}
}

func TestDeepSeekPricing(t *testing.T) {
	flash, ok := ModelPriceByProviderModel("deepseek", "deepseek-v4-flash")
	if !ok {
		t.Fatal("missing deepseek-v4-flash price")
	}
	if flash.InputPerM != 0.14 || flash.OutputPerM != 0.28 || flash.CachedInputPerM != 0.0028 || flash.ReasoningPerM != 0.28 {
		t.Fatalf("unexpected deepseek-v4-flash pricing: %+v", flash)
	}

	pro, ok := ModelPriceByProviderModel("deepseek", "deepseek-v4-pro")
	if !ok {
		t.Fatal("missing deepseek-v4-pro price")
	}
	if pro.InputPerM != 0.435 || pro.OutputPerM != 0.87 || pro.CachedInputPerM != 0.003625 || pro.ReasoningPerM != 0.87 {
		t.Fatalf("unexpected deepseek-v4-pro pricing: %+v", pro)
	}
}

func TestCatalogHasNewProviders(t *testing.T) {
	// Providers added for coverage parity. Each must exist, expose static
	// models, and (since they use drivable dialects) get a live connector.
	cases := []struct {
		id       string
		alias    string
		authKind string
	}{
		{"venice", "vn", "api_key"},
		{"featherless", "fl", "api_key"},
	}
	r := DefaultRegistry()
	for _, c := range cases {
		spec, ok := SpecByID(c.id)
		if !ok {
			t.Errorf("catalog missing provider %q", c.id)
			continue
		}
		if spec.AuthKind != c.authKind {
			t.Errorf("%s: AuthKind = %q, want %q", c.id, spec.AuthKind, c.authKind)
		}
		if s, ok := SpecByAlias(c.alias); !ok || s.ID != c.id {
			t.Errorf("alias %q should resolve to %q, got %q ok=%v", c.alias, c.id, s.ID, ok)
		}
		if len(ModelsForProvider(c.id)) == 0 {
			t.Errorf("%s should have static models", c.id)
		}
		if !r.Has(c.id) {
			t.Errorf("registry should have connector for %q", c.id)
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

func TestRegistryRegistersDrivableProviders(t *testing.T) {
	r := DefaultRegistry()
	// OpenAI/Anthropic chat and Gemini are the core registered providers.
	for _, id := range []string{"openai", "anthropic", "gemini"} {
		if !r.Has(id) {
			t.Errorf("registry should have connector for %q", id)
		}
	}
	// Gemini OAuth-backed providers are registered via cloudcode.
	for _, id := range []string{"gemini-cli", "antigravity"} {
		if !r.Has(id) {
			t.Errorf("registry should have connector for %q", id)
		}
	}
	// An unknown provider still has no connector.
	if r.Has("does-not-exist") {
		t.Error("registry should not have a connector for an unknown provider")
	}
}
