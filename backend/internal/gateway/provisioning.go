package gateway

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/mydisha/keirouter/backend/internal/store"
)

const defaultProvisionChain = "TOKEN_AI"

func (s *Server) mountProvision(r chi.Router) {
	r.Post("/keys", s.provisionCreateKey)
	r.Get("/keys/{id}", s.provisionGetKey)
	r.Post("/keys/{id}/revoke", s.provisionRevokeKey)
}

func (s *Server) provisionAuth(r *http.Request) bool {
	want := s.cfg.Security.ProvisionToken
	got := ""
	if v := r.Header.Get("Authorization"); strings.HasPrefix(v, "Bearer ") {
		got = strings.TrimSpace(strings.TrimPrefix(v, "Bearer "))
	}
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (s *Server) provisionGuard(w http.ResponseWriter, r *http.Request) bool {
	if !s.provisionAuth(r) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return false
	}
	if s.db == nil || s.identity == nil {
		writeError(w, http.StatusServiceUnavailable, "provisioning unavailable")
		return false
	}
	return true
}

func (s *Server) provisionCreateKey(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	var body struct {
		Name              string     `json:"name"`
		ProjectID         string     `json:"project_id"`
		PlanID            string     `json:"plan_id"`
		ChainName         string     `json:"chain_name"`
		ExpiresAt         *time.Time `json:"expires_at"`
		ExpiresInSeconds  int64      `json:"expires_in_seconds"`
		BudgetLimitUSD    *float64   `json:"budget_limit_usd"`
		BudgetLimitTokens *int64     `json:"budget_limit_tokens"`
		HardCutoff        *bool      `json:"hard_cutoff"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if body.BudgetLimitUSD != nil && *body.BudgetLimitUSD < 0 {
		writeError(w, http.StatusBadRequest, "budget_limit_usd must not be negative")
		return
	}
	if body.BudgetLimitTokens != nil && *body.BudgetLimitTokens < 0 {
		writeError(w, http.StatusBadRequest, "budget_limit_tokens must not be negative")
		return
	}
	if body.ExpiresInSeconds < 0 {
		writeError(w, http.StatusBadRequest, "expires_in_seconds must not be negative")
		return
	}
	if body.ExpiresAt != nil && body.ExpiresInSeconds > 0 {
		writeError(w, http.StatusBadRequest, "only one expiry may be specified")
		return
	}
	if body.ExpiresInSeconds > 0 {
		t := time.Now().Add(time.Duration(body.ExpiresInSeconds) * time.Second)
		body.ExpiresAt = &t
	}
	chainName := strings.TrimSpace(body.ChainName)
	explicitChain := chainName != ""
	if !explicitChain {
		chainName = defaultProvisionChain
	}

	var plan *store.Plan
	if body.PlanID != "" {
		p, err := s.db.Plans().Get(r.Context(), body.PlanID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusBadRequest, "plan not found")
				return
			}
			writeError(w, 500, "internal server error")
			return
		}
		plan = &p
	}
	var chain *store.Chain
	if s.chains != nil {
		chains, err := s.chains.ListByTenant(r.Context(), store.DefaultTenantID)
		if err != nil {
			writeError(w, 500, "internal server error")
			return
		}
		for i := range chains {
			if chains[i].Name == chainName {
				chain = &chains[i]
				break
			}
		}
	}
	if chain == nil && explicitChain {
		writeError(w, http.StatusBadRequest, "chain not found")
		return
	}
	issued, err := s.identity.Generate(store.DefaultTenantID, body.ProjectID, body.Name)
	if err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	issued.Record.PlanID = body.PlanID
	issued.Record.ExpiresAt = body.ExpiresAt
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, 500, "transaction start failed")
		return
	}
	defer tx.Rollback()
	if err := s.identity.Keys().CreateOnTx(r.Context(), tx, issued.Record); err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	if chain != nil {
		models := make([]string, 0, len(chain.Steps))
		for _, step := range chain.Steps {
			models = append(models, step.Provider+"/"+step.Model)
		}
		if err := s.identity.Keys().SetAllowedModelsOnTx(r.Context(), tx, issued.Record.ID, models); err != nil {
			writeError(w, 500, "internal server error")
			return
		}
	}
	limitMicros, limitTokens := int64(0), int64(0)
	if plan != nil {
		limitMicros, limitTokens = plan.LimitMicros, plan.LimitTokens
	}
	if body.BudgetLimitUSD != nil && *body.BudgetLimitUSD > 0 {
		limitMicros = int64(*body.BudgetLimitUSD * 1_000_000)
	}
	if body.BudgetLimitTokens != nil && *body.BudgetLimitTokens > 0 {
		limitTokens = *body.BudgetLimitTokens
	}
	if limitMicros > 0 || limitTokens > 0 {
		hard := true
		if plan != nil {
			hard = plan.HardCutoff
		}
		if body.HardCutoff != nil {
			hard = *body.HardCutoff
		}
		now := time.Now()
		b := store.Budget{ID: uuid.NewString(), TenantID: store.DefaultTenantID, ScopeKind: store.ScopeAPIKey, ScopeID: issued.Record.ID, LimitMicros: limitMicros, LimitTokens: limitTokens, Period: "total", AlertPct: 80, HardCutoff: hard, CreatedAt: now, UpdatedAt: now}
		if err := s.budgets.CreateOnTx(r.Context(), tx, b); err != nil {
			writeError(w, 500, "internal server error")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "transaction commit failed")
		return
	}
	resp := map[string]any{"id": issued.Record.ID, "name": issued.Record.Name, "key": issued.Plaintext, "display": issued.Record.Display}
	if chain != nil {
		resp["chain_name"] = chain.Name
	}
	if s.cfg.Server.PublicBaseURL != "" {
		resp["base_url"] = strings.TrimRight(s.cfg.Server.PublicBaseURL, "/")
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (s *Server) provisionGetKey(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	k, err := s.identity.Get(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, 404, "key not found")
		return
	}
	if err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": k.ID, "name": k.Name, "display": k.Display, "plan_id": k.PlanID, "expires_at": k.ExpiresAt, "disabled": k.Disabled})
}

func (s *Server) provisionRevokeKey(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if err := s.identity.SetDisabled(r.Context(), id, true); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, 404, "key not found")
			return
		}
		writeError(w, 500, "internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
