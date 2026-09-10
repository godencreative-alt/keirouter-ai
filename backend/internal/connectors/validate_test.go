package connectors

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mydisha/keirouter/backend/internal/core"
	"github.com/stretchr/testify/require"
)

// validator is the optional interface connectors implement to probe credentials.
type validator interface {
	Validate(ctx context.Context, creds core.Credentials) error
}

// modelsServer returns a test server that responds to GET requests with the
// given status. A 200 returns a minimal OpenAI-style models list.
func modelsServer(t *testing.T, status int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if status >= 400 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"m1"}]}`))
	}))
}

func TestGemini_Validate(t *testing.T) {
	t.Run("valid key", func(t *testing.T) {
		srv := modelsServer(t, http.StatusOK)
		defer srv.Close()
		c := NewGemini("gemini", srv.URL)
		require.NoError(t, c.Validate(context.Background(), core.Credentials{APIKey: "k", BaseURL: srv.URL}))
	})
	t.Run("rejected key", func(t *testing.T) {
		srv := modelsServer(t, http.StatusUnauthorized)
		defer srv.Close()
		c := NewGemini("gemini", srv.URL)
		require.Error(t, c.Validate(context.Background(), core.Credentials{APIKey: "bad", BaseURL: srv.URL}))
	})
	t.Run("missing credential", func(t *testing.T) {
		c := NewGemini("gemini", "https://example.com")
		require.Error(t, c.Validate(context.Background(), core.Credentials{}))
	})
}

// TestTokenPresenceValidators covers connectors whose upstreams have no cheap
// probe endpoint: validation is a credential-presence check.
func TestTokenPresenceValidators(t *testing.T) {
	cases := []struct {
		name string
		v    validator
	}{
		{"gemini-cli", NewGeminiCLI("gemini-cli", "https://example.com/v1internal")},
		{"antigravity", NewAntigravity("antigravity", "https://example.com")},
	}
	for _, tc := range cases {
		t.Run(tc.name+" with token", func(t *testing.T) {
			require.NoError(t, tc.v.Validate(context.Background(), core.Credentials{AccessToken: "t"}))
		})
		t.Run(tc.name+" without token", func(t *testing.T) {
			require.Error(t, tc.v.Validate(context.Background(), core.Credentials{}))
		})
	}
}
