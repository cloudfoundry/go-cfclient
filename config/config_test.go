package config_test

import (
    "context"
    "errors"
    "io"
    "net/http"
    "net/http/httptest"
    "net/url"
    "sync/atomic"
    "testing"
    "time"

    "github.com/cloudfoundry/go-cfclient/v3/config"
    "github.com/cloudfoundry/go-cfclient/v3/testutil"

    "github.com/stretchr/testify/require"
)

const accessToken = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6InRlc3QgY2YgdG9rZW4iLCJpYXQiOjE1MTYyMzkwMjIsImV4cCI6MTUxNjIzOTAyMn0.mLvUvu-ED_lIkyI3UTXS_hUEPPFdI0BdNqRMgMThAhk"
const refreshToken = "secret-refresh-token"

// Syntactically valid JWT; mock UAA records it without verifying its signature.
const clientAssertion = "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJjbGllbnRJRCJ9.c2ln"

func TestInvalidConfig(t *testing.T) {
    c := &config.Config{}
    err := c.Validate()
    require.Error(t, err)
    require.Equal(t, err, config.ErrConfigInvalid)
}

func TestUsernamePassword(t *testing.T) {
    t.Run("with empty username", func(t *testing.T) {
        _, err := config.New("https://api.example.com",
            config.UserPassword("", "test"),
            config.AuthTokenURL("https://login.cf.example.com", "https://token.cf.example.com")) // skip service discovery
        require.Error(t, err)
        require.EqualError(t, err, "username and password are required when using using user credentials")
    })

    t.Run("with empty password", func(t *testing.T) {
        _, err := config.New("https://api.example.com", config.UserPassword("user", ""))
        require.Error(t, err)
        require.EqualError(t, err, "username and password are required when using using user credentials")
    })

    t.Run("with username and password", func(t *testing.T) {
        mock := testutil.NewApiMockServer()
        apiURL := mock.Start()
        t.Cleanup(mock.Stop)

        _, err := config.New(apiURL,
            config.UserPassword("username", "password"))
        require.NoError(t, err)

        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        require.Equal(t, http.MethodPost, history[0].Method)
        require.Equal(t, "/oauth/token", history[0].Endpoint)
        parameters, err := url.ParseQuery(string(history[0].Body))
        require.NoError(t, err)
        require.Equal(t, url.Values{
            "grant_type": {"password"},
            "username":   {"username"},
            "password":   {"password"},
        }, parameters)
        request := &http.Request{Header: history[0].Headers}
        clientID, clientSecret, ok := request.BasicAuth()
        require.True(t, ok)
        require.Equal(t, "cf", clientID)
        require.Empty(t, clientSecret)
    })

    t.Run("with username and password with non-default client", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL,
            config.UserPassword("username", "password"),
            config.ClientCredentials("clientID", ""))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        assertTokenRequest(t, history[0], url.Values{
            "grant_type": {"password"}, "username": {"username"}, "password": {"password"},
        }, "clientID", "")
    })
}

