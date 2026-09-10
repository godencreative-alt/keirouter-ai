package gateway

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mydisha/keirouter/backend/internal/crypto"
	"github.com/mydisha/keirouter/backend/internal/store"
)

// provisionImportKey lets the storefront migrate legacy GodenTopUp buyer keys
// (sk-gdn-...) into the router with their quota, already-consumed tokens, and
// expiry intact. It is idempotent on the key's lookup hash: re-importing the
// same plaintext updates quota/usage/name instead of duplicating the key.
func (s *Server) provisionImportKey(w http.ResponseWriter, r *http.Request) {
	if !s.provisionGuard(w, r) {
		return
	}
	var body struct {
		Name          string    `json:"name"`
		Key           string    `json:"key"`
		QuotaTokens   int64     `json:"quota_tokens"`
		UsedTokens    int64     `json:"used_tokens"`
		ExpiresAt     string    `json:"expires_at"`
		AllowedModels []string  `json:"allowed_models"`
		ChainName     string    `json:"chain_name"`
		ExternalRef   string    `json:"external_ref"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Key = strings.TrimSpace(body.Key)
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if body.Key == "" {
		writeError(w, http.StatusBadRequest, "key is required")
		return
	}
	if !strings.HasPrefix(body.Key, crypto.KeyPrefix) {
		writeError(w, http.StatusBadRequest, "key must carry the sk-gdn- prefix")
		return
	}
	if body.QuotaTokens < 0 {
		writeError(w, http.StatusBadRequest, "quota_tokens must not be negative")
		return
	}
	if body.UsedTokens < 0 {
		writeError(w, http.StatusBadRequest, "used_tokens must not be negative")
		return
	}
	if body.UsedTokens > body.QuotaTokens {
		writeError(w, http.StatusBadRequest, "used_tokens must not exceed quota_tokens")
		return
	}
	var expiresAt *time.Time
	if body.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, body.ExpiresAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "expires_at must be RFC3339")
			return
		}
		if !t.After(time.Now()) {
			writeError(w, http.StatusBadRequest, "expires_at must be in the future")
			return
		}
		expiresAt = &t
	}

	lookup := crypto.LookupHash(body.Key)
	keyHash, err := crypto.HashAPIKey(body.Key)
	if err != nil {
		writeError(w, 500, "hash failed")
		return
	}
	display := crypto.MaskKey(body.Key)
	now := time.Now()

	// Resolve optional chain to an allow-list, mirroring provisionCreateKey.
	var allowed []string
	chainName := strings.TrimSpace(body.ChainName)
	if chainName != "" && s.chains != nil {
		chains, err := s.chains.ListByTenant(r.Context(), store.DefaultTenantID)
		if err != nil {
			writeError(w, 500, "internal server error")
			return
		}
		found := false
		for i := range chains {
			if chains[i].Name != chainName {
				continue
			}
			found = true
			for _, step := range chains[i].Steps {
				allowed = append(allowed, step.Provider+"/"+step.Model)
			}
			break
		}
		if !found {
			writeError(w, http.StatusBadRequest, "chain not found")
			return
		}
	}
	if len(body.AllowedModels) > 0 {
		allowed = body.AllowedModels
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, 500, "transaction start failed")
		return
	}
	defer tx.Rollback()

	// Idempotency: an existing key with the same lookup hash is updated,
	// never duplicated.
	var (
		keyID    string
		created  bool
		name     = body.Name
		project  string
	)
	existing, err := s.identity.Keys().FindByLookup(r.Context(), lookup)
	switch {
	case err == nil:
		keyID = existing.ID
		project = existing.ProjectID
		if _, err := tx.ExecContext(r.Context(), `UPDATE api_keys SET name = ?, key_hash = ?, display = ?, expires_at = ?, disabled = 0 WHERE id = ?`,
			name, keyHash, display, formatTimePtr(expiresAt), keyID); err != nil {
			writeError(w, 500, "internal server error: update key")
			return
		}
	case errors.Is(err, store.ErrNotFound):
		keyID = uuid.NewString()
		// external_ref is accepted for storefront idempotency/auditing but is
		// deliberately not written to project_id (which is a foreign key).
		rec := store.APIKey{
			ID: keyID, TenantID: store.DefaultTenantID, ProjectID: project,
			Name: name, KeyHash: keyHash, LookupHash: lookup, Display: display,
			ExpiresAt: expiresAt, CreatedAt: now,
		}
		if err := s.identity.Keys().CreateOnTx(r.Context(), tx, rec); err != nil {
			writeError(w, 500, "internal server error")
			return
		}
		created = true
	default:
		writeError(w, 500, "internal server error")
		return
	}

	if len(allowed) > 0 {
		if err := s.identity.Keys().SetAllowedModelsOnTx(r.Context(), tx, keyID, allowed); err != nil {
			writeError(w, 500, "internal server error")
			return
		}
	}

	// Upsert the per-key budget so hard cutoff matches the migrated quota.
	if body.QuotaTokens > 0 {
		if err := upsertKeyBudgetOnTx(r.Context(), tx, s, keyID, body.QuotaTokens); err != nil {
			writeError(w, 500, "internal server error")
			return
		}
	}

	// Seed historical consumption so remaining quota is preserved. Replace
	// any earlier seed (client = "import") instead of accumulating on re-run.
	if body.UsedTokens > 0 {
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM usage_records WHERE api_key_id = ? AND client = 'import'`, keyID); err != nil {
			writeError(w, 500, "internal server error")
			return
		}
		seed := store.UsageRecord{
			ID: uuid.NewString(), TenantID: store.DefaultTenantID, APIKeyID: keyID,
			Provider: "import", Model: "legacy-migration", Client: "import",
			Status: "success", BilledTokens: int(body.UsedTokens), UsageSource: "estimated",
			PricingStatus: "estimated", PricingSource: "legacy",
			CreatedAt:     now,
		}
		if err := store.RecordUsageOnTx(r.Context(), tx, seed); err != nil {
			writeError(w, 500, "internal server error")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, 500, "transaction commit failed")
		return
	}

	status := http.StatusCreated
	if !created {
		status = http.StatusOK
	}
	resp := map[string]any{"id": keyID, "name": name, "display": display, "created": created}
	if s.cfg.Server.PublicBaseURL != "" {
		resp["base_url"] = strings.TrimRight(s.cfg.Server.PublicBaseURL, "/")
	}
	writeJSON(w, status, resp)
}

// formatTimePtr renders an optional time for direct SQL writes in the same
// format the store layer uses.
func formatTimePtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// upsertKeyBudgetOnTx ensures exactly one total-period hard-cutoff budget row
// with the given token limit exists for the key.
func upsertKeyBudgetOnTx(ctx context.Context, tx *sql.Tx, s *Server, keyID string, limitTokens int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM budgets WHERE scope_kind = 'api_key' AND scope_id = ? AND period = 'total'`, keyID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ids) == 0 {
		now := time.Now()
		b := store.Budget{ID: uuid.NewString(), TenantID: store.DefaultTenantID, ScopeKind: store.ScopeAPIKey, ScopeID: keyID,
			LimitTokens: limitTokens, Period: "total", AlertPct: 80, HardCutoff: true, CreatedAt: now, UpdatedAt: now}
		return s.budgets.CreateOnTx(ctx, tx, b)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE budgets SET limit_tokens = ?, updated_at = ? WHERE id = ?`,
		limitTokens, time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), ids[0]); err != nil {
		return err
	}
	// Drop duplicates so re-imports leave exactly one total budget.
	for _, id := range ids[1:] {
		if _, err := tx.ExecContext(ctx, `DELETE FROM budgets WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}
