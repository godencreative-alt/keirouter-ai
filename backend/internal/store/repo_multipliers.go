package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// MultiplierRepo resolves per-model billing multipliers. A missing row means
// the model bills at 1.0x (1_000_000 micros).
type MultiplierRepo struct{ db *DB }

// Multipliers returns the multiplier repository.
func (db *DB) Multipliers() *MultiplierRepo { return &MultiplierRepo{db: db} }

// Multiplier returns the configured multiplier in micro units for a
// provider/model pair, defaulting to 1.0x when no row exists.
func (r *MultiplierRepo) Multiplier(ctx context.Context, provider, model string) (int64, error) {
	q := r.db.rebind(`SELECT multiplier_micros FROM model_multipliers WHERE provider = ? AND model = ?`)
	var micros int64
	switch err := r.db.sql.QueryRowContext(ctx, q, provider, model).Scan(&micros); {
	case errors.Is(err, sql.ErrNoRows):
		return 1_000_000, nil
	case err != nil:
		return 0, fmt.Errorf("store: model multiplier: %w", err)
	default:
		return micros, nil
	}
}

// ModelMultiplier is a single per-model billing multiplier row.
type ModelMultiplier struct {
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	MultiplierMicros int64  `json:"multiplier_micros"`
	UpdatedAt        string `json:"updated_at"`
}

// List returns every configured multiplier, ordered by provider then model.
func (r *MultiplierRepo) List(ctx context.Context) ([]ModelMultiplier, error) {
	q := r.db.rebind(`SELECT provider, model, multiplier_micros, updated_at FROM model_multipliers ORDER BY provider, model`)
	rows, err := r.db.sql.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("store: list multipliers: %w", err)
	}
	defer rows.Close()
	var out []ModelMultiplier
	for rows.Next() {
		var m ModelMultiplier
		if err := rows.Scan(&m.Provider, &m.Model, &m.MultiplierMicros, &m.UpdatedAt); err != nil {
			return nil, fmt.Errorf("store: scan multiplier: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Upsert sets the multiplier for a provider/model pair. updatedAt is an
// RFC3339 string so the storage shape matches the rest of the schema.
func (r *MultiplierRepo) Upsert(ctx context.Context, provider, model string, micros int64, updatedAt string) error {
	q := r.db.rebind(`INSERT INTO model_multipliers (provider, model, multiplier_micros, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(provider, model) DO UPDATE SET multiplier_micros = excluded.multiplier_micros, updated_at = excluded.updated_at`)
	if _, err := r.db.sql.ExecContext(ctx, q, provider, model, micros, updatedAt); err != nil {
		return fmt.Errorf("store: upsert multiplier: %w", err)
	}
	return nil
}

// Delete removes a multiplier row, reverting the pair to the 1.0x default.
func (r *MultiplierRepo) Delete(ctx context.Context, provider, model string) error {
	q := r.db.rebind(`DELETE FROM model_multipliers WHERE provider = ? AND model = ?`)
	if _, err := r.db.sql.ExecContext(ctx, q, provider, model); err != nil {
		return fmt.Errorf("store: delete multiplier: %w", err)
	}
	return nil
}