func TestClientCredentials(t *testing.T) {
    t.Run("with invalid URL", func(t *testing.T) {
        _, err := config.New(":", config.ClientCredentials("clientID", "clientSecret"))
        require.ErrorContains(t, err, "expected an http(s) CF API root URI, but got")
    })

    t.Run("with clientID and empty client secret", func(t *testing.T) {
        _, err := config.New("https://api.example.com",
            config.ClientCredentials("clientID", ""),
            config.AuthTokenURL("https://login.cf.example.com", "https://token.cf.example.com")) // skip service discovery
        require.Error(t, err)
        require.EqualError(t, err, "CF API credentials were not provided")
    })

    t.Run("with empty clientID", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL, config.ClientCredentials("", "clientSecret"))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        assertTokenRequest(t, history[0], url.Values{"grant_type": {"client_credentials"}}, "cf", "clientSecret")
    })

    t.Run("with clientID and client secret", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL, config.ClientCredentials("clientID", "clientSecret"))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        assertTokenRequest(t, history[0], url.Values{"grant_type": {"client_credentials"}}, "clientID", "clientSecret")
    })

    t.Run("with clientID and client secret and access token", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL,
            config.ClientCredentials("clientID", "clientSecret"),
            config.Token(unexpiredAccessToken, refreshToken))
        require.NoError(t, err)
        // Client credentials take precedence even over a valid cached token.
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        assertTokenRequest(t, history[0], url.Values{"grant_type": {"client_credentials"}}, "clientID", "clientSecret")
    })

    t.Run("with clientID and client assertion", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL,
            config.ClientCredentials("clientID", ""),
            config.ClientAssertion(clientAssertion))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        require.Equal(t, http.MethodPost, history[0].Method)
        require.Equal(t, "/oauth/token", history[0].Endpoint)
        require.Equal(t, "application/x-www-form-urlencoded", history[0].Headers.Get("Content-Type"))
        // Client assertions replace Basic authentication rather than supplement it.
        require.Empty(t, history[0].Headers.Get("Authorization"))
        parameters, err := url.ParseQuery(string(history[0].Body))
        require.NoError(t, err)
        require.Equal(t, url.Values{
            "grant_type":            {"client_credentials"},
            "client_id":             {"clientID"},
            "client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
            "client_assertion":      {clientAssertion},
        }, parameters)
    })

    t.Run("client assertion caches its access token", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL,
            config.ClientCredentials("clientID", ""), config.ClientAssertion(clientAssertion))
        require.NoError(t, err)
        require.Empty(t, mock.UaaServer.History(), "client credentials must be acquired lazily")
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1, "the second API request must reuse the cached token")
        require.Empty(t, history[0].Headers.Get("Authorization"))
        parameters, err := url.ParseQuery(string(history[0].Body))
        require.NoError(t, err)
        require.Equal(t, url.Values{
            "grant_type": {"client_credentials"}, "client_id": {"clientID"},
            "client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
            "client_assertion":      {clientAssertion},
        }, parameters)
    })

    t.Run("client assertion reacquires an expired access token", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        var count atomic.Int64
        mock.UaaServer.Mock(http.MethodPost, "/oauth/token", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            w.Header().Set("Content-Type", "application/json")
            if count.Add(1) == 1 {
                // Inside oauth2's expiry buffer: no sleep is needed.
                _, _ = io.WriteString(w, `{"access_token":"first-token","token_type":"bearer","expires_in":1}`)
            } else {
                _, _ = io.WriteString(w, `{"access_token":"second-token","token_type":"bearer","expires_in":600}`)
            }
        }))
        cfg, err := config.New(apiURL,
            config.ClientCredentials("clientID", ""), config.ClientAssertion(clientAssertion))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "first-token")
        assertAuthenticatedRequest(t, cfg, mock, "second-token")
        assertAuthenticatedRequest(t, cfg, mock, "second-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 2)
        for _, entry := range history {
            require.Equal(t, http.MethodPost, entry.Method)
            require.Equal(t, "/oauth/token", entry.Endpoint)
            require.Empty(t, entry.Headers.Get("Authorization"))
            parameters, err := url.ParseQuery(string(entry.Body))
            require.NoError(t, err)
            require.Equal(t, url.Values{
                "grant_type": {"client_credentials"}, "client_id": {"clientID"},
                "client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
                "client_assertion":      {clientAssertion},
            }, parameters)
        }
    })

    t.Run("client assertion preserves requested scopes", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL,
            config.ClientCredentials("clientID", ""), config.ClientAssertion(clientAssertion),
            config.Scopes("scim.read", "scim.write"))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        parameters, err := url.ParseQuery(string(history[0].Body))
        require.NoError(t, err)
        require.Equal(t, url.Values{
            "grant_type": {"client_credentials"}, "client_id": {"clientID"},
            "client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
            "client_assertion":      {clientAssertion}, "scope": {"scim.read scim.write"},
        }, parameters)
    })

    t.Run("rejects client secret combined with client assertion", func(t *testing.T) {
        for _, options := range [][]config.Option{
            {config.ClientCredentials("clientID", "secret"), config.ClientAssertion(clientAssertion)},
            {config.ClientAssertion(clientAssertion), config.ClientCredentials("clientID", "secret")},
        } {
            mock, apiURL, _ := startConfigMock(t)
            _, err := config.New(apiURL, options...)
            require.EqualError(t, err, "client secret and client assertion cannot be used together")
            require.Empty(t, mock.UaaServer.History(), "invalid authentication must be rejected before token acquisition")
        }
    })

    t.Run("validates client assertion format during token acquisition", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL,
            config.ClientCredentials("clientID", ""), config.ClientAssertion("not-a-jwt"))
        require.NoError(t, err)
        source, err := cfg.CreateOAuth2TokenSource(context.Background())
        require.NoError(t, err)
        _, err = source.Token()
        require.EqualError(t, err, "token must have three parts separated by '.'")
        require.Empty(t, mock.UaaServer.History())
    })
}

