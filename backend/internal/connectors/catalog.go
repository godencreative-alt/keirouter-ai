package connectors

import "github.com/mydisha/keirouter/backend/internal/core"

// RegionOption describes one selectable region for a provider that has
// region-based endpoints.
type RegionOption struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	BaseURL string `json:"base_url"`
}

// ProviderSpec describes a built-in provider: its id, the wire dialect it
// speaks, its default endpoint, the service kinds it serves, and the metadata
// the dashboard renders (display name, alias, brand color, auth modes, etc.).
type ProviderSpec struct {
	ID          string
	DisplayName string
	// Alias is the short code accepted in model strings (e.g. "ds" -> deepseek).
	Alias   string
	Dialect core.Dialect
	BaseURL string
	// AuthKind is the default authentication mechanism (api_key, oauth, none).
	AuthKind string
	// AuthModes lists every supported auth mechanism (a provider may offer both
	// OAuth and API key). Defaults to [AuthKind] when empty.
	AuthModes []string
	// ServiceKinds enumerates the capabilities this provider serves. Empty means
	// LLM-only (the conservative default).
	ServiceKinds []core.ServiceKind
	// Color is the brand color used by the dashboard (hex).
	Color string
	// Website is the provider's marketing/console URL.
	Website string
	// APIKeyURL is where a user mints an API key for this provider.
	APIKeyURL string
	// Deprecated marks providers that carry usage risk (unofficial OAuth, etc.).
	Deprecated bool
	// Hidden hides the provider from the default dashboard listing.
	Hidden bool
	// Pinned providers appear at the top of the dashboard listing.
	Pinned bool
	// SkipValidation skips upstream credential probing during account creation.
	// Used for providers behind WAF/CDN that block server-side requests.
	SkipValidation bool
	// Notice is a short human-readable note shown in the dashboard.
	Notice string
	// Pricing (USD per million tokens) used for cost estimation. Zero means
	// free or unknown.
	InputPerM  float64
	OutputPerM float64
	// Regions lists selectable endpoint regions for providers with region-based
	// URLs. When set, the dashboard shows a region
	// dropdown instead of a free-text base URL field.
	Regions []RegionOption `json:"regions,omitempty"`
	// DefaultRegion is the pre-selected region id when Regions is non-empty.
	DefaultRegion string `json:"default_region,omitempty"`
	// Custom marks user-defined dynamic provider instances (not part of the
	// built-in static catalog). These are editable and deletable.
	Custom bool `json:"custom,omitempty"`
}

// llm is shorthand for the default LLM-only service kind slice.
func llm(extra ...core.ServiceKind) []core.ServiceKind {
	return append([]core.ServiceKind{core.ServiceLLM}, extra...)
}

// Catalog returns the built-in provider specs. It covers: free OAuth
// providers, free-tier providers, OAuth providers, and OpenAI/Anthropic/Gemini-compatible API-key providers.
//
// Dialect determines which connector backs a provider. Providers whose upstream
// dialect KeiRouter does not yet drive natively remain in the catalog for
// discovery and account management, but are not routable until a dedicated
// connector lands.
func Catalog() []ProviderSpec {
	built := append(append(append(
		pinnedProviders(),
		freeProviders()...),
		oauthProviders()...),
		apiKeyProviders()...)
	// Append user-defined dynamic provider instances so they participate in
	// discovery, account management, and provider/alias resolution.
	return append(built, dynamicSpecs()...)
}

// pinnedProviders are always-visible entries shown at the top of the listing.
func pinnedProviders() []ProviderSpec {
	return []ProviderSpec{
		{ID: "custom-openai", DisplayName: "Custom (OpenAI-compatible)", Alias: "custom-openai", Dialect: core.DialectOpenAI,
			BaseURL: "", AuthKind: "api_key", ServiceKinds: llm(), Pinned: true},
		{ID: "custom-anthropic", DisplayName: "Custom (Anthropic-compatible)", Alias: "custom-anthropic", Dialect: core.DialectAnthropic,
			BaseURL: "", AuthKind: "api_key", ServiceKinds: llm(), Pinned: true},
	}
}

