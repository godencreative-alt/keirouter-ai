package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mydisha/keirouter/backend/internal/store"
)

// aliasTestServer boots a migrated store + provisioning gateway with the alias repo wired.
func aliasTestServer(t *testing.T) (*Server, *store.DB) {
	t.Helper()
	s, db := importTestServer(t)
	s.aliases = db.Aliases()
	return s, db
}

func aliasRequest(s *Server, method, path, body string) *httptest.ResponseRecorder {
	var rdr *strings.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	} else {
		rdr = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Authorization", "Bearer provision-secret")
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	s.Handler().ServeHTTP(res, req)
	return res
}

func TestProvisionListAliases_Empty(t *testing.T) {
	s, _ := aliasTestServer(t)
	res := aliasRequest(s, http.MethodGet, "/provision/aliases", "")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body.String())
	}
	var out struct {
		Aliases []map[string]string `json:"aliases"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Aliases == nil {
		t.Fatalf("aliases field must be an array, got %s", res.Body.String())
	}
	if len(out.Aliases) != 0 {
		t.Fatalf("expected empty, got %v", out.Aliases)
	}
}

func TestProvisionAliases_RoundTrip(t *testing.T) {
	s, _ := aliasTestServer(t)
	res := aliasRequest(s, http.MethodPost, "/provision/aliases",
		`{"alias":"glm-cheap","target":"openai/glm-5.2"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("set status %d: %s", res.Code, res.Body.String())
	}
	var setResp map[string]any
	_ = json.Unmarshal(res.Body.Bytes(), &setResp)
	if setResp["created"] != true {
		t.Fatalf("first set must report created:true, got %v", setResp)
	}

	res = aliasRequest(s, http.MethodGet, "/provision/aliases", "")
	if res.Code != http.StatusOK {
		t.Fatalf("list status %d", res.Code)
	}
	var out struct {
		Aliases []map[string]string `json:"aliases"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Aliases) != 1 || out.Aliases[0]["alias"] != "glm-cheap" || out.Aliases[0]["target"] != "openai/glm-5.2" {
		t.Fatalf("round trip mismatch: %v", out.Aliases)
	}

	// Update same alias → updated:true.
	res = aliasRequest(s, http.MethodPost, "/provision/aliases",
		`{"alias":"glm-cheap","target":"openai/glm-5.3"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("update status %d: %s", res.Code, res.Body.String())
	}
	_ = json.Unmarshal(res.Body.Bytes(), &setResp)
	if setResp["updated"] != true {
		t.Fatalf("second set must report updated:true, got %v", setResp)
	}
}

func TestProvisionSetAlias_RequiresAuth(t *testing.T) {
	s, _ := aliasTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/provision/aliases", strings.NewReader(`{"alias":"a","target":"p/m"}`))
	res := httptest.NewRecorder()
	s.Handler().ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", res.Code)
	}
}

func TestProvisionSetAlias_Validation(t *testing.T) {
	s, _ := aliasTestServer(t)
	cases := []struct {
		name string
		body string
		code int
	}{
		{"empty fields", `{"alias":"","target":""}`, http.StatusBadRequest},
		{"target missing slash", `{"alias":"a","target":"modelonly"}`, http.StatusBadRequest},
		{"target empty provider", `{"alias":"a","target":"/model"}`, http.StatusBadRequest},
		{"target empty model", `{"alias":"a","target":"provider/"}`, http.StatusBadRequest},
		{"unknown target provider", `{"alias":"a","target":"no-such-provider/m"}`, http.StatusBadRequest},
		{"chain prefix", `{"alias":"chain:foo","target":"openai/m"}`, http.StatusBadRequest},
		{"alias too long", `{"alias":"` + strings.Repeat("x", 129) + `","target":"openai/m"}`, http.StatusBadRequest},
		{"alias bad charset", `{"alias":"bad alias!","target":"openai/m"}`, http.StatusBadRequest},
		{"alias leading slash", `{"alias":"/foo","target":"openai/m"}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		res := aliasRequest(s, http.MethodPost, "/provision/aliases", tc.body)
		if res.Code != tc.code {
			t.Fatalf("%s: status %d, want %d: %s", tc.name, res.Code, tc.code, res.Body.String())
		}
	}
}

func TestProvisionSetAlias_ProviderCollision(t *testing.T) {
	s, _ := aliasTestServer(t)
	// "openai" is a catalog provider id; a slashed alias whose first segment is
	// a known provider would make discovery ambiguous → 409.
	res := aliasRequest(s, http.MethodPost, "/provision/aliases",
		`{"alias":"openai/gpt-4o","target":"openai/gpt-4o"}`)
	if res.Code != http.StatusConflict {
		t.Fatalf("status %d, want 409: %s", res.Code, res.Body.String())
	}
	// Bare alias equal to a catalog provider id → 409 (shadows nothing, confuses).
	res = aliasRequest(s, http.MethodPost, "/provision/aliases",
		`{"alias":"openai","target":"openai/gpt-4o"}`)
	if res.Code != http.StatusConflict {
		t.Fatalf("bare provider collision: status %d, want 409: %s", res.Code, res.Body.String())
	}
	// Catalog provider ALIAS (e.g. "ds" → deepseek) must also collide.
	res = aliasRequest(s, http.MethodPost, "/provision/aliases",
		`{"alias":"ds","target":"openai/deepseek-v3"}`)
	if res.Code != http.StatusConflict {
		t.Fatalf("provider-alias collision: status %d, want 409: %s", res.Code, res.Body.String())
	}
}

func TestProvisionSetAlias_TrimsWhitespace(t *testing.T) {
	s, db := aliasTestServer(t)
	res := aliasRequest(s, http.MethodPost, "/provision/aliases",
		`{"alias":"  glm-cheap  ","target":"  openai/glm-5.2  "}`)
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body.String())
	}
	a, err := db.Aliases().Get(t.Context(), "glm-cheap")
	if err != nil || a.Target != "openai/glm-5.2" {
		t.Fatalf("stored alias = %+v err=%v", a, err)
	}
}

func TestProvisionDeleteAlias(t *testing.T) {
	s, _ := aliasTestServer(t)
	if res := aliasRequest(s, http.MethodPost, "/provision/aliases",
		`{"alias":"glm-cheap","target":"openai/glm-5.2"}`); res.Code != http.StatusOK {
		t.Fatalf("set: %s", res.Body.String())
	}
	res := aliasRequest(s, http.MethodDelete, "/provision/aliases?alias=glm-cheap", "")
	if res.Code != http.StatusNoContent {
		t.Fatalf("delete status %d", res.Code)
	}
	// Idempotent: deleting a missing alias still 204.
	res = aliasRequest(s, http.MethodDelete, "/provision/aliases?alias=glm-cheap", "")
	if res.Code != http.StatusNoContent {
		t.Fatalf("repeat delete status %d", res.Code)
	}
	// Missing query param → 400.
	res = aliasRequest(s, http.MethodDelete, "/provision/aliases", "")
	if res.Code != http.StatusBadRequest {
		t.Fatalf("missing param status %d, want 400", res.Code)
	}
	// List empty again.
	res = aliasRequest(s, http.MethodGet, "/provision/aliases", "")
	var out struct {
		Aliases []map[string]string `json:"aliases"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &out)
	if len(out.Aliases) != 0 {
		t.Fatalf("aliases not empty after delete: %v", out.Aliases)
	}
}
