package gateway

import (
	"context"
	"testing"

	"github.com/mydisha/keirouter/backend/internal/config"
	"github.com/mydisha/keirouter/backend/internal/dispatch"
	"github.com/mydisha/keirouter/backend/internal/identity"
	"github.com/mydisha/keirouter/backend/internal/store"
)

// A buyer key scoped to a chain must only discover that chain plus its steps;
// unrelated chains and catalog models stay hidden. A key with no access rows is
// unrestricted, matching admin/legacy behaviour.
func TestFilterModelsForKeyHonoursChainScope(t *testing.T) {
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
	scoped, err := ident.Create(ctx, store.DefaultTenantID, "", "buyer")
	if err != nil {
		t.Fatal(err)
	}
	unscoped, err := ident.Create(ctx, store.DefaultTenantID, "", "admin")
	if err != nil {
		t.Fatal(err)
	}
	// Post-redesign allow-lists hold only internal qualified ids; the
	// combo name is no longer persisted (provisioning stopped writing it).
	allow := []string{"custom-openai-goden-ai/glm-5.2", "custom-openai-xyrz/xyrz/gpt-5.6-sol"}
	if err := db.APIKeys().SetAllowedModels(ctx, scoped.Record.ID, allow); err != nil {
		t.Fatal(err)
	}

	s := New(Deps{Config: config.Default(), DB: db, Identity: ident, Chains: db.Chains(), Aliases: db.Aliases()})
	// Aliases make the chain steps buyer-visible: without an alias row a
	// qualified id is hidden from buyer discovery (alias-only surface).
	if err := db.Aliases().Set(ctx, "glm-5.2", "custom-openai-goden-ai/glm-5.2"); err != nil {
		t.Fatal(err)
	}
	if err := db.Aliases().Set(ctx, "xyrz/gpt-5.6-sol", "custom-openai-xyrz/xyrz/gpt-5.6-sol"); err != nil {
		t.Fatal(err)
	}
	listing := []modelEntry{
		{ID: "TOKEN_AI", OwnedBy: "combo"},
		{ID: "godentopup", OwnedBy: "combo"},
		{ID: "custom-openai-goden-ai/glm-5.2"},
		{ID: "custom-openai-xyrz/xyrz/gpt-5.6-sol"},
		{ID: "custom-openai-bb/secret-model"},
	}

	got := s.filterModelsForKey(ctx, scoped.Record, listing)
	// 2 chain steps visible, combo entries hidden, unrelated provider hidden.
	if len(got) != 2 {
		t.Fatalf("scoped listing = %d entries (%v), want 2", len(got), ids(got))
	}
	// Buyer-facing ids are the legacy short forms, not the internal ids.
	if got[0].ID != "glm-5.2" {
		t.Fatalf("id[0] = %q, want glm-5.2", got[0].ID)
	}
	if got[1].ID != "xyrz/gpt-5.6-sol" {
		t.Fatalf("id[1] = %q, want xyrz/gpt-5.6-sol", got[1].ID)
	}

	if all := s.filterModelsForKey(ctx, unscoped.Record, listing); len(all) != len(listing) {
		t.Fatalf("unscoped listing = %d entries, want %d", len(all), len(listing))
	}
}

func TestFilterModelsForKeyReturnsAliasesOnly(t *testing.T) {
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
	if err := db.APIKeys().SetAllowedModels(ctx, key.Record.ID, []string{"openai/gpt-4o"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Aliases().Set(ctx, "gpt-fast", "openai/gpt-4o"); err != nil {
		t.Fatal(err)
	}
	if err := db.Aliases().Set(ctx, "gpt-other", "openai/gpt-4.1"); err != nil {
		t.Fatal(err)
	}

	s := New(Deps{Config: config.Default(), DB: db, Identity: ident, Aliases: db.Aliases()})
	listing := []modelEntry{
		{ID: "openai/gpt-4o", OwnedBy: "openai"},
		{ID: "openai/gpt-4.1", OwnedBy: "openai"},
	}
	got := s.filterModelsForKey(ctx, key.Record, listing)
	if len(got) != 1 || got[0].ID != "gpt-fast" || got[0].OwnedBy != "alias" {
		t.Fatalf("alias-only listing = %+v, want gpt-fast owned_by alias", got)
	}
}

// Regression: buyer keys are scoped by alias id ("gdn/..."), while listing
// entries and resolved targets carry internal qualified ids. An allowed alias
// must match the entry it targets, otherwise scoped buyers see an empty
// catalogue and every call is rejected with 403.
func TestFilterModelsForKeyScopedByAliasID(t *testing.T) {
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
	alias := "gdn/deepseek-v4-flash"
	target := "custom-openai-ghrock/ghrocx/deepseek-v4-flash"
	if err := db.APIKeys().SetAllowedModels(ctx, key.Record.ID, []string{alias}); err != nil {
		t.Fatal(err)
	}
	if err := db.Aliases().Set(ctx, alias, target); err != nil {
		t.Fatal(err)
	}

	s := New(Deps{Config: config.Default(), DB: db, Identity: ident, Aliases: db.Aliases()})
	listing := []modelEntry{
		{ID: target},
		{ID: "custom-openai-other/nope"},
	}
	got := s.filterModelsForKey(ctx, key.Record, listing)
	if len(got) != 1 || got[0].ID != alias || got[0].OwnedBy != "alias" {
		t.Fatalf("alias-scoped listing = %+v, want %s owned_by alias", got, alias)
	}

	// Request-path enforcement must resolve the alias to its target too.
	filtered, err := s.filterAllowedTargets(ctx, key.Record.ID, []dispatch.Target{
		{Provider: "custom-openai-ghrock", Model: "ghrocx/deepseek-v4-flash"},
		{Provider: "custom-openai-other", Model: "nope"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 1 || filtered[0].Provider != "custom-openai-ghrock" {
		t.Fatalf("filtered targets = %+v, want only the aliased target", filtered)
	}
}

func ids(entries []modelEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.ID)
	}
	return out
}
