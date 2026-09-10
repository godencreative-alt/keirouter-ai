package core

import "encoding/json"

// Dialect identifies an API wire format spoken by a client or a provider.
type Dialect string

const (
	DialectOpenAI    Dialect = "openai"    // /v1/chat/completions
	DialectAnthropic Dialect = "anthropic" // /v1/messages
	DialectGemini    Dialect = "gemini"    // :generateContent

	// Provider-specific upstream dialects kept for Gemini OAuth-backed providers.
	DialectGeminiCLI   Dialect = "gemini_cli"  // Google CloudCode internal
	DialectAntigravity Dialect = "antigravity" // Antigravity CloudCode
)

// ChatRequest is the canonical, dialect-independent representation of a chat
// completion request. The transform layer parses inbound bodies into this and
// renders it back out per the target connector's dialect.
type ChatRequest struct {
	// Model is the requested model id, already stripped of any router alias
	// prefix (e.g. "kr/claude-sonnet-4.5" -> "claude-sonnet-4.5").
	Model string `json:"model"`

	Messages []Message `json:"messages"`

	// System holds top-level system instructions hoisted out of Messages for
	// dialects that carry them separately (Anthropic, Gemini).
	System string `json:"system,omitempty"`

	Tools      []Tool   `json:"tools,omitempty"`
	ToolChoice any      `json:"tool_choice,omitempty"`
	Stop       []string `json:"stop,omitempty"`

	Temperature *float64 `json:"temperature,omitempty"`
	TopP        *float64 `json:"top_p,omitempty"`
	MaxTokens   *int     `json:"max_tokens,omitempty"`

	// Stream requests an incremental SSE response.
	Stream bool `json:"stream"`

	// IncludeUsage reflects the client's opt-in to receive a usage event on the
	// streaming response (OpenAI's stream_options.include_usage). When set, the
	// pipeline guarantees a final usage event is emitted to the client even if
	// the upstream provider never reports one — synthesizing an estimate as a
	// fallback. Router-internal; never serialized upstream.
	IncludeUsage bool `json:"-"`

	// Reasoning controls extended thinking / reasoning effort where supported.
	Reasoning *ReasoningConfig `json:"reasoning,omitempty"`

	// ResponseFormat carries structured-output constraints (json_schema, etc).
	ResponseFormat json.RawMessage `json:"response_format,omitempty"`

	// Metadata is router-internal context (not serialized upstream) such as the
	// originating client and the resolved capability requirements.
	Metadata RequestMetadata `json:"-"`

	// Extra preserves dialect-specific fields the canonical model does not model
	// explicitly, so they can be passed through on same-dialect routing.
	Extra map[string]json.RawMessage `json:"-"`
}

// ReasoningConfig expresses extended-thinking intent in a provider-neutral way.
type ReasoningConfig struct {
	// Effort is one of "low", "medium", "high" (maps to provider knobs).
	Effort string `json:"effort,omitempty"`
	// MaxTokens caps the thinking budget where the provider supports it.
	MaxTokens int `json:"max_tokens,omitempty"`
}

// Tool is a function/tool definition advertised to the model.
type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Parameters is a JSON Schema object describing the tool arguments.
	Parameters json.RawMessage `json:"parameters,omitempty"`
}

// RequestMetadata is router-internal context attached during the pipeline.
type RequestMetadata struct {
	// ClientKind is the detected calling tool.
	ClientKind string
	// SourceDialect is the wire format the client used.
	SourceDialect Dialect
	// APIKeyID is the id of the authenticated KeiRouter key (for metering/audit).
	APIKeyID string
	// TenantID / ProjectID scope the request for multi-tenant deployments.
	TenantID  string
	ProjectID string
	// RequestID is generated at the gateway edge and propagated through the
	// pipeline so audit log rows can be correlated with usage records.
	RequestID string
	// Provider is the resolved upstream provider alias (openai, anthropic, ...).
	// Populated by the gateway after dispatcher target resolution.
	Provider string
	// ChainID is the routing chain id when the request was routed through one
	// (empty for direct provider/model targeting).
	ChainID string
	// ContextAffinityKey is a privacy-safe, stable conversation/session key used
	// to keep account routing and provider-side session/cache IDs sticky across
	// fallback and follow-up requests.
	ContextAffinityKey string
	// RequiredCapabilities the chosen model must satisfy (anti-downgrade guard).
	RequiredCapabilities CapabilitySet
}
