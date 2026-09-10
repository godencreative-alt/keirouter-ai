package crypto

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGenerateAPIKey_ShapeAndVerify(t *testing.T) {
	k, err := GenerateAPIKey()
	require.NoError(t, err)

	require.True(t, strings.HasPrefix(k.Plaintext, KeyPrefix), "plaintext must carry prefix")
	require.NotEmpty(t, k.Hash)
	require.Len(t, k.Lookup, 64, "sha-256 hex lookup is 64 chars")
	require.Contains(t, k.Display, "…", "display form is masked")
	require.NotContains(t, k.Display, k.Plaintext[len(KeyPrefix)+4:len(k.Plaintext)-4], "middle must be hidden")

	ok, err := VerifyAPIKey(k.Plaintext, k.Hash)
	require.NoError(t, err)
	require.True(t, ok, "correct key must verify")
}

func TestVerifyAPIKey_WrongKeyFails(t *testing.T) {
	k, err := GenerateAPIKey()
	require.NoError(t, err)
	ok, err := VerifyAPIKey(k.Plaintext+"x", k.Hash)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestGenerateAPIKey_Unique(t *testing.T) {
	seen := make(map[string]struct{})
	for i := 0; i < 50; i++ {
		k, err := GenerateAPIKey()
		require.NoError(t, err)
		_, dup := seen[k.Plaintext]
		require.False(t, dup, "keys must be unique")
		seen[k.Plaintext] = struct{}{}
	}
}

func TestGenerateAPIKey_NewPrefixShape(t *testing.T) {
	k, err := GenerateAPIKey()
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(k.Plaintext, "sk-gdn-"), "new keys use sk-gdn- prefix")
	require.True(t, strings.HasPrefix(k.Display, "sk-gdn-"), "display carries new prefix")
}

func TestMaskKey_LegacyPrefixPreserved(t *testing.T) {
	legacy := "kr_AbCdEfGh1234XYZW"
	require.True(t, strings.HasPrefix(MaskKey(legacy), "kr_"), "legacy keys masked with kr_ prefix")
	modern := "sk-gdn-AbCdEfGh1234XYZW"
	require.True(t, strings.HasPrefix(MaskKey(modern), "sk-gdn-"))
}

func TestLookupHash_Deterministic(t *testing.T) {
	require.Equal(t, LookupHash("sk-gdn-sample"), LookupHash("sk-gdn-sample"))
	require.NotEqual(t, LookupHash("sk-gdn-a"), LookupHash("sk-gdn-b"))
}

func TestVerifyAPIKey_MalformedHash(t *testing.T) {
	cases := []string{
		"",
		"not-a-hash",
		"$argon2i$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", // wrong variant
		"$argon2id$v=18$m=1,t=1,p=1$c2FsdA$aGFzaA", // wrong version
		"$argon2id$v=19$bad$c2FsdA$aGFzaA",
	}
	for _, h := range cases {
		_, err := VerifyAPIKey("sk-gdn-whatever", h)
		require.ErrorIs(t, err, ErrInvalidHash, "hash %q must be rejected", h)
	}
}