func TestToken(t *testing.T) {
    t.Run("with empty token", func(t *testing.T) {
        _, err := config.New("https://api.example.com",
            config.Token("", ""),
            config.AuthTokenURL("https://login.cf.example.com", "https://token.cf.example.com")) // skip service discovery
        require.Error(t, err)
        require.ErrorContains(t, err, "invalid CF API token")
    })

    t.Run("with access token", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL, config.Token(unexpiredAccessToken, ""))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, unexpiredAccessToken)
        require.Empty(t, mock.UaaServer.History(), "a valid access token must not trigger an exchange")
        source, err := cfg.CreateOAuth2TokenSource(context.Background())
        require.NoError(t, err)
        token, err := source.Token()
        require.NoError(t, err)
        require.Equal(t, unexpiredAccessToken, token.AccessToken)
        require.Empty(t, token.RefreshToken)
    })

    t.Run("with expired access token and no refresh token", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL, config.Token(accessToken, ""))
        require.NoError(t, err)
        source, err := cfg.CreateOAuth2TokenSource(context.Background())
        require.NoError(t, err)
        _, err = source.Token()
        require.ErrorContains(t, err, "token expired and refresh token is not set")
        require.Empty(t, mock.UaaServer.History())
    })

    t.Run("with refresh token", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL, config.Token("", refreshToken))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        assertTokenRequest(t, history[0], url.Values{
            "grant_type": {"refresh_token"}, "refresh_token": {refreshToken},
        }, "cf", "")
    })

    t.Run("with access token and refresh token", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL, config.Token(accessToken, refreshToken))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        assertTokenRequest(t, history[0], url.Values{
            "grant_type": {"refresh_token"}, "refresh_token": {refreshToken},
        }, "cf", "")
    })

    t.Run("with unexpired access token and refresh token", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL, config.Token(unexpiredAccessToken, refreshToken))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, unexpiredAccessToken)
        require.Empty(t, mock.UaaServer.History())
        source, err := cfg.CreateOAuth2TokenSource(context.Background())
        require.NoError(t, err)
        token, err := source.Token()
        require.NoError(t, err)
        require.Equal(t, unexpiredAccessToken, token.AccessToken)
        require.Equal(t, refreshToken, token.RefreshToken)
    })

    t.Run("with access token and custom clientID", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL,
            config.Token(unexpiredAccessToken, ""), config.ClientCredentials("myapp", ""))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, unexpiredAccessToken)
        require.Empty(t, mock.UaaServer.History())
    })

    t.Run("with expired access token and custom clientID", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL,
            config.Token(accessToken, refreshToken), config.ClientCredentials("myapp", ""))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        assertTokenRequest(t, history[0], url.Values{
            "grant_type": {"refresh_token"}, "refresh_token": {refreshToken},
        }, "myapp", "")
    })

    t.Run("with custom http.Client without a transport and skip TLS verification", func(t *testing.T) {
        c, err := config.New("https://api.example.com",
            config.Token(accessToken, refreshToken),
            config.AuthTokenURL("https://login.cf.example.com", "https://token.cf.example.com"), // skip service discovery
            config.SkipTLSValidation(),
            config.HttpClient(&http.Client{}))
        require.NoError(t, err)
        require.NotNil(t, c.HTTPClient())
        require.NotNil(t, c.HTTPClient().Transport)
        require.NotNil(t, c.HTTPClient().Transport.(*http.Transport).TLSClientConfig)
        require.True(t, c.HTTPClient().Transport.(*http.Transport).TLSClientConfig.InsecureSkipVerify)
    })
}

