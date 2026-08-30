package gateway

import (
	"context"
	"testing"

	"github.com/mydisha/keirouter/backend/internal/config"
	"github.com/mydisha/keirouter/backend/internal/dispatch"
	"github.com/mydisha/keirouter/backend/internal/identity"
	"github.com/mydisha/keirouter/backend/internal/store"
)

// A chain-scoped key stores fully-qualified "provider/model" ids in
// api_key_model_access, but resolveTargets yields dispatch.Target with the bare
// Model field. Enforcement must match the qualified id, not just the bare name,
// or a buyer is denied a model that discovery advertised.
func TestFilterAllowedTargetsMatchesQualifiedID(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, config.DatabaseConfig{Driver: "sqlite", DSN: ":memory:"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Tenants().EnsureDefault(ctx); err != nil {
		t.Fatal(err)
	}

	ident := identity.New(db.APIKeys())
	key, err := ident.Create(ctx, store.DefaultTenantID, "", "buyer")
	if err != nil {
		t.Fatal(err)
	}
	// Scope exactly as provisioning does: qualified provider/model ids.
	allow := []string{"custom-openai-goden-ai/glm-5.2"}
	if err := db.APIKeys().SetAllowedModels(ctx, key.Record.ID, allow); err != nil {
		t.Fatal(err)
	}

	s := New(Deps{Config: config.Default(), DB: db, Identity: ident, Chains: db.Chains()})

	// resolveTargets produces Provider + bare Model.
	allowedTarget := []dispatch.Target{{Provider: "custom-openai-goden-ai", Model: "glm-5.2"}}
	got, err := s.filterAllowedTargets(ctx, key.Record.ID, allowedTarget)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("qualified allow-listed target filtered out: got %d, want 1", len(got))
	}

	// A model not in the allow-list stays denied.
	deniedTarget := []dispatch.Target{{Provider: "custom-openai-goden-ai", Model: "claude-opus-5"}}
	got, err = s.filterAllowedTargets(ctx, key.Record.ID, deniedTarget)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("out-of-scope target leaked through: got %d, want 0", len(got))
	}
}

// modelAllowed is the combo gate: a chain-scoped key without the chain name on
// its allow-list must be denied the combo itself, while a step id passes.
func TestModelAllowedDeniesComboForChainScopedKey(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, config.DatabaseConfig{Driver: "sqlite", DSN: ":memory:"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Tenants().EnsureDefault(ctx); err != nil {
		t.Fatal(err)
	}
	ident := identity.New(db.APIKeys())
	key, err := ident.Create(ctx, store.DefaultTenantID, "", "buyer")
	if err != nil {
		t.Fatal(err)
	}
	allow := []string{"custom-openai-goden-ai/glm-5.2"}
	if err := db.APIKeys().SetAllowedModels(ctx, key.Record.ID, allow); err != nil {
		t.Fatal(err)
	}
	s := New(Deps{Config: config.Default(), DB: db, Identity: ident, Chains: db.Chains()})
	if s.modelAllowed(ctx, key.Record.ID, "TOKEN_AI") {
		t.Fatal("combo name must be denied when not on the allow-list")
	}
	if !s.modelAllowed(ctx, key.Record.ID, "custom-openai-goden-ai/glm-5.2") {
		t.Fatal("explicitly allowed model must pass")
	}
}
