package gateway

import (
	"testing"

	"github.com/mydisha/keirouter/backend/internal/connectors"
	"github.com/stretchr/testify/require"
)

func TestProviderAccountMetadataSpecialProviders(t *testing.T) {
	azure, ok := connectors.SpecByID("azure")
	require.True(t, ok)
	meta, err := providerAccountMetadata(azure, providerMetadataInput{
		AzureEndpoint:   "https://example.openai.azure.com/",
		AzureDeployment: "prod-gpt",
		AzureAPIVersion: "2024-10-01-preview",
	})
	require.NoError(t, err)
	require.Equal(t, "https://example.openai.azure.com", meta["azure_endpoint"])
	require.Equal(t, "prod-gpt", meta["deployment"])
	require.Equal(t, "2024-10-01-preview", meta["api_version"])

	custom, ok := connectors.SpecByID("custom-openai")
	require.True(t, ok)
	_, err = providerAccountMetadata(custom, providerMetadataInput{})
	require.Error(t, err)
	meta, err = providerAccountMetadata(custom, providerMetadataInput{BaseURL: "https://llm.example.com/v1"})
	require.NoError(t, err)
	require.Equal(t, "https://llm.example.com/v1", meta["base_url"])
}