func TestNewConfigFromCFHomeDir(t *testing.T) {
    t.Setenv("CF_USERNAME", "")
    t.Setenv("CF_PASSWORD", "")

    t.Run("without overrides", func(t *testing.T) {
        mock, apiURL, uaaURL := startConfigMock(t)
        cfHomeDir := writeConfigCFHome(t, apiURL, uaaURL, accessToken)
        cfg, err := config.NewFromCFHomeDir(cfHomeDir)
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        assertTokenRequest(t, history[0], url.Values{
            "grant_type": {"refresh_token"}, "refresh_token": {refreshToken},
        }, "cf", "")
        // The fixture supplies endpoints, so only the setup's discovery GET and
        // the authenticated request should reach the API mock.
        require.Len(t, mock.ApiServer.History(), 2)
    })

    t.Run("with an unexpired token from CF home", func(t *testing.T) {
        mock, apiURL, uaaURL := startConfigMock(t)
        cfHomeDir := writeConfigCFHome(t, apiURL, uaaURL, unexpiredAccessToken)
        cfg, err := config.NewFromCFHomeDir(cfHomeDir)
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, unexpiredAccessToken)
        require.Empty(t, mock.UaaServer.History())
        source, err := cfg.CreateOAuth2TokenSource(context.Background())
        require.NoError(t, err)
        token, err := source.Token()
        require.NoError(t, err)
        require.Equal(t, unexpiredAccessToken, token.AccessToken)
        require.Equal(t, refreshToken, token.RefreshToken)
    })

    t.Run("with with CF_USERNAME and CF_PASSWORD set", func(t *testing.T) {
        mock, apiURL, uaaURL := startConfigMock(t)
        cfHomeDir := writeConfigCFHome(t, apiURL, uaaURL, accessToken)
        t.Setenv("CF_USERNAME", "admin")
        t.Setenv("CF_PASSWORD", "pass")
        cfg, err := config.NewFromCFHomeDir(cfHomeDir)
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1)
        assertTokenRequest(t, history[0], url.Values{
            "grant_type": {"password"}, "username": {"admin"}, "password": {"pass"},
        }, "cf", "")
    })

    t.Run("with override options", func(t *testing.T) {
        mock, apiURL, uaaURL := startConfigMock(t)
        cfHomeDir := writeConfigCFHome(t, apiURL, uaaURL, accessToken)
        overrideMock, _, overrideUaaURL := startConfigMock(t)
        cfg, err := config.NewFromCFHomeDir(cfHomeDir,
            config.UserPassword("admin", "pass"),
            config.AuthTokenURL(overrideUaaURL, overrideUaaURL))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        require.Empty(t, mock.UaaServer.History(), "overridden UAA URL must not be used")
        history := overrideMock.UaaServer.History()
        require.Len(t, history, 1)
        assertTokenRequest(t, history[0], url.Values{
            "grant_type": {"password"}, "username": {"admin"}, "password": {"pass"},
        }, "cf", "")
    })
}

