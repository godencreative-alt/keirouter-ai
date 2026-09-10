package oauth

// ProviderConfig holds the OAuth endpoints and client identity for one provider.
type ProviderConfig struct {
	Provider string
	Flow     FlowType

	ClientID     string
	ClientSecret string

	AuthorizeURL  string
	DeviceCodeURL string
	TokenURL      string
	RefreshURL    string

	Scopes []string
	PKCEVerifierBytes int
	UsesBasicAuth bool
	ExtraAuthParams map[string]string
	ExtraAuthParamOrder []string
	EncodeAuthSpacesAsPercent bool
	SkipStandardAuthParams bool
	NonceBytes int
	TokenContentType string
	ExtraTokenParams map[string]string
	DeviceCodePKCE bool
	UserAgent string
	ClientDeviceCode bool

	CallbackPath      string
	FixedLoopbackPort int
	LoopbackHost      string
	UserInfoURL       string
}

func (c ProviderConfig) refreshURL() string {
	if c.RefreshURL != "" {
		return c.RefreshURL
	}
	return c.TokenURL
}

var configs = map[string]ProviderConfig{
	"claude": {
		Provider: "claude",
		Flow: FlowAuthCodePKCE,
		ClientID: "9d1c250a-e61b-44d9-88ed-5944d1962f5e",
		AuthorizeURL: "https://claude.ai/oauth/authorize",
		TokenURL: "https://api.anthropic.com/v1/oauth/token",
		Scopes: []string{"org:create_api_key", "user:profile", "user:inference"},
		TokenContentType: "json",
		ExtraAuthParams: map[string]string{"code": "true"},
		UserInfoURL: "https://api.anthropic.com/v1/me",
	},
	"gemini-cli": {
		Provider: "gemini-cli",
		Flow: FlowAuthCode,
		ClientID: "681255809395-oo8ft2oprdrnp9e3aqf6av3hmdib135j.apps.googleusercontent.com",
		ClientSecret: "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",
		AuthorizeURL: "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL: "https://oauth2.googleapis.com/token",
		Scopes: []string{"https://www.googleapis.com/auth/cloud-platform", "https://www.googleapis.com/auth/userinfo.email", "https://www.googleapis.com/auth/userinfo.profile"},
		ExtraAuthParams: map[string]string{"access_type": "offline", "prompt": "consent"},
		UserInfoURL: "https://www.googleapis.com/oauth2/v1/userinfo",
	},
	"antigravity": {
		Provider: "antigravity",
		Flow: FlowAuthCode,
		ClientID: "1071006060591-tmhssin2h21lcre235vtolojh4g403ep.apps.googleusercontent.com",
		ClientSecret: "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",
		AuthorizeURL: "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL: "https://oauth2.googleapis.com/token",
		Scopes: []string{"https://www.googleapis.com/auth/cloud-platform", "https://www.googleapis.com/auth/userinfo.email", "https://www.googleapis.com/auth/userinfo.profile", "https://www.googleapis.com/auth/cclog", "https://www.googleapis.com/auth/experimentsandconfigs"},
		ExtraAuthParams: map[string]string{"access_type": "offline", "prompt": "consent"},
		UserInfoURL: "https://www.googleapis.com/oauth2/v1/userinfo",
	},
}

func ConfigFor(provider string) (ProviderConfig, bool) {
	c, ok := configs[provider]
	return c, ok
}

func SupportedProviders() []string {
	out := make([]string, 0, len(configs))
	for id := range configs {
		out = append(out, id)
	}
	return out
}
