package gateway

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/mydisha/keirouter/backend/internal/budget"
	"github.com/mydisha/keirouter/backend/internal/store"
)

const defaultProvisionChain = "TOKEN_AI"

func (s *Server) mountProvision(r chi.Router) {
	r.Post("/keys", s.provisionCreateKey)
	r.Post("/keys/import", s.provisionImportKey)
	r.Get("/keys/{id}", s.provisionGetKey)
	r.Get("/keys/{id}/usage", s.provisionGetKeyUsage)
	r.Post("/keys/{id}/revoke", s.provisionRevokeKey)
	r.Get("/models", s.provisionListModels)
	r.Post("/multipliers", s.provisionUpsertMultiplier)
	r.Delete("/multipliers", s.provisionDeleteMultiplier)
	r.Post("/models/disabled", s.provisionSetDisabledModels)
	r.Get("/aliases", s.provisionListAliases)
	r.Post("/aliases", s.provisionSetAlias)
	r.Delete("/aliases", s.provisionDeleteAlias)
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
		AllowedModels     []string   `json:"allowed_models"`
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
	} else if len(body.AllowedModels) > 0 {
		if err := s.identity.Keys().SetAllowedModelsOnTx(r.Context(), tx, issued.Record.ID, body.AllowedModels); err != nil {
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

// provisionGetKeyUsage is the finance-facing usage snapshot for a single key:
// billed tokens (post-multiplier, cache hit = 0) and budget consumption. Powers
// the storefront admin panel without exposing the full buyer portal payload.
func (s *Server) provisionGetKeyUsage(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	ctx := r.Context()
	k, err := s.identity.Get(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, 404, "key not found")
		return
	}
	if err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	out := map[string]any{"key_id": k.ID, "name": k.Name, "disabled": k.Disabled}
	if k.ExpiresAt != nil {
		out["expires_at"] = k.ExpiresAt.UTC().Format(time.RFC3339)
	}
	budgets, err := s.budgets.ListByScope(ctx, store.ScopeAPIKey, id)
	if err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	for _, b := range budgets {
		since := budget.PeriodStart(b.Period, time.Now())
		costMicros, tokens, err := s.usage.SpendAndTokens(ctx, b.ScopeKind, b.ScopeID, since)
		if err != nil {
			writeError(w, 500, "internal server error")
			return
		}
		out["billed_tokens"] = tokens
		out["spent_usd"] = float64(costMicros) / 1_000_000
		if b.LimitTokens > 0 {
			out["limit_tokens"] = b.LimitTokens
		}
		if b.LimitMicros > 0 {
			out["limit_usd"] = float64(b.LimitMicros) / 1_000_000
		}
		break // single key-level budget
	}
	if _, ok := out["billed_tokens"]; !ok {
		out["billed_tokens"] = 0
	}
	writeJSON(w, http.StatusOK, out)
}

// provisionListModels returns every model that carries a routing decision:
// custom models, their multipliers, and the per-provider disabled list, so a
// remote storefront admin can render one merged editable table.
func (s *Server) provisionListModels(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	multipliers, err := s.db.Multipliers().List(r.Context())
	if err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	mults := make([]map[string]any, 0, len(multipliers))
	for _, m := range multipliers {
		mults = append(mults, map[string]any{
			"provider": m.Provider, "model": m.Model,
			"multiplier": float64(m.MultiplierMicros) / 1_000_000.0,
		})
	}
	custom, err := s.db.CustomProviders().ListModels(r.Context(), store.DefaultTenantID)
	if err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	models := make([]map[string]any, 0, len(custom))
	for _, cm := range custom {
		models = append(models, map[string]any{"provider": cm.ProviderID, "model": cm.ModelID})
	}
	disabled := map[string][]string{}
	if s.settings != nil {
		// Providers with custom models are the ones the storefront manages.
		seen := map[string]bool{}
		for _, cm := range custom {
			if seen[cm.ProviderID] {
				continue
			}
			seen[cm.ProviderID] = true
			disabled[cm.ProviderID] = s.loadDisabledModels(r.Context(), cm.ProviderID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models, "multipliers": mults, "disabled": disabled})
}

// provisionUpsertMultiplier mirrors adminUpsertMultiplier behind the
// provisioning token so the storefront can push billing multipliers.
func (s *Server) provisionUpsertMultiplier(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	var body struct {
		Provider         string   `json:"provider"`
		Model            string   `json:"model"`
		Multiplier       *float64 `json:"multiplier"`
		MultiplierMicros *int64   `json:"multiplier_micros"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Provider = strings.TrimSpace(body.Provider)
	body.Model = strings.TrimSpace(body.Model)
	if body.Provider == "" || body.Model == "" {
		writeError(w, http.StatusBadRequest, "provider and model are required")
		return
	}
	var micros int64
	switch {
	case body.MultiplierMicros != nil:
		micros = *body.MultiplierMicros
	case body.Multiplier != nil:
		micros = int64(*body.Multiplier*1_000_000 + 0.5)
	default:
		writeError(w, http.StatusBadRequest, "multiplier or multiplier_micros is required")
		return
	}
	if micros <= 0 {
		writeError(w, http.StatusBadRequest, "multiplier must be greater than 0")
		return
	}
	if micros > 1_000_000_000 {
		writeError(w, http.StatusBadRequest, "multiplier too large (max 1000x)")
		return
	}
	if err := s.db.Multipliers().Upsert(r.Context(), body.Provider, body.Model, micros, time.Now().UTC().Format(time.RFC3339)); err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": body.Provider, "model": body.Model, "multiplier_micros": micros})
}

// provisionDeleteMultiplier reverts a provider/model pair to the 1.0x default.
func (s *Server) provisionDeleteMultiplier(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	provider := strings.TrimSpace(r.URL.Query().Get("provider"))
	model := strings.TrimSpace(r.URL.Query().Get("model"))
	if provider == "" || model == "" {
		writeError(w, http.StatusBadRequest, "provider and model query params are required")
		return
	}
	if err := s.db.Multipliers().Delete(r.Context(), provider, model); err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// provisionSetDisabledModels replaces the disabled-model list for a provider
// (full-state PUT semantics under POST for broad client compatibility). An
// empty ids array re-enables everything.
func (s *Server) provisionSetDisabledModels(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	var body struct {
		Provider string   `json:"provider"`
		IDs      []string `json:"ids"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Provider = strings.TrimSpace(body.Provider)
	if body.Provider == "" {
		writeError(w, http.StatusBadRequest, "provider is required")
		return
	}
	if body.IDs == nil {
		body.IDs = []string{}
	}
	if err := s.saveDisabledModels(r.Context(), body.Provider, body.IDs); err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": body.Provider, "ids": body.IDs})
}
