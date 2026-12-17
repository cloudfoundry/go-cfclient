package config_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/cloudfoundry/go-cfclient/v3/config"
	"github.com/cloudfoundry/go-cfclient/v3/testutil"
	"github.com/stretchr/testify/require"
)

func TestNewFromCFHomeDirLoadsConfigurationBehavior(t *testing.T) {
	mock := testutil.NewApiMockServer()
	apiURL := mock.Start()
	t.Cleanup(mock.Stop)
	uaaURL := mock.UaaServer.Start()
	// Start is idempotent; this keeps the configured endpoint explicit for the
	// fixture while the ApiMockServer owns the lifecycle.
	require.NotEmpty(t, uaaURL)

	cfHomeDir := writeCfCliConfig(t, apiURL, uaaURL, accessToken)
	cfg, err := config.NewFromCFHomeDir(cfHomeDir)
	require.NoError(t, err)

	require.Equal(t, apiURL+"/v3/apps", cfg.ApiURL("/v3/apps"))
	require.Equal(t, uaaURL+"/oauth/token", cfg.AuthURL("/oauth/token"))
	require.Equal(t, "ssh-proxy", cfg.SSHOAuthClientID())

	transport, ok := cfg.HTTPClient().Transport.(*http.Transport)
	require.True(t, ok)
	require.NotNil(t, transport.TLSClientConfig)
	require.True(t, transport.TLSClientConfig.InsecureSkipVerify)

	source, err := cfg.CreateOAuth2TokenSource(context.Background())
	require.NoError(t, err)
	token, err := source.Token()
	require.NoError(t, err)
	require.Equal(t, "foobar1", token.AccessToken)
	require.Equal(t, "barfoo", token.RefreshToken)

	history := mock.UaaServer.History()
	require.Len(t, history, 1)
	assertTokenRequest(t, history[0], url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {refreshToken},
	}, "cf", "")
}

func TestNewFromCFHomeDirUsesEnvironmentCredentials(t *testing.T) {
	mock := testutil.NewApiMockServer()
	apiURL := mock.Start()
	t.Cleanup(mock.Stop)
	uaaURL := mock.UaaServer.Start()
	cfHomeDir := writeCfCliConfig(t, apiURL, uaaURL, accessToken)
	t.Setenv("CF_USERNAME", "admin")
	t.Setenv("CF_PASSWORD", "pass")

	_, err := config.NewFromCFHomeDir(cfHomeDir)
	require.NoError(t, err)

	history := mock.UaaServer.History()
	require.Len(t, history, 1)
	assertTokenRequest(t, history[0], url.Values{
		"grant_type": {"password"}, "username": {"admin"}, "password": {"pass"},
	}, "cf", "")
}

func TestNewFromCFHomeDirReturnsConfigFileErrors(t *testing.T) {
	t.Run("missing config", func(t *testing.T) {
		_, err := config.NewFromCFHomeDir(t.TempDir())
		require.ErrorContains(t, err, "failed to read")
	})

	t.Run("malformed config", func(t *testing.T) {
		home := t.TempDir()
		dir := filepath.Join(home, ".cf")
		require.NoError(t, os.MkdirAll(dir, 0700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte("{"), 0600))
		_, err := config.NewFromCFHomeDir(home)
		require.ErrorContains(t, err, "error while unmarshalling CF CLI config")
	})
}

func writeCfCliConfig(t *testing.T, apiURL, uaaURL, storedAccessToken string) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".cf")
	require.NoError(t, os.MkdirAll(dir, 0700))
	data, err := json.Marshal(map[string]any{
		"ConfigVersion":         3,
		"Target":                apiURL,
		"AuthorizationEndpoint": uaaURL + "/login",
		"UaaEndpoint":           uaaURL,
		"AccessToken":           "bearer " + storedAccessToken,
		"RefreshToken":          refreshToken,
		"UAAOAuthClient":        "cf",
		"UAAOAuthClientSecret":  "",
		"UAAGrantType":          "",
		"SSHOAuthClient":        "ssh-proxy",
		"SSLDisabled":           true,
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), data, 0600))
	return home
}
