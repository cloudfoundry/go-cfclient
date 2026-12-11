package config_test

import (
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

// This JWT expires in 2100, so tests can exercise cached-token behavior without
// depending on the expired accessToken fixture or sleeping for token expiry.
const unexpiredAccessToken = "eyJhbGciOiJIUzI1NiJ9.eyJleHAiOjQxMDI0NDQ4MDB9.c2ln"

func startConfigMock(t *testing.T) (*testutil.ApiMockServer, string, string) {
	t.Helper()
	mock := testutil.NewApiMockServer()
	// Keep acquired tokens outside oauth2's ten-second expiry buffer.
	mock.UaaServer.Mock(http.MethodPost, "/oauth/token", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"mock-access-token","refresh_token":"mock-refresh-token","token_type":"bearer","expires_in":600}`))
	}))
	apiURL := mock.Start()
	t.Cleanup(mock.Stop)

	// Obtain the UAA URL through the same discovery endpoint clients use, rather
	// than starting the component servers directly or accessing private fields.
	resp, err := http.Get(apiURL + "/")
	require.NoError(t, err)
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close response body: %v", err)
		}
	}()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var root struct {
		Links map[string]struct {
			Href string `json:"href"`
		} `json:"links"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&root))
	uaaURL := root.Links["uaa"].Href
	require.NotEmpty(t, uaaURL)
	return mock, apiURL, uaaURL
}

func assertTokenRequest(t *testing.T, entry testutil.RequestHistoryEntry, parameters url.Values, clientID, clientSecret string) {
	t.Helper()
	require.Equal(t, http.MethodPost, entry.Method)
	require.Equal(t, "/oauth/token", entry.Endpoint)
	require.Equal(t, "application/x-www-form-urlencoded", entry.Headers.Get("Content-Type"))
	actual, err := url.ParseQuery(string(entry.Body))
	require.NoError(t, err)
	require.Equal(t, parameters, actual)
	req := &http.Request{Header: entry.Headers}
	actualID, actualSecret, ok := req.BasicAuth()
	require.True(t, ok)
	require.Equal(t, clientID, actualID)
	require.Equal(t, clientSecret, actualSecret)
}

func assertAuthenticatedRequest(t *testing.T, cfg *config.Config, mock *testutil.ApiMockServer, token string) {
	t.Helper()
	mock.ApiServer.Mock(http.MethodGet, "/v3/apps", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	resp, err := cfg.HTTPAuthClient().Get(cfg.ApiURL("/v3/apps"))
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	history := mock.ApiServer.History()
	require.NotEmpty(t, history)
	entry := history[len(history)-1]
	require.Equal(t, http.MethodGet, entry.Method)
	require.Equal(t, "/v3/apps", entry.Endpoint)
	require.Equal(t, "Bearer "+token, entry.Headers.Get("Authorization"))
}

func writeConfigCFHome(t *testing.T, apiURL, uaaURL, storedAccessToken string) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".cf")
	require.NoError(t, os.MkdirAll(dir, 0700))
	data, err := json.Marshal(map[string]any{
		"ConfigVersion": 3, "Target": apiURL,
		"AuthorizationEndpoint": uaaURL + "/login", "UaaEndpoint": uaaURL,
		"AccessToken": "bearer " + storedAccessToken, "RefreshToken": refreshToken,
		"UAAOAuthClient": "cf", "UAAOAuthClientSecret": "",
		"UAAGrantType": "", "SSHOAuthClient": "ssh-proxy", "SSLDisabled": true,
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), data, 0600))
	return home
}