func TestJwBearerAssertion(t *testing.T) {
    // A syntactically valid JWT (three base64url segments). The fake UAA
    // server in testutil does not verify the assertion's signature or
    // claims, so this is sufficient for exercising the exchange flow.
    const validAssertion = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ0ZXN0In0.c2ln"

    t.Run("eager exchange sends the assertion to UAA", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        cfg, err := config.New(apiURL, config.JWTBearerAssertion(validAssertion))
        require.NoError(t, err)
        assertAuthenticatedRequest(t, cfg, mock, "mock-access-token")
        history := mock.UaaServer.History()
        require.Len(t, history, 1, "the eager token must be reused for API requests")
        require.Equal(t, http.MethodPost, history[0].Method)
        require.Equal(t, "/oauth/token", history[0].Endpoint)
        parameters, err := url.ParseQuery(string(history[0].Body))
        require.NoError(t, err)
        require.Equal(t, url.Values{
            "grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
            "assertion":  {validAssertion}, "client_id": {"cf"},
        }, parameters)
    })

    t.Run("hands off to refresh-token flow when UAA issues a refresh_token", func(t *testing.T) {
        mock, apiURL, _ := startConfigMock(t)
        mock.UaaServer.Mock(http.MethodPost, "/oauth/token", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            _ = r.ParseForm()
            w.Header().Set("Content-Type", "application/json")
            if r.Form.Get("grant_type") == "refresh_token" {
                _, _ = io.WriteString(w, `{"access_token":"refreshed-token","refresh_token":"barfoo","token_type":"bearer","expires_in":600}`)
            } else {
                // Already inside oauth2's expiry buffer: refresh without sleep.
                _, _ = io.WriteString(w, `{"access_token":"assertion-token","refresh_token":"barfoo","token_type":"bearer","expires_in":1}`)
            }
        }))
        cfg, err := config.New(apiURL, config.JWTBearerAssertion(validAssertion))
        require.NoError(t, err)

        src, err := cfg.CreateOAuth2TokenSource(context.Background())
        require.NoError(t, err)

        token, err := src.Token()
        require.NoError(t, err)
        require.Equal(t, "refreshed-token", token.AccessToken)
        require.Equal(t, "barfoo", token.RefreshToken)
        history := mock.UaaServer.History()
        require.Len(t, history, 3)
        for _, entry := range history[:2] {
            require.Equal(t, http.MethodPost, entry.Method)
            require.Equal(t, "/oauth/token", entry.Endpoint)
            parameters, err := url.ParseQuery(string(entry.Body))
            require.NoError(t, err)
            require.Equal(t, url.Values{
                "grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
                "assertion":  {validAssertion}, "client_id": {"cf"},
            }, parameters)
        }
        assertTokenRequest(t, history[2], url.Values{
            "grant_type": {"refresh_token"}, "refresh_token": {"barfoo"},
        }, "cf", "")
        _, err = src.Token()
        require.NoError(t, err)
        require.Len(t, mock.UaaServer.History(), 3, "the refreshed token must be cached")
    })

    t.Run("caches access token when UAA does not issue a refresh_token", func(t *testing.T) {
        var hits []string
        ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            hits = append(hits, r.Method+" "+r.URL.Path)
            w.Header().Set("Content-Type", "application/json")
            _, _ = io.WriteString(w, `{"access_token":"a","token_type":"bearer","expires_in":600}`)
        }))
        defer ts.Close()

        cfg, err := config.New("https://api.example.com",
            config.JWTBearerAssertion(validAssertion),
            config.AuthTokenURL(ts.URL, ts.URL))
        require.NoError(t, err)
        require.Equal(t, []string{"POST /oauth/token"}, hits, "eager exchange should hit UAA exactly once at config-init time")

        src, err := cfg.CreateOAuth2TokenSource(context.Background())
        require.NoError(t, err)
        // Cached token is reused; UAA must not be called again.
        token, err := src.Token()
        require.NoError(t, err)
        require.Equal(t, "a", token.AccessToken)
        token, err = src.Token()
        require.NoError(t, err)
        require.Equal(t, "a", token.AccessToken)
        require.Equal(t, []string{"POST /oauth/token", "POST /oauth/token"}, hits,
            "the second CreateOAuth2TokenSource performs a fresh exchange; "+
                "subsequent Token() calls on the cached source must not re-hit UAA")
    })

    t.Run("returns diagnostic when cached access token expires without a refresh_token", func(t *testing.T) {
        // expires_in:1 puts the token within oauth2's 10-second expiry buffer,
        // so ReuseTokenSource treats it as already-expired and falls through
        // to the diagnostic source on the very next Token() call.
        ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            w.Header().Set("Content-Type", "application/json")
            _, _ = io.WriteString(w, `{"access_token":"a","token_type":"bearer","expires_in":1}`)
        }))
        defer ts.Close()

        cfg, err := config.New("https://api.example.com",
            config.JWTBearerAssertion(validAssertion),
            config.AuthTokenURL(ts.URL, ts.URL))
        require.NoError(t, err)

        src, err := cfg.CreateOAuth2TokenSource(context.Background())
        require.NoError(t, err)
        _, err = src.Token()
        require.Error(t, err)
        require.Contains(t, err.Error(), "no refresh token was issued by UAA")
    })

    t.Run("invalid assertion fails at config.New time", func(t *testing.T) {
        // UAA rejects the exchange. config.New must surface the error
        // rather than deferring it to the first authenticated API call.
        ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            w.WriteHeader(http.StatusUnauthorized)
            _, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"assertion expired"}`)
        }))
        defer ts.Close()

        _, err := config.New("https://api.example.com",
            config.JWTBearerAssertion(validAssertion),
            config.AuthTokenURL(ts.URL, ts.URL))
        require.Error(t, err)
        require.Contains(t, err.Error(), "jwt-bearer assertion exchange failed")
    })

    t.Run("rejects ClientAssertion combined with JWTBearerAssertion", func(t *testing.T) {
        // The refresh-token handoff cannot replay a ClientAssertion: refreshes
        // would silently fall back to client_id/client_secret auth and fail at
        // runtime if UAA requires client_assertion. Reject up front.
        _, err := config.New("https://api.example.com",
            config.JWTBearerAssertion(validAssertion),
            config.ClientCredentials("clientID", ""),
            config.ClientAssertion(clientAssertion),
            config.AuthTokenURL("https://login.cf.example.com", "https://token.cf.example.com"))
        require.Error(t, err)
        require.Contains(t, err.Error(), "client assertion is not supported with the JWT Bearer assertion grant")
    })
}

func TestAssertionTokenRequestContextCancellation(t *testing.T) {
    const userAssertion = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ1c2VyIn0.c2ln"
    for _, grant := range []struct {
        name    string
        options []config.Option
        // JWT bearer exchanges eagerly during config.New; its subsequent
        // CreateOAuth2TokenSource call performs another exchange.
        eager bool
    }{
        {name: "client assertion", options: []config.Option{
            config.ClientCredentials("clientID", ""), config.ClientAssertion(clientAssertion),
        }},
        {name: "JWT bearer", eager: true, options: []config.Option{
            config.JWTBearerAssertion(userAssertion),
        }},
    } {
        t.Run(grant.name, func(t *testing.T) {
            for _, afterHeaders := range []bool{false, true} {
                name := "before response headers"
                if afterHeaders {
                    name = "while reading response body"
                }
                t.Run(name, func(t *testing.T) {
                    arrived := make(chan struct{})
                    release := make(chan struct{})
                    var calls atomic.Int32
                    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                        if grant.eager && calls.Add(1) == 1 {
                            w.Header().Set("Content-Type", "application/json")
                            _, _ = io.WriteString(w, `{"access_token":"initial","refresh_token":"refresh","token_type":"bearer","expires_in":600}`)
                            return
                        }
                        if afterHeaders {
                            w.Header().Set("Content-Type", "application/json")
                            _, _ = io.WriteString(w, "{")
                            w.(http.Flusher).Flush()
                        }
                        close(arrived)
                        select {
                        case <-r.Context().Done():
                        case <-release:
                        }
                    }))
                    defer server.Close()
                    defer close(release)

                    options := append([]config.Option{}, grant.options...)
                    options = append(options, config.AuthTokenURL(server.URL, server.URL))
                    cfg, err := config.New(server.URL, options...)
                    require.NoError(t, err)
                    ctx, cancel := context.WithCancel(context.Background())
                    defer cancel()
                    done := make(chan error, 1)
                    go func() {
                        source, err := cfg.CreateOAuth2TokenSource(ctx)
                        if err == nil {
                            _, err = source.Token()
                        }
                        done <- err
                    }()
                    select {
                    case <-arrived:
                    case err := <-done:
                        t.Fatalf("token acquisition ended before reaching UAA: %v", err)
                    case <-time.After(5 * time.Second):
                        t.Fatal("token request did not reach UAA")
                    }
                    cancel()
                    select {
                    case err := <-done:
                        if !errors.Is(err, context.Canceled) {
                            t.Errorf("got %v; want an error wrapping context.Canceled", err)
                        }
                    case <-time.After(time.Second):
                        t.Error("token acquisition did not stop promptly after cancellation")
                    }
                })
            }
        })
    }
}
