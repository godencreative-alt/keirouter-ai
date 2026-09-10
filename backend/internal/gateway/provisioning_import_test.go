package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mydisha/keirouter/backend/internal/config"
	"github.com/mydisha/keirouter/backend/internal/crypto"
	"github.com/mydisha/keirouter/backend/internal/identity"
	"github.com/mydisha/keirouter/backend/internal/store"
)

// importTestServer boots a migrated store + provisioning gateway.
func importTestServer(t *testing.T) (*Server, *store.DB) {
	t.Helper()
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
		Chains: db.Chains(), Budgets: db.Budgets(), Usage: db.Usage()})
	return s, db
}

func importRequest(s *Server, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/provision/keys/import", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer provision-secret")
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	s.Handler().ServeHTTP(res, req)
	return res
}

func TestProvisionImportKey_CreatesKeyWithBudgetAndSeededUsage(t *testing.T) {
	s, db := importTestServer(t)
	ctx := context.Background()
	plain := "sk-gdn-" + strings.Repeat("ab", 16)
	expires := time.Now().Add(24 * time.Hour).UTC()

	body, _ := json.Marshal(map[string]any{
		"name":           "buyer-import-1",
		"key":            plain,
		"quota_tokens":   100_000,
		"used_tokens":    25_000,
		"expires_at":     expires.Format(time.RFC3339),
		"allowed_models": []string{"custom-openai-prov1/glm-5.2"},
		"external_ref":   "order-123",
	})
	res := importRequest(s, string(body))
	if res.Code != http.StatusCreated {
		t.Fatalf("import status %d: %s", res.Code, res.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("missing id: %v", created)
	}

	// Key authenticates: lookup hash resolves the imported plaintext.
	k, err := db.APIKeys().FindByLookup(ctx, crypto.LookupHash(plain))
	if err != nil {
		t.Fatalf("findByLookup: %v", err)
	}
	if k.ID != id || k.Name != "buyer-import-1" {
		t.Fatalf("key row mismatch: %+v", k)
	}
	if k.ExpiresAt == nil || !k.ExpiresAt.After(time.Now()) {
		t.Fatalf("expires_at not set: %+v", k.ExpiresAt)
	}
	allowed, err := db.APIKeys().GetAllowedModels(ctx, id)
	if err != nil || len(allowed) != 1 || allowed[0] != "custom-openai-prov1/glm-5.2" {
		t.Fatalf("allowed models = %v err=%v", allowed, err)
	}

	// Budget carries the full quota, hard cutoff.
	budgets, err := db.Budgets().ListByScope(ctx, store.ScopeAPIKey, id)
	if err != nil || len(budgets) != 1 {
		t.Fatalf("budgets = %v err=%v", budgets, err)
	}
	if budgets[0].LimitTokens != 100_000 || !budgets[0].HardCutoff {
		t.Fatalf("budget mismatch: %+v", budgets[0])
	}

	// Seeded usage preserves the already-consumed tokens.
	_, tokens, err := db.Usage().SpendAndTokens(ctx, store.ScopeAPIKey, id, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if tokens != 25_000 {
		t.Fatalf("seeded tokens = %d, want 25000", tokens)
	}
}

func TestProvisionImportKey_IdempotentByLookupHash(t *testing.T) {
	s, db := importTestServer(t)
	ctx := context.Background()
	plain := "sk-gdn-" + strings.Repeat("cd", 16)

	first := importRequest(s, `{"name":"buyer","key":"`+plain+`","quota_tokens":5000}`)
	if first.Code != http.StatusCreated {
		t.Fatalf("first import status %d: %s", first.Code, first.Body.String())
	}
	var a map[string]any
	_ = json.Unmarshal(first.Body.Bytes(), &a)

	// Second import of the same plaintext: same key id, updated quota.
	second := importRequest(s, `{"name":"buyer-rename","key":"`+plain+`","quota_tokens":9000,"used_tokens":1000}`)
	if second.Code != http.StatusOK {
		t.Fatalf("second import status %d: %s", second.Code, second.Body.String())
	}
	var b map[string]any
	_ = json.Unmarshal(second.Body.Bytes(), &b)
	if a["id"] != b["id"] {
		t.Fatalf("idempotency broken: %v vs %v", a["id"], b["id"])
	}

	keys, err := db.APIKeys().List(ctx, store.DefaultTenantID)
	if err != nil || len(keys) != 1 {
		t.Fatalf("expected 1 key row, got %d err=%v", len(keys), err)
	}
	budgets, err := db.Budgets().ListByScope(ctx, store.ScopeAPIKey, b["id"].(string))
	if err != nil || len(budgets) != 1 || budgets[0].LimitTokens != 9000 {
		t.Fatalf("budget not updated: %+v err=%v", budgets, err)
	}
	_, tokens, err := db.Usage().SpendAndTokens(ctx, store.ScopeAPIKey, b["id"].(string), time.Time{})
	if err != nil || tokens != 1000 {
		t.Fatalf("tokens after re-import = %d err=%v", tokens, err)
	}
}

func TestProvisionImportKey_RejectsBadInput(t *testing.T) {
	s, _ := importTestServer(t)
	cases := []struct {
		name string
		body string
		code int
	}{
		{"missing key", `{"name":"x"}`, http.StatusBadRequest},
		{"bad prefix", `{"name":"x","key":"not-a-gdn-key","quota_tokens":1}`, http.StatusBadRequest},
		{"negative quota", `{"name":"x","key":"sk-gdn-aaaa","quota_tokens":-1}`, http.StatusBadRequest},
		{"negative used", `{"name":"x","key":"sk-gdn-aaaa","quota_tokens":1,"used_tokens":-5}`, http.StatusBadRequest},
		{"used over quota", `{"name":"x","key":"sk-gdn-aaaa","quota_tokens":10,"used_tokens":11}`, http.StatusBadRequest},
		{"expired key", `{"name":"x","key":"sk-gdn-aaaa","quota_tokens":10,"expires_at":"2020-01-01T00:00:00Z"}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		res := importRequest(s, tc.body)
		if res.Code != tc.code {
			t.Fatalf("%s: status %d, want %d: %s", tc.name, res.Code, tc.code, res.Body.String())
		}
	}
}

func TestProvisionImportKey_RequiresToken(t *testing.T) {
	s, _ := importTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/provision/keys/import", strings.NewReader(`{"name":"x","key":"sk-gdn-aaaa"}`))
	res := httptest.NewRecorder()
	s.Handler().ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", res.Code)
	}
}
