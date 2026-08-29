package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mydisha/keirouter/backend/internal/config"
	"github.com/mydisha/keirouter/backend/internal/identity"
	"github.com/mydisha/keirouter/backend/internal/store"
)

func TestProvisioningCreatesRedactsAndRevokesKey(t *testing.T) {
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
	cfg := config.Default()
	cfg.Security.ProvisionToken = "provision-secret"
	gw := New(Deps{Config: cfg, DB: db, Identity: identity.New(db.APIKeys()), Chains: db.Chains()})

	req := httptest.NewRequest(http.MethodPost, "/provision/keys", strings.NewReader(`{"name":"buyer"}`))
	req.Header.Set("Authorization", "Bearer provision-secret")
	res := httptest.NewRecorder()
	gw.Handler().ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", res.Code, res.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id, _ := created["id"].(string)
	if created["key"] == nil || id == "" {
		t.Fatalf("missing create response: %v", created)
	}

	req = httptest.NewRequest(http.MethodGet, "/provision/keys/"+id, nil)
	req.Header.Set("Authorization", "Bearer provision-secret")
	res = httptest.NewRecorder()
	gw.Handler().ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("get status %d: %s", res.Code, res.Body.String())
	}
	if strings.Contains(res.Body.String(), created["key"].(string)) {
		t.Fatal("GET leaked plaintext key")
	}

	req = httptest.NewRequest(http.MethodPost, "/provision/keys/"+id+"/revoke", nil)
	req.Header.Set("Authorization", "Bearer provision-secret")
	res = httptest.NewRecorder()
	gw.Handler().ServeHTTP(res, req)
	if res.Code != http.StatusNoContent {
		t.Fatalf("revoke status %d: %s", res.Code, res.Body.String())
	}
}

func TestProvisioningRejectsWrongToken(t *testing.T) {
	cfg := config.Default()
	cfg.Security.ProvisionToken = "secret"
	gw := New(Deps{Config: cfg})
	req := httptest.NewRequest(http.MethodPost, "/provision/keys", strings.NewReader(`{"name":"buyer"}`))
	req.Header.Set("Authorization", "Bearer wrong")
	res := httptest.NewRecorder()
	gw.Handler().ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", res.Code)
	}
}
