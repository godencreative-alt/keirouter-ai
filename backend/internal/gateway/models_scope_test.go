package gateway

import (
	"context"
	"testing"

	"github.com/mydisha/keirouter/backend/internal/config"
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
	allow := []string{"TOKEN_AI", "custom-openai-goden-ai/glm-5.2", "custom-openai-xyrz/xyrz/gpt-5.6-sol"}
	if err := db.APIKeys().SetAllowedModels(ctx, scoped.Record.ID, allow); err != nil {
		t.Fatal(err)
	}

	s := New(Deps{Config: config.Default(), DB: db, Identity: ident, Chains: db.Chains()})
	listing := []modelEntry{
		{ID: "TOKEN_AI"},
		{ID: "godentopup"},
		{ID: "custom-openai-goden-ai/glm-5.2"},
		{ID: "custom-openai-xyrz/xyrz/gpt-5.6-sol"},
		{ID: "custom-openai-bb/secret-model"},
	}

	got := s.filterModelsForKey(ctx, scoped.Record, listing)
	if len(got) != 3 {
		t.Fatalf("scoped listing = %d entries (%v), want 3", len(got), ids(got))
	}
	for _, e := range got {
		if !modelMatchesAny(e.ID, allow) {
			t.Fatalf("scoped listing leaked %q", e.ID)
		}
	}

	if all := s.filterModelsForKey(ctx, unscoped.Record, listing); len(all) != len(listing) {
		t.Fatalf("unscoped listing = %d entries, want %d", len(all), len(listing))
	}
}

func ids(entries []modelEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.ID)
	}
	return out
}
