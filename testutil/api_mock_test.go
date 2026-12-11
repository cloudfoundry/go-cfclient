package testutil_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"testing"

	"github.com/cloudfoundry/go-cfclient/v3/testutil"
	"github.com/stretchr/testify/require"
)

func TestApiMockServerStartStop(t *testing.T) {
	mock := testutil.NewApiMockServer()
	apiURL := mock.Start()
	t.Cleanup(mock.Stop)
	require.Equal(t, apiURL, mock.Start())
	resp, err := http.Get(apiURL + "/")
	require.NoError(t, err)
	var discovery struct {
		Links map[string]struct {
			Href string `json:"href"`
		} `json:"links"`
	}
	err = json.NewDecoder(resp.Body).Decode(&discovery)
	closeErr := resp.Body.Close()
	require.NoError(t, err)
	require.NoError(t, closeErr)
	uaaURL := discovery.Links["uaa"].Href
	require.NotEmpty(t, uaaURL)
	resp, err = http.PostForm(uaaURL+"/oauth/token", url.Values{})
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusOK, resp.StatusCode)

	mock.Stop()
	mock.Stop()
	_, err = http.Get(apiURL + "/")
	require.Error(t, err)
	_, err = http.PostForm(uaaURL+"/oauth/token", url.Values{})
	require.Error(t, err)

	apiURL = mock.Start()
	resp, err = http.Get(apiURL + "/")
	require.NoError(t, err)
	err = json.NewDecoder(resp.Body).Decode(&discovery)
	closeErr = resp.Body.Close()
	require.NoError(t, err)
	require.NoError(t, closeErr)
	resp, err = http.PostForm(discovery.Links["uaa"].Href+"/oauth/token", url.Values{})
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestApiMockServerDiscovery(t *testing.T) {
	mock := testutil.NewApiMockServer()
	require.NotNil(t, mock.ApiServer)
	require.NotNil(t, mock.UaaServer)
	require.Empty(t, mock.ApiServer.History())
	require.Empty(t, mock.UaaServer.History())
	uaaURL := mock.UaaServer.Start()
	apiURL := mock.ApiServer.Start()
	t.Cleanup(mock.UaaServer.Stop)
	t.Cleanup(mock.ApiServer.Stop)
	resp, err := http.Get(apiURL + "/")
	require.NoError(t, err)
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close response body: %v", err)
		}
	}()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "application/json", resp.Header.Get("Content-Type"))
	var discovery struct {
		Links map[string]struct {
			Href string         `json:"href"`
			Meta map[string]any `json:"meta"`
		} `json:"links"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&discovery))
	require.Len(t, discovery.Links, 12)
	require.Equal(t, apiURL+"/v2", discovery.Links["cloud_controller_v2"].Href)
	require.Equal(t, "2.155.0", discovery.Links["cloud_controller_v2"].Meta["version"])
	require.Equal(t, apiURL+"/v3", discovery.Links["cloud_controller_v3"].Href)
	require.Equal(t, "3.90.0", discovery.Links["cloud_controller_v3"].Meta["version"])
	require.Equal(t, uaaURL, discovery.Links["uaa"].Href)
	require.Equal(t, uaaURL, discovery.Links["login"].Href)
	require.Equal(t, "ssh-proxy", discovery.Links["app_ssh"].Meta["oauth_client"])
	require.Len(t, mock.ApiServer.History(), 1)
	require.Equal(t, "/", mock.ApiServer.History()[0].Endpoint)
}

func TestApiMockServerTokens(t *testing.T) {
	mock := testutil.NewApiMockServer()
	uaaURL := mock.UaaServer.Start()
	t.Cleanup(mock.UaaServer.Stop)
	for i := 1; i <= 2; i++ {
		resp, err := http.PostForm(uaaURL+"/oauth/token", url.Values{"grant_type": {"client_credentials"}})
		require.NoError(t, err)
		var token struct {
			TokenType    string `json:"token_type"`
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
			ExpiresIn    int    `json:"expires_in"`
		}
		err = json.NewDecoder(resp.Body).Decode(&token)
		closeErr := resp.Body.Close()
		require.NoError(t, err)
		require.NoError(t, closeErr)
		require.Equal(t, "bearer", token.TokenType)
		require.Equal(t, "foobar"+strconv.Itoa(i), token.AccessToken)
		require.Equal(t, "barfoo", token.RefreshToken)
		require.Equal(t, 3, token.ExpiresIn)
	}
	history := mock.UaaServer.History()
	require.Len(t, history, 2)
	require.Equal(t, http.MethodPost, history[0].Method)
	require.Equal(t, "/oauth/token", history[0].Endpoint)
	require.Equal(t, "grant_type=client_credentials", string(history[0].Body))
}

func TestApiMockServerInstancesAreIndependent(t *testing.T) {
	for i := range 3 {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			mock := testutil.NewApiMockServer()
			uaaURL := mock.UaaServer.Start()
			t.Cleanup(mock.UaaServer.Stop)
			resp, err := http.PostForm(uaaURL+"/oauth/token", url.Values{})
			require.NoError(t, err)
			defer func() {
				if err := resp.Body.Close(); err != nil {
					t.Errorf("close response body: %v", err)
				}
			}()
			var token map[string]any
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&token))
			require.Equal(t, "foobar1", token["access_token"])
			require.Len(t, mock.UaaServer.History(), 1)
			require.Empty(t, mock.ApiServer.History())
		})
	}
}

func TestApiMockServerConcurrentTokens(t *testing.T) {
	mock := testutil.NewApiMockServer()
	uaaURL := mock.UaaServer.Start()
	t.Cleanup(mock.UaaServer.Stop)
	var wg sync.WaitGroup
	tokens := make(chan string, 20)
	for range 20 {
		wg.Go(func() {
			resp, err := http.PostForm(uaaURL+"/oauth/token", url.Values{})
			if err != nil {
				t.Error(err)
				return
			}
			defer func() {
				if err := resp.Body.Close(); err != nil {
					t.Errorf("close response body: %v", err)
				}
			}()
			var token struct {
				AccessToken string `json:"access_token"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
				t.Error(err)
				return
			}
			tokens <- token.AccessToken
		})
	}
	wg.Wait()
	close(tokens)
	seen := make(map[string]bool)
	for token := range tokens {
		require.False(t, seen[token], "duplicate token: %s", token)
		seen[token] = true
	}
	require.Len(t, seen, 20)
	require.Len(t, mock.UaaServer.History(), 20)
}
