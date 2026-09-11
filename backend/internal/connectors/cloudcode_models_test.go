package connectors

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mydisha/keirouter/backend/internal/core"
	"github.com/stretchr/testify/require"
)

func TestAntigravityListModelsFetchesAvailableModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1internal:fetchAvailableModels", r.URL.Path)
		require.Equal(t, "Bearer token", r.Header.Get("Authorization"))
		fmt.Fprint(w, `{"models":{"gemini-test":{"displayName":"Gemini Test"},"claude-test":{}}}`)
	}))
	defer srv.Close()

	models, err := NewAntigravity("antigravity", srv.URL).ListModels(context.Background(), core.Credentials{AccessToken: "token"})
	require.NoError(t, err)
	require.Equal(t, []ModelSpec{
		{ID: "claude-test", Name: "claude-test", Kind: core.ServiceLLM},
		{ID: "gemini-test", Name: "Gemini Test", Kind: core.ServiceLLM},
	}, models)
}
