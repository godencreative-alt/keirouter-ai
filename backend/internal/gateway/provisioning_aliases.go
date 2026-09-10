package gateway

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/mydisha/keirouter/backend/internal/connectors"
	"github.com/mydisha/keirouter/backend/internal/store"
)

// provision aliases: storefront control-plane CRUD over model aliases.
// An alias maps a buyer-facing bare name (or slashed name whose first segment
// is NOT a provider) onto a concrete "provider/model" target. Alias
// resolution must happen BEFORE the provider/model split in the request path
// so a slashed alias wins over provider interpretation.

var aliasNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)

// validAliasName enforces a conservative charset: no whitespace, no leading
// slash, max 128 chars. Slashes are allowed (namespaced aliases) but the
// first segment must not collide with a provider (checked separately).
func validAliasName(alias string) bool {
	return aliasNameRe.MatchString(alias)
}

// validAliasTarget requires "provider/model" with a resolvable provider
// (catalog id, catalog alias, or registered dynamic provider).
func validAliasTarget(target string) bool {
	provider, model, ok := strings.Cut(target, "/")
	if !ok || provider == "" || model == "" {
		return false
	}
	if _, ok := connectors.SpecByAlias(provider); ok {
		return true
	}
	if _, ok := connectors.DynamicProviderByID(provider); ok {
		return true
	}
	return false
}

// aliasProviderCollision reports whether adopting this alias would make
// request routing ambiguous:
//   - bare alias equal to a catalog provider id or alias (shadows provider
//     interpretation of "<alias>/..."), or
//   - slashed alias whose FIRST segment resolves to a provider (the request
//     path would read it as provider/model, never reaching alias resolution
//     for other names under that prefix).
func aliasProviderCollision(alias string) bool {
	first, _, slashed := strings.Cut(alias, "/")
	if _, ok := connectors.SpecByAlias(first); ok {
		return true
	}
	if _, ok := connectors.DynamicProviderByID(first); ok {
		return true
	}
	if !slashed {
		// bare alias: also reject equality with a provider id even if the
		// resolver above missed it (defensive; SpecByAlias covers ids too).
		if _, ok := connectors.SpecByID(alias); ok {
			return true
		}
	}
	return false
}

func (s *Server) provisionListAliases(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	aliases, err := s.aliases.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, sanitizeError(s.log, err, "internal server error"))
		return
	}
	out := make([]map[string]string, 0, len(aliases))
	for _, a := range aliases {
		out = append(out, map[string]string{"alias": a.Alias, "target": a.Target})
	}
	writeJSON(w, http.StatusOK, map[string]any{"aliases": out})
}

func (s *Server) provisionSetAlias(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	var body struct {
		Alias  string `json:"alias"`
		Target string `json:"target"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Alias = strings.TrimSpace(body.Alias)
	body.Target = strings.TrimSpace(body.Target)
	if body.Alias == "" || body.Target == "" {
		writeError(w, http.StatusBadRequest, "alias and target are required")
		return
	}
	if strings.HasPrefix(body.Alias, "chain:") {
		writeError(w, http.StatusBadRequest, "alias must not use the reserved 'chain:' prefix")
		return
	}
	if !validAliasName(body.Alias) {
		writeError(w, http.StatusBadRequest, "alias must be 1-128 chars of [A-Za-z0-9._/-] and not start with '/'")
		return
	}
	if !validAliasTarget(body.Target) {
		writeError(w, http.StatusBadRequest, "target must be 'provider/model' with a known provider")
		return
	}
	if aliasProviderCollision(body.Alias) {
		writeError(w, http.StatusConflict, "alias collides with a provider id or alias")
		return
	}

	created := true
	if _, err := s.aliases.Get(r.Context(), body.Alias); err == nil {
		created = false
	} else if err != store.ErrNotFound {
		writeError(w, http.StatusInternalServerError, sanitizeError(s.log, err, "internal server error"))
		return
	}
	if err := s.aliases.Set(r.Context(), body.Alias, body.Target); err != nil {
		writeError(w, http.StatusInternalServerError, sanitizeError(s.log, err, "internal server error"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "created": created, "updated": !created})
}

func (s *Server) provisionDeleteAlias(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	alias := strings.TrimSpace(r.URL.Query().Get("alias"))
	if alias == "" {
		writeError(w, http.StatusBadRequest, "alias query param is required")
		return
	}
	if err := s.aliases.Delete(r.Context(), alias); err != nil {
		writeError(w, http.StatusInternalServerError, sanitizeError(s.log, err, "internal server error"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
