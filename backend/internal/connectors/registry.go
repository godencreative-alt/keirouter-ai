package connectors

import (
	"fmt"

	"github.com/mydisha/keirouter/backend/internal/core"
)

// Registry resolves connectors by provider id. It is built once at startup from
// the provider catalog and is read-only thereafter, so it is safe for
// concurrent use without locking.
type Registry struct {
	byID map[string]core.Connector
}

// NewRegistry builds a registry from the given connectors.
func NewRegistry(conns ...core.Connector) *Registry {
	m := make(map[string]core.Connector, len(conns))
	for _, c := range conns {
		m[c.ID()] = c
	}
	return &Registry{byID: m}
}

// Get returns the connector for a provider id. Built-in connectors are resolved
// from the static map; user-defined dynamic provider instances are built on
// demand so newly-added custom providers are routable without a restart.
func (r *Registry) Get(provider string) (core.Connector, error) {
	if c, ok := r.byID[provider]; ok {
		return c, nil
	}
	if c, ok := dynamicConnector(provider); ok {
		return c, nil
	}
	return nil, fmt.Errorf("connectors: no connector for provider %q", provider)
}

// Has reports whether a provider is registered (built-in or dynamic).
func (r *Registry) Has(provider string) bool {
	if _, ok := r.byID[provider]; ok {
		return true
	}
	_, ok := DynamicProviderByID(provider)
	return ok
}


// Providers returns the registered provider ids.
func (r *Registry) Providers() []string {
	out := make([]string, 0, len(r.byID))
	for id := range r.byID {
		out = append(out, id)
	}
	return out
}

// DefaultRegistry builds the built-in connector set from the provider catalog.
// Each entry maps a provider id to its dialect and default endpoint.
//
// Only providers whose upstream dialect KeiRouter can natively drive get a
// connector: OpenAI Chat Completions, Anthropic Messages, and the Gemini
// dialects (API-key Gemini plus the GeminiCLI/Antigravity OAuth transports).
func DefaultRegistry() *Registry {
	var conns []core.Connector
	for _, p := range Catalog() {
		switch {
		case p.Dialect == core.DialectAnthropic:
			conns = append(conns, NewAnthropic(p.ID, p.BaseURL))
			RegisterLiveModelSource(p.ID, &AnthropicCompatibleModelSource{provider: p.ID, defaultBase: p.BaseURL})
		case p.Dialect == core.DialectOpenAI:
			conns = append(conns, NewOpenAICompatible(p.ID, p.BaseURL))
			// Register live model discovery: fetches GET /models from the
			// upstream so providers without a static catalog auto-discover
			// their models at runtime.
			RegisterLiveModelSource(p.ID, &OpenAICompatibleModelSource{provider: p.ID, defaultBase: p.BaseURL})
		case p.Dialect == core.DialectGemini:
			conns = append(conns, NewGemini(p.ID, p.BaseURL))
		case p.Dialect == core.DialectGeminiCLI:
			conns = append(conns, NewGeminiCLI(p.ID, p.BaseURL))
		case p.Dialect == core.DialectAntigravity:
			ag := NewAntigravity(p.ID, p.BaseURL)
			conns = append(conns, ag)
			// Model listing for Antigravity is manual-only: the dashboard's
			// import-models action calls this source on demand.
			RegisterLiveModelSource(p.ID, ag)
		default:
			// Dialect not drivable; skip connector creation.
		}
	}
	return NewRegistry(conns...)
}

// DrivableDialect reports whether KeiRouter has a connector that can drive the
// given upstream dialect today.
func DrivableDialect(d core.Dialect) bool {
	switch d {
	case core.DialectOpenAI, core.DialectAnthropic, core.DialectGemini,
		core.DialectGeminiCLI, core.DialectAntigravity:
		return true
	default:
		return false
	}
}
