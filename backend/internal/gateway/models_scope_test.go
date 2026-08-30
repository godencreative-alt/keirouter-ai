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
	// Post-redesign allow-lists hold only internal qualified ids; the
	// combo name is no longer persisted (provisioning stopped writing it).
	allow := []string{"custom-openai-goden-ai/glm-5.2", "custom-openai-xyrz/xyrz/gpt-5.6-sol"}
	if err := db.APIKeys().SetAllowedModels(ctx, scoped.Record.ID, allow); err != nil {
		t.Fatal(err)
	}

	s := New(Deps{Config: config.Default(), DB: db, Identity: ident, Chains: db.Chains()})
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

func ids(entries []modelEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.ID)
	}
	return out
}
