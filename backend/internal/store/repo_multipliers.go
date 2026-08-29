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
