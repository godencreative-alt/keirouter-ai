package meter

import "context"

// unitMultiplierMicros is the 1.0x multiplier in micro units.
const unitMultiplierMicros int64 = 1_000_000

// MultiplierSource resolves the billing multiplier for a provider/model pair in
// micro units (1_000_000 == 1.0x). *store.MultiplierRepo satisfies it.
type MultiplierSource interface {
	Multiplier(ctx context.Context, provider, model string) (int64, error)
}

// SetMultiplierSource installs the billing multiplier lookup. When unset every
// request bills at 1.0x, so raw tokens and billed tokens stay identical.
func (m *Meter) SetMultiplierSource(s MultiplierSource) { m.multipliers = s }

// resolveMultiplier returns the multiplier for provider/model, falling back to
// 1.0x when no source is installed or the lookup fails. Billing must never
// block metering, and 1.0x is the only safe default.
func (m *Meter) resolveMultiplier(ctx context.Context, provider, model string) int64 {
	if m.multipliers == nil {
		return unitMultiplierMicros
	}
	micros, err := m.multipliers.Multiplier(ctx, provider, model)
	if err != nil || micros <= 0 {
		return unitMultiplierMicros
	}
	return micros
}

// billedTokens scales raw tokens by multiplierMicros, rounding up so a partial
// token is always charged. A zero or negative multiplier means "not configured"
// and bills the raw total unchanged, which keeps legacy rows readable.
func billedTokens(raw int, multiplierMicros int64) int {
	if raw <= 0 {
		return 0
	}
	if multiplierMicros <= 0 || multiplierMicros == unitMultiplierMicros {
		return raw
	}
	scaled := int64(raw)*multiplierMicros + unitMultiplierMicros - 1
	return int(scaled / unitMultiplierMicros)
}
