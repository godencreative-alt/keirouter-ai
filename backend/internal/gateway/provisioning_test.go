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

func TestProvisioningGetsKeyUsage(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, config.DatabaseConfig{Driver: "sqlite", DSN: ":memory:"}, t.TempDir())
	if err != nil { t.Fatal(err) }
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(ctx); err != nil { t.Fatal(err) }
	if err := db.Tenants().EnsureDefault(ctx); err != nil { t.Fatal(err) }
	cfg := config.Default()
	cfg.Security.ProvisionToken = "provision-secret"
	gw := New(Deps{Config: cfg, DB: db, Identity: identity.New(db.APIKeys()), Chains: db.Chains(), Budgets: db.Budgets(), Usage: db.Usage()})

	req := httptest.NewRequest(http.MethodPost, "/provision/keys", strings.NewReader(`{"name":"buyer","budget_limit_tokens":1000}`))
	req.Header.Set("Authorization", "Bearer provision-secret")
	res := httptest.NewRecorder()
	gw.Handler().ServeHTTP(res, req)
	var created map[string]any
	if res.Code != http.StatusCreated || json.Unmarshal(res.Body.Bytes(), &created) != nil { t.Fatalf("create: %d %s", res.Code, res.Body.String()) }

	req = httptest.NewRequest(http.MethodGet, "/provision/keys/"+created["id"].(string)+"/usage", nil)
	req.Header.Set("Authorization", "Bearer provision-secret")
	res = httptest.NewRecorder()
	gw.Handler().ServeHTTP(res, req)
	if res.Code != http.StatusOK { t.Fatalf("usage: %d %s", res.Code, res.Body.String()) }
	var usage map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &usage); err != nil { t.Fatal(err) }
	if usage["billed_tokens"] != float64(0) || usage["limit_tokens"] != float64(1000) { t.Fatalf("usage = %v", usage) }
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

// A buyer key may be scoped directly by explicit allowed_models (combo-style,
// mirroring 9router's TOKEN_AI behavior) without naming a chain.
func TestProvisioningExplicitAllowedModelsScope(t *testing.T) {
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
	s := New(Deps{Config: cfg, DB: db, Identity: identity.New(db.APIKeys()),
		Chains: db.Chains(), Budgets: db.Budgets()})
	body := `{"name":"order-y","allowed_models":["gdn/glm-5.2","gdn/gpt-5.6-sol"]}`
	req := httptest.NewRequest(http.MethodPost, "/provision/keys", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer provision-secret")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	allowed, err := db.APIKeys().GetAllowedModels(ctx, resp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(allowed) != 2 || allowed[0] != "gdn/glm-5.2" || allowed[1] != "gdn/gpt-5.6-sol" {
		t.Fatalf("allow-list = %v, want the 2 explicit models", allowed)
	}
}

func TestProvisioningChainScopeOmitsComboName(t *testing.T) {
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
	chain := store.Chain{ID: "c1", TenantID: store.DefaultTenantID, Name: "TOKEN_AI",
		Steps: []store.ChainStep{
			{ID: "cs1", Position: 0, Provider: "custom-openai-goden-ai", Model: "glm-5.2"},
			{ID: "cs2", Position: 1, Provider: "custom-openai-xyrz", Model: "xyrz/gpt-5.6-sol"},
		}}
	if err := db.Chains().Create(ctx, chain); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Security.ProvisionToken = "provision-secret"
	s := New(Deps{Config: cfg, DB: db, Identity: identity.New(db.APIKeys()),
		Chains: db.Chains(), Budgets: db.Budgets()})
	body := `{"name":"order-x","chain_name":"TOKEN_AI","expires_in_seconds":3600}`
	req := httptest.NewRequest(http.MethodPost, "/provision/keys", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer provision-secret")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var resp struct{ ID string `json:"id"` }
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	allowed, err := db.APIKeys().GetAllowedModels(ctx, resp.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range allowed {
		if m == "TOKEN_AI" {
			t.Fatalf("combo name leaked into allow-list: %v", allowed)
		}
	}
	if len(allowed) != 2 {
		t.Fatalf("allow-list = %v, want exactly the 2 step ids", allowed)
	}
}
