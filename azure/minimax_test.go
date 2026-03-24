package azure

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMiniMaxConverterName(t *testing.T) {
	converter := NewMiniMaxConverter()
	assert.Equal(t, "MiniMax", converter.Name())
}

func TestMiniMaxConverterConvert(t *testing.T) {
	converter := NewMiniMaxConverter()

	endpointURL, _ := url.Parse("https://api.minimax.io/v1")
	config := &DeploymentConfig{
		ModelName:    "MiniMax-M2.7",
		Endpoint:     "https://api.minimax.io/v1",
		EndpointUrl:  endpointURL,
		ApiKey:       "test-minimax-key",
		ProviderType: "minimax",
	}

	body := `{"model":"MiniMax-M2.7","messages":[{"role":"user","content":"Hello"}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(body))

	converted, err := converter.Convert(req, config)
	assert.NoError(t, err)
	assert.Equal(t, "api.minimax.io", converted.URL.Host)
	assert.Equal(t, "https", converted.URL.Scheme)
	assert.Equal(t, "/v1/chat/completions", converted.URL.Path)
	assert.Equal(t, "Bearer test-minimax-key", converted.Header.Get("Authorization"))
	assert.Empty(t, converted.Header.Get(AuthHeaderKey))
}

func TestMiniMaxConverterPreservesPath(t *testing.T) {
	converter := NewMiniMaxConverter()

	endpointURL, _ := url.Parse("https://api.minimax.io/v1")
	config := &DeploymentConfig{
		ModelName:    "MiniMax-M2.5",
		Endpoint:     "https://api.minimax.io/v1",
		EndpointUrl:  endpointURL,
		ApiKey:       "test-key",
		ProviderType: "minimax",
	}

	tests := []struct {
		name     string
		path     string
		wantPath string
	}{
		{"chat completions", "/v1/chat/completions", "/v1/chat/completions"},
		{"completions", "/v1/completions", "/v1/completions"},
		{"embeddings", "/v1/embeddings", "/v1/embeddings"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"model":"MiniMax-M2.5"}`
			req := httptest.NewRequest(http.MethodPost, tt.path, bytes.NewBufferString(body))

			converted, err := converter.Convert(req, config)
			assert.NoError(t, err)
			assert.Equal(t, tt.wantPath, converted.URL.Path)
			assert.Empty(t, converted.URL.RawQuery, "MiniMax should not add api-version query")
		})
	}
}

func TestMiniMaxConverterAuth(t *testing.T) {
	converter := NewMiniMaxConverter()

	endpointURL, _ := url.Parse("https://api.minimax.io/v1")
	config := &DeploymentConfig{
		ModelName:    "MiniMax-M2.7",
		Endpoint:     "https://api.minimax.io/v1",
		EndpointUrl:  endpointURL,
		ApiKey:       "my-secret-key",
		ProviderType: "minimax",
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"MiniMax-M2.7"}`))
	// Simulate Azure api-key header that might be set before converter runs
	req.Header.Set(AuthHeaderKey, "some-azure-key")

	converted, err := converter.Convert(req, config)
	assert.NoError(t, err)
	// MiniMax converter should set Bearer auth and remove api-key
	assert.Equal(t, "Bearer my-secret-key", converted.Header.Get("Authorization"))
	assert.Empty(t, converted.Header.Get(AuthHeaderKey))
}

func TestMiniMaxDeploymentConfigProviderType(t *testing.T) {
	config := DeploymentConfig{
		ModelName:    "MiniMax-M2.7",
		Endpoint:     "https://api.minimax.io/v1",
		ApiKey:       "test-key",
		ProviderType: "minimax",
	}

	assert.Equal(t, "minimax", config.ProviderType)

	// Azure config should have empty or "azure" provider type
	azureConfig := DeploymentConfig{
		DeploymentName: "gpt-4",
		ModelName:      "gpt-4",
		Endpoint:       "https://my-azure.openai.azure.com",
		ApiKey:         "azure-key",
		ApiVersion:     "2024-02-01",
	}
	assert.Empty(t, azureConfig.ProviderType)
}

func TestGetDeploymentByModelMiniMax(t *testing.T) {
	// Save original state and restore after test
	originalConfig := make(map[string]DeploymentConfig)
	for k, v := range ModelDeploymentConfig {
		originalConfig[k] = v
	}
	defer func() {
		ModelDeploymentConfig = originalConfig
	}()

	endpointURL, _ := url.Parse("https://api.minimax.io/v1")
	ModelDeploymentConfig["MiniMax-M2.7"] = DeploymentConfig{
		ModelName:    "MiniMax-M2.7",
		Endpoint:     "https://api.minimax.io/v1",
		EndpointUrl:  endpointURL,
		ApiKey:       "test-key",
		ProviderType: "minimax",
	}

	deployment, err := GetDeploymentByModel("MiniMax-M2.7")
	assert.NoError(t, err)
	assert.Equal(t, "minimax", deployment.ProviderType)
	assert.Equal(t, "MiniMax-M2.7", deployment.ModelName)
	assert.Equal(t, "test-key", deployment.ApiKey)
}

func TestMiniMaxConverterStreamingRequest(t *testing.T) {
	converter := NewMiniMaxConverter()

	endpointURL, _ := url.Parse("https://api.minimax.io/v1")
	config := &DeploymentConfig{
		ModelName:    "MiniMax-M2.7",
		Endpoint:     "https://api.minimax.io/v1",
		EndpointUrl:  endpointURL,
		ApiKey:       "test-key",
		ProviderType: "minimax",
	}

	body := `{"model":"MiniMax-M2.7","messages":[{"role":"user","content":"Hello"}],"stream":true}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(body))

	converted, err := converter.Convert(req, config)
	assert.NoError(t, err)
	assert.Equal(t, "https", converted.URL.Scheme)
	assert.Equal(t, "api.minimax.io", converted.URL.Host)

	// Body should be preserved
	convertedBody, _ := io.ReadAll(converted.Body)
	assert.Contains(t, string(convertedBody), `"stream":true`)
}

