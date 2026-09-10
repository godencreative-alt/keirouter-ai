package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mydisha/keirouter/backend/internal/config"
	"github.com/mydisha/keirouter/backend/internal/identity"
	"github.com/mydisha/keirouter/backend/internal/store"
)

// usageGateway boots a minimal gateway with a migrated store and an identity
// service — enough to exercise GET /v1/keys/me/usage.
func usageGateway(t *testing.T) (*httptest.Server, *identity.Service) {
	t.Helper()
	ctx := context.Background()

	db, err := store.Open(ctx, config.DatabaseConfig{Driver: "sqlite", DSN: ":memory:"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Tenants().EnsureDefault(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ident := identity.New(db.APIKeys())
	gw := New(Deps{Config: config.Default(), DB: db, Identity: ident, Aliases: db.Aliases(), Budgets: db.Budgets(), Usage: db.Usage()})
	srv := httptest.NewServer(gw.Handler())
	t.Cleanup(srv.Close)
	return srv, ident
}

// Expiring keys must expose expires_at in the usage payload so the portal can
// render a masa-aktif banner (P6 parity with storefront /token-docs).
func TestKeyUsageIncludesExpiresAt(t *testing.T) {
	srv, ident := usageGateway(t)
	ctx := context.Background()

	expiry := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second)
	issued, err := ident.Generate(store.DefaultTenantID, "", "expiring")
	if err != nil {
		t.Fatal(err)
	}
	issued.Record.ExpiresAt = &expiry
	if err := ident.CreateFromIssued(ctx, issued); err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/keys/me/usage", nil)
	req.Header.Set("Authorization", "Bearer "+issued.Plaintext)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	got, ok := body["expires_at"].(string)
	if !ok || got == "" {
		t.Fatalf("expires_at missing from usage payload: %v", body)
	}
	parsed, err := time.Parse(time.RFC3339, got)
	if err != nil {
		t.Fatalf("expires_at %q not RFC3339: %v", got, err)
	}
	if parsed.Sub(expiry).Abs() > time.Second {
		t.Fatalf("expires_at %v, want ~%v", parsed, expiry)
	}
}

// Keys without expiry must omit expires_at entirely (nil-safe; portal renders
// no banner when the field is absent).
func TestKeyUsageOmitsExpiresAtWhenUnset(t *testing.T) {
	srv, ident := usageGateway(t)
	ctx := context.Background()

	issued, err := ident.Create(ctx, store.DefaultTenantID, "", "no-expiry")
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/keys/me/usage", nil)
	req.Header.Set("Authorization", "Bearer "+issued.Plaintext)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if v, present := body["expires_at"]; present {
		t.Fatalf("expires_at should be omitted, got %v", v)
	}
}