// freeProviders are subscription/OAuth-session providers (use at your own risk).
func freeProviders() []ProviderSpec {
	risk := "Uses a subscription/OAuth session not licensed for proxy use. Account may be restricted. Use at your own risk."
	return []ProviderSpec{
		{ID: "gemini-cli", DisplayName: "Gemini CLI", Alias: "gc", Dialect: core.DialectGeminiCLI,
			BaseURL:  "https://cloudcode-pa.googleapis.com/v1internal",
			AuthKind: "oauth", AuthModes: []string{"oauth"}, ServiceKinds: llm(),
			Color: "#4285F4", Website: "https://github.com/google-gemini/gemini-cli", Deprecated: true, Notice: risk},
		{ID: "openrouter", DisplayName: "OpenRouter", Alias: "openrouter", Dialect: core.DialectOpenAI,
			BaseURL: "https://openrouter.ai/api/v1", AuthKind: "api_key",
			ServiceKinds: llm(core.ServiceEmbedding, core.ServiceImageToText), Color: "#F97316",
			Website: "https://openrouter.ai", APIKeyURL: "https://openrouter.ai/settings/keys",
			Notice: "Free tier: 27+ free models, no credit card, 200 req/day."},
		{ID: "nvidia", DisplayName: "NVIDIA NIM", Alias: "nvidia", Dialect: core.DialectOpenAI,
			BaseURL: "https://integrate.api.nvidia.com/v1", AuthKind: "api_key",
			ServiceKinds: llm(core.ServiceTTS, core.ServiceEmbedding), Color: "#76B900",
			Website: "https://developer.nvidia.com/nim", APIKeyURL: "https://build.nvidia.com/settings/api-keys"},
		{ID: "vllm", DisplayName: "vLLM", Alias: "vllm", Dialect: core.DialectOpenAI,
			BaseURL: "http://localhost:8000/v1", AuthKind: "none", AuthModes: []string{"none", "api_key"},
			ServiceKinds: llm(core.ServiceEmbedding), Color: "#FA5C1D",
			Website: "https://docs.vllm.ai",
			Notice:  "Self-hosted vLLM OpenAI-compatible server. Set base URL to your vLLM endpoint; provide an API key only if you started vLLM with --api-key. Requires KEIROUTER_SECURITY__ALLOW_PRIVATE_BASE_URL=true when pointing at loopback or LAN hosts."},
		{ID: "gemini", DisplayName: "Gemini", Alias: "gemini", Dialect: core.DialectGemini,
			BaseURL: "https://generativelanguage.googleapis.com/v1beta", AuthKind: "api_key",
			ServiceKinds: llm(core.ServiceEmbedding, core.ServiceImage, core.ServiceSearch, core.ServiceTTS, core.ServiceSTT, core.ServiceImageToText),
			Color:        "#4285F4", Website: "https://ai.google.dev", APIKeyURL: "https://aistudio.google.com/app/apikey"},
		{ID: "byteplus", DisplayName: "BytePlus ModelArk", Alias: "bpm", Dialect: core.DialectOpenAI,
			BaseURL: "https://ark.ap-southeast.bytepluses.com/api/coding/v3", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#2563EB", Website: "https://console.byteplus.com/ark"},
	}
}

// oauthProviders authenticate via OAuth (some also accept an API key).
func oauthProviders() []ProviderSpec {
	risk := "Uses a subscription/OAuth session not licensed for proxy use. Account may be restricted. Use at your own risk."
	return []ProviderSpec{
		{ID: "claude", DisplayName: "Claude Code", Alias: "cc", Dialect: core.DialectAnthropic,
			BaseURL: "https://api.anthropic.com/v1", AuthKind: "oauth", AuthModes: []string{"oauth"}, ServiceKinds: llm(),
			Color: "#D97757", Website: "https://claude.ai", Deprecated: true, Notice: risk},
		{ID: "antigravity", DisplayName: "Antigravity", Alias: "ag", Dialect: core.DialectAntigravity,
			BaseURL: "https://daily-cloudcode-pa.googleapis.com", AuthKind: "oauth", AuthModes: []string{"oauth"}, ServiceKinds: llm(),
			Color: "#F59E0B", Website: "https://antigravity.google", Deprecated: true, Notice: risk},
	}
}

// apiKeyProviders is the large API-key-authenticated provider set.
func apiKeyProviders() []ProviderSpec {
	return []ProviderSpec{
		{ID: "openai", DisplayName: "OpenAI", Alias: "openai", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.openai.com/v1", AuthKind: "api_key",
			ServiceKinds: llm(core.ServiceEmbedding, core.ServiceTTS, core.ServiceSTT, core.ServiceImage, core.ServiceSearch),
			Color:        "#10A37F", Website: "https://platform.openai.com", APIKeyURL: "https://platform.openai.com/api-keys",
			InputPerM: 2.5, OutputPerM: 10},
		{ID: "anthropic", DisplayName: "Anthropic", Alias: "anthropic", Dialect: core.DialectAnthropic,
			BaseURL: "https://api.anthropic.com/v1", AuthKind: "api_key", ServiceKinds: llm(core.ServiceImageToText),
			Color: "#D97757", Website: "https://console.anthropic.com", APIKeyURL: "https://console.anthropic.com/settings/keys",
			InputPerM: 3, OutputPerM: 15},
		{ID: "deepseek", DisplayName: "DeepSeek", Alias: "ds", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.deepseek.com", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#4D6BFE", Website: "https://deepseek.com", APIKeyURL: "https://platform.deepseek.com/api_keys",
			InputPerM: 0.14, OutputPerM: 0.28},
		{ID: "glm", DisplayName: "GLM Coding", Alias: "glm", Dialect: core.DialectAnthropic,
			BaseURL: "https://api.z.ai/api/anthropic/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#2563EB", Website: "https://open.bigmodel.cn", APIKeyURL: "https://open.bigmodel.cn/usercenter/apikeys",
			InputPerM: 0.6, OutputPerM: 0.6},
		{ID: "glm-cn", DisplayName: "GLM (China)", Alias: "glm-cn", Dialect: core.DialectOpenAI,
			BaseURL: "https://open.bigmodel.cn/api/coding/paas/v4", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#DC2626", Website: "https://open.bigmodel.cn", APIKeyURL: "https://open.bigmodel.cn/usercenter/apikeys",
			InputPerM: 0.6, OutputPerM: 0.6},
		{ID: "kimi", DisplayName: "Kimi", Alias: "kimi", Dialect: core.DialectAnthropic,
			BaseURL: "https://api.kimi.com/coding/v1", AuthKind: "api_key", ServiceKinds: llm(core.ServiceSearch),
			Color: "#1E3A8A", Website: "https://kimi.moonshot.cn", APIKeyURL: "https://platform.moonshot.ai/console/api-keys"},
		{ID: "minimax", DisplayName: "MiniMax Coding", Alias: "minimax", Dialect: core.DialectAnthropic,
			BaseURL: "https://api.minimax.io/anthropic/v1", AuthKind: "api_key",
			ServiceKinds: llm(core.ServiceImage, core.ServiceSearch, core.ServiceTTS, core.ServiceImageToText), Color: "#7C3AED",
			Website: "https://www.minimaxi.com", APIKeyURL: "https://platform.minimaxi.com/user-center/basic-information/interface-key",
			InputPerM: 0.2, OutputPerM: 1.1},
		{ID: "minimax-cn", DisplayName: "MiniMax (China)", Alias: "minimax-cn", Dialect: core.DialectAnthropic,
			BaseURL: "https://api.minimaxi.com/anthropic/v1", AuthKind: "api_key", ServiceKinds: llm(core.ServiceTTS),
			Color: "#DC2626", Website: "https://www.minimaxi.com"},
		{ID: "alicode", DisplayName: "Alibaba", Alias: "alicode", Dialect: core.DialectOpenAI,
			BaseURL: "https://coding.dashscope.aliyuncs.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#FF6A00", Website: "https://bailian.console.aliyun.com"},
		{ID: "alicode-intl", DisplayName: "Alibaba Intl", Alias: "alicode-intl", Dialect: core.DialectOpenAI,
			BaseURL: "https://coding-intl.dashscope.aliyuncs.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#FF6A00", Website: "https://modelstudio.console.alibabacloud.com"},
		{ID: "xiaomi-mimo", DisplayName: "Xiaomi MiMo", Alias: "mimo", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.xiaomimimo.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#FF6900", Website: "https://xiaomimimo.com",
			InputPerM: 0.2, OutputPerM: 0.6},
		{ID: "xiaomi-tokenplan", DisplayName: "Xiaomi MiMo Token Plan", Alias: "mmtp", Dialect: core.DialectOpenAI,
			BaseURL: "https://token-plan-sgp.xiaomimimo.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#FF6900", Website: "https://xiaomimimo.com",
			InputPerM: 0.2, OutputPerM: 0.6,
			Notice: "Xiaomi MiMo Token Plan subscription (API key starts with tp-). Token Plan keys are cluster-specific — select the region matching your subscription.",
			Regions: []RegionOption{
				{ID: "sgp", Label: "Singapore", BaseURL: "https://token-plan-sgp.xiaomimimo.com/v1"},
				{ID: "cn", Label: "China", BaseURL: "https://token-plan-cn.xiaomimimo.com/v1"},
				{ID: "ams", Label: "Europe", BaseURL: "https://token-plan-ams.xiaomimimo.com/v1"},
			}, DefaultRegion: "sgp"},
		{ID: "volcengine-ark", DisplayName: "Volcengine Ark", Alias: "ark", Dialect: core.DialectOpenAI,
			BaseURL: "https://ark.cn-beijing.volces.com/api/coding/v3", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#1677FF", Website: "https://ark.cn-beijing.volces.com"},
		{ID: "vercel-ai-gateway", DisplayName: "Vercel AI Gateway", Alias: "vercel", Dialect: core.DialectOpenAI,
			BaseURL: "https://ai-gateway.vercel.sh/v1", AuthKind: "api_key", ServiceKinds: llm(core.ServiceImageToText),
			Color: "#111827", Website: "https://vercel.com/ai-gateway"},
		{ID: "azure", DisplayName: "Azure OpenAI", Alias: "azure", Dialect: core.DialectOpenAI,
			BaseURL: "", AuthKind: "api_key", ServiceKinds: llm(), Color: "#0078D4",
			Website: "https://azure.microsoft.com/en-us/products/ai-services/openai-service"},
		{ID: "groq", DisplayName: "Groq", Alias: "groq", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.groq.com/openai/v1", AuthKind: "api_key", ServiceKinds: llm(core.ServiceSTT, core.ServiceImageToText),
			Color: "#F55036", Website: "https://groq.com", APIKeyURL: "https://console.groq.com/keys",
			InputPerM: 0.59, OutputPerM: 0.79},
		{ID: "xai", DisplayName: "xAI (Grok)", Alias: "xai", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.x.ai/v1", AuthKind: "api_key", AuthModes: []string{"oauth", "api_key"},
			ServiceKinds: llm(core.ServiceSearch, core.ServiceImage, core.ServiceVideo, core.ServiceImageToText), Color: "#1DA1F2", Website: "https://x.ai",
			APIKeyURL: "https://console.x.ai"},
		{ID: "mistral", DisplayName: "Mistral", Alias: "mistral", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.mistral.ai/v1", AuthKind: "api_key", ServiceKinds: llm(core.ServiceEmbedding, core.ServiceImageToText),
			Color: "#FF7000", Website: "https://mistral.ai", APIKeyURL: "https://console.mistral.ai/api-keys"},
		{ID: "perplexity", DisplayName: "Perplexity", Alias: "pplx", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.perplexity.ai", AuthKind: "api_key", ServiceKinds: llm(core.ServiceSearch),
			Color: "#20808D", Website: "https://www.perplexity.ai", APIKeyURL: "https://www.perplexity.ai/settings/api"},
		{ID: "together", DisplayName: "Together AI", Alias: "together", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.together.xyz/v1", AuthKind: "api_key", ServiceKinds: llm(core.ServiceEmbedding),
			Color: "#0F6FFF", Website: "https://www.together.ai", APIKeyURL: "https://api.together.xyz/settings/api-keys"},
		{ID: "fireworks", DisplayName: "Fireworks AI", Alias: "fireworks", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.fireworks.ai/inference/v1", AuthKind: "api_key", ServiceKinds: llm(core.ServiceEmbedding),
			Color: "#7B2EF2", Website: "https://fireworks.ai", APIKeyURL: "https://fireworks.ai/account/api-keys"},
		{ID: "cerebras", DisplayName: "Cerebras", Alias: "cerebras", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.cerebras.ai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#FF4F00", Website: "https://www.cerebras.ai", APIKeyURL: "https://cloud.cerebras.ai/platform"},
		{ID: "cohere", DisplayName: "Cohere", Alias: "cohere", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.cohere.ai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#39594D", Website: "https://cohere.com", APIKeyURL: "https://dashboard.cohere.com/api-keys"},
		{ID: "nebius", DisplayName: "Nebius AI", Alias: "nebius", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.studio.nebius.ai/v1", AuthKind: "api_key", ServiceKinds: llm(core.ServiceEmbedding),
			Color: "#6C5CE7", Website: "https://nebius.com", APIKeyURL: "https://studio.nebius.com/settings/api-keys"},
		{ID: "siliconflow", DisplayName: "SiliconFlow", Alias: "siliconflow", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.siliconflow.cn/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#5B6EF5", Website: "https://cloud.siliconflow.com", APIKeyURL: "https://cloud.siliconflow.com/account/ak"},
		{ID: "hyperbolic", DisplayName: "Hyperbolic", Alias: "hyp", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.hyperbolic.xyz/v1", AuthKind: "api_key", ServiceKinds: llm(core.ServiceTTS),
			Color: "#00D4FF", Website: "https://hyperbolic.xyz", APIKeyURL: "https://app.hyperbolic.xyz/settings"},
		{ID: "blackbox", DisplayName: "Blackbox AI", Alias: "bb", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.blackbox.ai", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#5B5FEF", Website: "https://blackbox.ai", APIKeyURL: "https://www.blackbox.ai/api-management"},
		{ID: "chutes", DisplayName: "Chutes AI", Alias: "ch", Dialect: core.DialectOpenAI,
			BaseURL: "https://llm.chutes.ai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#111111", Website: "https://chutes.ai", APIKeyURL: "https://chutes.ai/app/api"},
		{ID: "opencode", DisplayName: "OpenCode", Alias: "oc", Dialect: core.DialectOpenAI,
			BaseURL: "https://opencode.ai/zen/go/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#E87040", Website: "https://opencode.ai", APIKeyURL: "https://opencode.ai/auth"},
		{ID: "opencode-go", DisplayName: "OpenCode Go", Alias: "ocg", Dialect: core.DialectOpenAI,
			BaseURL: "https://opencode.ai/zen/go/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#E87040", Website: "https://opencode.ai/auth", Hidden: true},
		// --- Additional providers ---
		{ID: "gitlab", DisplayName: "GitLab Duo", Alias: "gitlab", Dialect: core.DialectOpenAI,
			BaseURL: "https://gitlab.com/api/v4", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#FC6D26", Website: "https://gitlab.com", Hidden: true,
			Notice: "Connect with a GitLab personal access token (Bearer) scoped for Duo."},
		{ID: "agentrouter", DisplayName: "AgentRouter", Alias: "ar", Dialect: core.DialectOpenAI,
			BaseURL: "https://agentrouter.org/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#10B981", Website: "https://agentrouter.org",
			APIKeyURL: "https://agentrouter.org", SkipValidation: true},
		{ID: "aimlapi", DisplayName: "AIML API", Alias: "aimlapi", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.aimlapi.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#6366F1", Website: "https://aimlapi.com", APIKeyURL: "https://aimlapi.com/api-keys", Hidden: true},
		{ID: "novita", DisplayName: "Novita AI", Alias: "novita", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.novita.ai/v3/openai", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#8B5CF6", Website: "https://novita.ai", APIKeyURL: "https://novita.ai/settings/keys", Hidden: true},
		{ID: "modal", DisplayName: "Modal", Alias: "modal", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.modal.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#4ADE80", Website: "https://modal.com", Hidden: true},
		{ID: "reka", DisplayName: "Reka AI", Alias: "reka", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.reka.ai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#EC4899", Website: "https://reka.ai", Hidden: true},
		{ID: "nlpcloud", DisplayName: "NLP Cloud", Alias: "nlpcloud", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.nlpcloud.io/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#3B82F6", Website: "https://nlpcloud.io", Hidden: true},
		{ID: "bazaarlink", DisplayName: "BazaarLink", Alias: "bazaarlink", Dialect: core.DialectOpenAI,
			BaseURL: "https://bazaarlink.ai/api/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#F97316", Website: "https://bazaarlink.ai", Hidden: true},
		{ID: "completions", DisplayName: "Completions.me", Alias: "completions", Dialect: core.DialectOpenAI,
			BaseURL: "https://completions.me/api/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#10B981", Website: "https://completions.me", Hidden: true},
		{ID: "enally", DisplayName: "Enally AI", Alias: "enally", Dialect: core.DialectOpenAI,
			BaseURL: "https://ai.enally.in/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#8B5CF6", Website: "https://enally.in", Hidden: true},
		{ID: "freetheai", DisplayName: "FreeTheAI", Alias: "freetheai", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.freetheai.xyz/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#14B8A6", Website: "https://freetheai.xyz", Hidden: true},
		{ID: "llm7", DisplayName: "LLM7", Alias: "llm7", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.llm7.io/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#6366F1", Website: "https://llm7.io", Hidden: true},
		{ID: "lepton", DisplayName: "Lepton AI", Alias: "lepton", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.lepton.ai/api/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#3B82F6", Website: "https://lepton.ai", Hidden: true},
		{ID: "kluster", DisplayName: "Kluster AI", Alias: "kluster", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.kluster.ai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#EC4899", Website: "https://kluster.ai", Hidden: true},
		{ID: "ai21", DisplayName: "AI21 Labs", Alias: "ai21", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.ai21.com/studio/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#1E40AF", Website: "https://ai21.com", APIKeyURL: "https://studio.ai21.com/api-keys"},
		{ID: "inference-net", DisplayName: "Inference.net", Alias: "inference-net", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.inference.net/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#10B981", Website: "https://inference.net", Hidden: true},
		{ID: "predibase", DisplayName: "Predibase", Alias: "predibase", Dialect: core.DialectOpenAI,
			BaseURL: "https://serving.app.predibase.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#7C3AED", Website: "https://predibase.com", Hidden: true},
		{ID: "bytez", DisplayName: "Bytez", Alias: "bytez", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.bytez.com/models/v2", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#3B82F6", Website: "https://bytez.com", Hidden: true},
		{ID: "morph", DisplayName: "MorphLLM", Alias: "morph", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.morphllm.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#8B5CF6", Website: "https://morphllm.com", Hidden: true},
		{ID: "longcat", DisplayName: "LongCat", Alias: "longcat", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.longcat.chat/openai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#F97316", Website: "https://longcat.chat", Hidden: true},
		{ID: "puter", DisplayName: "Puter AI", Alias: "puter", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.puter.com/puterai/openai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#6366F1", Website: "https://puter.com", Hidden: true},
		{ID: "uncloseai", DisplayName: "UncloseAI", Alias: "uncloseai", Dialect: core.DialectOpenAI,
			BaseURL: "https://hermes.ai.unturf.com/v1", AuthKind: "none", AuthModes: []string{"none"}, ServiceKinds: llm(),
			Color: "#10B981", Website: "https://unturf.com", Notice: "Free, no API key required.", Hidden: true},
		{ID: "scaleway", DisplayName: "Scaleway AI", Alias: "scaleway", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.scaleway.ai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#4F46E5", Website: "https://scaleway.com"},
		{ID: "deepinfra", DisplayName: "DeepInfra", Alias: "deepinfra", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.deepinfra.com/v1/openai", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#6366F1", Website: "https://deepinfra.com", APIKeyURL: "https://deepinfra.com/dash/api_keys"},
		{ID: "sambanova", DisplayName: "SambaNova", Alias: "sambanova", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.sambanova.ai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#F59E0B", Website: "https://sambanova.ai", APIKeyURL: "https://cloud.sambanova.ai/apis"},
		{ID: "nscale", DisplayName: "Nscale", Alias: "nscale", Dialect: core.DialectOpenAI,
			BaseURL: "https://inference.api.nscale.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#3B82F6", Website: "https://nscale.com"},
		{ID: "baseten", DisplayName: "Baseten", Alias: "baseten", Dialect: core.DialectOpenAI,
			BaseURL: "https://inference.baseten.co/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#8B5CF6", Website: "https://baseten.co"},
		{ID: "publicai", DisplayName: "PublicAI", Alias: "publicai", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.publicai.co/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#10B981", Website: "https://publicai.co", Hidden: true},
		{ID: "nous-research", DisplayName: "Nous Research", Alias: "nous", Dialect: core.DialectOpenAI,
			BaseURL: "https://inference-api.nousresearch.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#D97706", Website: "https://nousresearch.com"},
		{ID: "glhf", DisplayName: "GLHF", Alias: "glhf", Dialect: core.DialectOpenAI,
			BaseURL: "https://glhf.chat/api/openai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#EC4899", Website: "https://glhf.chat", Hidden: true},
		{ID: "sumopod", DisplayName: "SumoPod", Alias: "sumopod", Dialect: core.DialectOpenAI,
			BaseURL: "https://ai.sumopod.com/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#3B82F6", Website: "https://sumopod.com", APIKeyURL: "https://sumopod.com", Hidden: true},
		{ID: "venice", DisplayName: "Venice AI", Alias: "vn", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.venice.ai/api/v1", AuthKind: "api_key",
			ServiceKinds: llm(core.ServiceEmbedding, core.ServiceImage), Color: "#DC2626",
			Website: "https://venice.ai", APIKeyURL: "https://venice.ai/settings/api",
			Notice: "OpenAI-compatible. Private inference and uncensored models."},
		{ID: "featherless", DisplayName: "Featherless", Alias: "fl", Dialect: core.DialectOpenAI,
			BaseURL: "https://api.featherless.ai/v1", AuthKind: "api_key", ServiceKinds: llm(),
			Color: "#111827", Website: "https://featherless.ai", APIKeyURL: "https://featherless.ai/account/api-keys"},
	}
}

// SpecByID returns the catalog spec for a provider id, or false if unknown.
func SpecByID(id string) (ProviderSpec, bool) {
	for _, p := range Catalog() {
		if p.ID == id {
			return p, true
		}
	}
	return ProviderSpec{}, false
}

// SpecByAlias resolves a provider by its short alias or id.
func SpecByAlias(aliasOrID string) (ProviderSpec, bool) {
	for _, p := range Catalog() {
		if p.ID == aliasOrID || p.Alias == aliasOrID {
			return p, true
		}
	}
	return ProviderSpec{}, false
}

// SpecsByKind returns the catalog specs that serve a given service kind,
// excluding hidden providers.
func SpecsByKind(kind core.ServiceKind) []ProviderSpec {
	var out []ProviderSpec
	for _, p := range Catalog() {
		if p.Hidden {
			continue
		}
		if core.HasServiceKind(p.ServiceKinds, kind) {
			out = append(out, p)
		}
	}
	return out
}

// ResolveRegionBaseURL returns the base URL for the given region of a provider.
// If the region is empty or unknown, the default region's URL is returned.
// Returns "" if the provider has no regions.
func ResolveRegionBaseURL(providerID, regionID string) string {
	spec, ok := SpecByID(providerID)
	if !ok || len(spec.Regions) == 0 {
		return ""
	}
	for _, r := range spec.Regions {
		if r.ID == regionID {
			return r.BaseURL
		}
	}
	// Fall back to default region.
	if spec.DefaultRegion != "" {
		for _, r := range spec.Regions {
			if r.ID == spec.DefaultRegion {
				return r.BaseURL
			}
		}
	}
	// Fall back to first region.
	return spec.Regions[0].BaseURL
}

// AuthModesOf returns the auth modes for a spec, defaulting to [AuthKind].
func (p ProviderSpec) AuthModesOf() []string {
	if len(p.AuthModes) > 0 {
		return p.AuthModes
	}
	if p.AuthKind != "" {
		return []string{p.AuthKind}
	}
	return []string{"api_key"}
}