func TestMiniMaxModelProxy(t *testing.T) {
	// Save original state
	originalConfig := make(map[string]DeploymentConfig)
	for k, v := range ModelDeploymentConfig {
		originalConfig[k] = v
	}
	defer func() {
		ModelDeploymentConfig = originalConfig
	}()

	// Set up only MiniMax models (no Azure)
	ModelDeploymentConfig = map[string]DeploymentConfig{}
	endpointURL, _ := url.Parse("https://api.minimax.io/v1")
	ModelDeploymentConfig["MiniMax-M2.7"] = DeploymentConfig{
		ModelName:    "MiniMax-M2.7",
		Endpoint:     "https://api.minimax.io/v1",
		EndpointUrl:  endpointURL,
		ApiKey:       "test-key",
		ProviderType: "minimax",
	}

	// The ModelProxy function needs a gin context, which is harder to mock.
	// Just verify MiniMax models are correctly in the config.
	deployment, err := GetDeploymentByModel("MiniMax-M2.7")
	assert.NoError(t, err)
	assert.Equal(t, "minimax", deployment.ProviderType)
	assert.Equal(t, "MiniMax-M2.7", deployment.ModelName)
}

func TestMiniMaxConverterCustomEndpoint(t *testing.T) {
	converter := NewMiniMaxConverter()

	customURL, _ := url.Parse("https://custom-minimax-proxy.example.com")
	config := &DeploymentConfig{
		ModelName:    "MiniMax-M2.5-highspeed",
		Endpoint:     "https://custom-minimax-proxy.example.com",
		EndpointUrl:  customURL,
		ApiKey:       "custom-key",
		ProviderType: "minimax",
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"MiniMax-M2.5-highspeed"}`))

	converted, err := converter.Convert(req, config)
	assert.NoError(t, err)
	assert.Equal(t, "custom-minimax-proxy.example.com", converted.URL.Host)
	assert.Equal(t, "Bearer custom-key", converted.Header.Get("Authorization"))
}

func TestStripPrefixConverterUnchanged(t *testing.T) {
	// Verify existing Azure converter still works correctly
	converter := NewStripPrefixConverter("/v1")

	endpointURL, _ := url.Parse("https://my-azure.openai.azure.com")
	config := &DeploymentConfig{
		DeploymentName: "gpt-4-deployment",
		ModelName:      "gpt-4",
		Endpoint:       "https://my-azure.openai.azure.com",
		EndpointUrl:    endpointURL,
		ApiKey:         "azure-key",
		ApiVersion:     "2024-02-01",
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"gpt-4"}`))

	converted, err := converter.Convert(req, config)
	assert.NoError(t, err)
	assert.Equal(t, "my-azure.openai.azure.com", converted.URL.Host)
	assert.Contains(t, converted.URL.Path, "/openai/deployments/gpt-4-deployment")
	assert.Contains(t, converted.URL.RawQuery, "api-version=2024-02-01")
}
