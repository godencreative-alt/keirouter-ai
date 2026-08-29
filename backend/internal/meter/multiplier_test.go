package meter

import (
	"context"
	"testing"

	"github.com/mydisha/keirouter/backend/internal/core"
	"github.com/mydisha/keirouter/backend/internal/store"
)

func TestBilledTokensAppliesMultiplier(t *testing.T) {
	for _, tc := range []struct {
		name             string
		raw              int
		multiplierMicros int64
		want             int
	}{
		{"one x", 100, 1_000_000, 100},
		{"one point three x", 100, 1_300_000, 130},
		{"six x", 100, 6_000_000, 600},
		{"ceils partial token", 101, 1_300_000, 132},
		{"legacy zero falls back to raw", 101, 0, 101},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := billedTokens(tc.raw, tc.multiplierMicros); got != tc.want {
				t.Fatalf("billedTokens(%d, %d) = %d, want %d", tc.raw, tc.multiplierMicros, got, tc.want)
			}
		})
	}
}

// captureStore records the single usage row written by Meter.Record.
type captureStore struct{ rec store.UsageRecord }

func (s *captureStore) Record(_ context.Context, u store.UsageRecord) error {
	s.rec = u
	return nil
}

func (s *captureStore) RecordBatch(_ context.Context, records []store.UsageRecord) error {
	for _, u := range records {
		s.rec = u
	}
	return nil
}

// fixedMultipliers is a MultiplierSource returning one configured value.
type fixedMultipliers struct{ micros int64 }

func (f fixedMultipliers) Multiplier(context.Context, string, string) (int64, error) {
	return f.micros, nil
}

func TestRecordPersistsBilledTokensAndKeepsRawTokens(t *testing.T) {
	cs := &captureStore{}
	m := New(cs, nil, nil)
	m.SetMultiplierSource(fixedMultipliers{micros: 6_000_000})

	if _, err := m.Record(context.Background(), Event{
		TenantID: "t1", Provider: "anthropic", Model: "claude-opus-4-7",
		Usage: core.Usage{PromptTokens: 70, CompletionTokens: 31},
	}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}

	if cs.rec.BilledTokens != 606 {
		t.Fatalf("BilledTokens = %d, want 606", cs.rec.BilledTokens)
	}
	if cs.rec.PromptTokens != 70 || cs.rec.CompletionTokens != 31 {
		t.Fatalf("raw tokens mutated: prompt=%d completion=%d, want 70/31",
			cs.rec.PromptTokens, cs.rec.CompletionTokens)
	}
}

func TestRecordDefaultsToUnitMultiplierWithoutSource(t *testing.T) {
	cs := &captureStore{}
	m := New(cs, nil, nil)

	if _, err := m.Record(context.Background(), Event{
		TenantID: "t1", Provider: "openai", Model: "gpt-5",
		Usage: core.Usage{PromptTokens: 40, CompletionTokens: 2},
	}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}

	if cs.rec.BilledTokens != 42 {
		t.Fatalf("BilledTokens = %d, want 42", cs.rec.BilledTokens)
	}
}
