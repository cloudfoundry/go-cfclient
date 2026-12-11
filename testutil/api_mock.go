package testutil

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-martini/martini"
	"github.com/martini-contrib/render"
)

var (
	mux           *http.ServeMux
	server        *httptest.Server
	fakeUAAServer *httptest.Server
)

// ApiMockServer pairs independent API and UAA mock servers.
type ApiMockServer struct {
	ApiServer *MockServer
	UaaServer *MockServer
}

// Start starts UAA before the API server and returns the API server URL.
func (s *ApiMockServer) Start() string {
	s.UaaServer.Start()
	return s.ApiServer.Start()
}

// Stop stops the API server before UAA so active API requests can finish.
func (s *ApiMockServer) Stop() {
	s.ApiServer.Stop()
	s.UaaServer.Stop()
}

// NewApiMockServer initializes API discovery and a UAA token endpoint without
// starting either server. Call Start before requesting API discovery.
// Additional or replacement endpoints can be registered using Mock.
func NewApiMockServer() *ApiMockServer {
	mock := &ApiMockServer{ApiServer: &MockServer{}, UaaServer: &MockServer{}}
	var tokenCount atomic.Uint64
	mock.UaaServer.Mock(http.MethodPost, "/oauth/token", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"token_type":    "bearer",
			"access_token":  "foobar" + strconv.FormatUint(tokenCount.Add(1), 10),
			"refresh_token": "barfoo",
			"expires_in":    3,
		})
	}))
	mock.ApiServer.Mock(http.MethodGet, "/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Derive the API URL from the incoming request to avoid acquiring its
		// lifecycle mutex inside a handler while Stop waits for that handler.
		apiURL := "http://" + r.Host
		mock.UaaServer.lifecycleMu.Lock()
		uaaURL := ""
		if mock.UaaServer.server != nil {
			uaaURL = mock.UaaServer.server.URL
		}
		mock.UaaServer.lifecycleMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(apiDiscovery(apiURL, uaaURL))
	}))
	return mock
}

type MockRoute struct {
	Method           string
	Endpoint         string
	Output           []string
	UserAgent        string
	Status           int
	Statuses         []int
	QueryString      string
	PostForm         string
	RedirectLocation string
}

func SetupFakeAPIServer() string {
	if fakeUAAServer == nil {
		SetupFakeUAAServer(3)
	}
	mux = http.NewServeMux()
	server = httptest.NewServer(mux)
	return server.URL
}

func SetupFakeUAAServer(expiresIn int) string {
	uaaMux := http.NewServeMux()
	fakeUAAServer = httptest.NewServer(uaaMux)
	m := martini.New()
	m.Use(render.Renderer())
	r := martini.NewRouter()
	count := 1
	r.Post("/oauth/token", func(r render.Render) {
		r.JSON(200, map[string]interface{}{
			"token_type":    "bearer",
			"access_token":  "foobar" + strconv.Itoa(count),
			"refresh_token": "barfoo",
			"expires_in":    expiresIn,
		})
		count = count + 1
	})
	r.NotFound(func() string { return "" })
	m.Action(r.Handle)
	uaaMux.Handle("/", m)
	return fakeUAAServer.URL
}

func Setup(mock MockRoute, t *testing.T) string {
	return SetupMultiple([]MockRoute{mock}, t)
}

func SetupMultiple(mockEndpoints []MockRoute, t *testing.T) string {
	if server == nil {
		SetupFakeAPIServer()
	}
	m := martini.New()
	m.Use(render.Renderer())
	r := martini.NewRouter()
	for _, mock := range mockEndpoints {
		method := mock.Method
		endpoint := mock.Endpoint
		userAgent := mock.UserAgent
		status := mock.Status
		statuses := mock.Statuses
		queryString := mock.QueryString
		postFormBody := mock.PostForm
		redirectLocation := mock.RedirectLocation

		// TODO: add support for other HTTP verbs
		// GET optionally supports returning multiple results for the same endpoint
		output := mock.Output
		if len(output) == 0 {
			output = []string{""}
		}

		// if a separate status wasn't specified for each call, reuse the same status
		if len(statuses) == 0 {
			statuses = make([]int, len(output))
			for i := range statuses {
				statuses[i] = status
			}
		}

		switch method {
		case "GET":
			count := 0
			r.Get(endpoint, func(res http.ResponseWriter, req *http.Request) (int, string) {
				testUserAgent(req.Header.Get("User-Agent"), userAgent, t)
				testQueryString(req.URL.RawQuery, queryString, t)
				if redirectLocation != "" {
					res.Header().Add("Location", redirectLocation)
				}
				singleOutput := output[count]
				status = statuses[count]
				count++
				return status, singleOutput
			})
		case "POST":
			count := 0
			r.Post(endpoint, func(res http.ResponseWriter, req *http.Request) (int, string) {
				testUserAgent(req.Header.Get("User-Agent"), userAgent, t)
				testQueryString(req.URL.RawQuery, queryString, t)
				testReqBody(req, postFormBody, t)
				if redirectLocation != "" {
					res.Header().Add("Location", redirectLocation)
				}
				singleOutput := output[count]
				status = statuses[count]
				count++
				return status, singleOutput
			})
		case "DELETE":
			count := 0
			r.Delete(endpoint, func(res http.ResponseWriter, req *http.Request) (int, string) {
				testUserAgent(req.Header.Get("User-Agent"), userAgent, t)
				testQueryString(req.URL.RawQuery, queryString, t)
				if redirectLocation != "" {
					res.Header().Add("Location", redirectLocation)
				}
				singleOutput := output[count]
				status = statuses[count]
				count++
				return status, singleOutput
			})
		case "PUT":
			count := 0
			r.Put(endpoint, func(res http.ResponseWriter, req *http.Request) (int, string) {
				testUserAgent(req.Header.Get("User-Agent"), userAgent, t)
				testQueryString(req.URL.RawQuery, queryString, t)
				testReqBody(req, postFormBody, t)
				if redirectLocation != "" {
					res.Header().Add("Location", redirectLocation)
				}
				singleOutput := output[count]
				status = statuses[count]
				count++
				return status, singleOutput
			})
		case "PATCH":
			count := 0
			r.Patch(endpoint, func(res http.ResponseWriter, req *http.Request) (int, string) {
				testUserAgent(req.Header.Get("User-Agent"), userAgent, t)
				testQueryString(req.URL.RawQuery, queryString, t)
				testReqBody(req, postFormBody, t)
				if redirectLocation != "" {
					res.Header().Add("Location", redirectLocation)
				}
				singleOutput := output[count]
				status = statuses[count]
				count++
				return status, singleOutput
			})
		case "PUT-FILE":
			count := 0
			r.Put(endpoint, func(res http.ResponseWriter, req *http.Request) (int, string) {
				testUserAgent(req.Header.Get("User-Agent"), userAgent, t)
				testBodyContains(req, postFormBody, t)
				if redirectLocation != "" {
					res.Header().Add("Location", redirectLocation)
				}
				singleOutput := output[count]
				status = statuses[count]
				count++
				return status, singleOutput
			})
		}
	}
	r.Get("/", func(r render.Render) {
		r.JSON(200, apiDiscovery(server.URL, fakeUAAServer.URL))
	})

	m.Action(r.Handle)
	mux.Handle("/", m)

	return server.URL
}

func apiDiscovery(apiURL, uaaURL string) map[string]any {
	return map[string]any{
		"links": map[string]any{
			"cloud_controller_v2": map[string]any{
				"href": apiURL + "/v2",
				"meta": map[string]any{
					"version": "2.155.0",
				},
			},
			"cloud_controller_v3": map[string]any{
				"href": apiURL + "/v3",
				"meta": map[string]any{
					"version": "3.90.0",
				},
			},
			"network_policy_v0": map[string]any{
				"href": "https://api.example.org/networking/v0/external",
			},
			"network_policy_v1": map[string]any{
				"href": "https://api.example.org/networking/v1/external",
			},
			"uaa": map[string]any{
				"href": uaaURL,
			},
			"login": map[string]any{
				"href": uaaURL,
			},
			"credhub": map[string]any{
				"href": "",
			},
			"routing": map[string]any{
				"href": "https://api.example.org/routing",
			},
			"logging": map[string]any{
				"href": "wss://doppler.example.org:443",
			},
			"log_cache": map[string]any{
				"href": "https://log-cache.example.org",
			},
			"log_stream": map[string]any{
				"href": "https://log-stream.example.org",
			},
			"app_ssh": map[string]any{
				"href": "ssh.example.org:2222",
				"meta": map[string]any{
					"host_key_fingerprint": "Y411oivJwZCUQnXHq83mdM5SKCK4ftyoSXI31RRe4Zs",
					"oauth_client":         "ssh-proxy",
				},
			},
		},
	}
}

func Teardown() {
	if server != nil {
		server.Close()
		server = nil
	}
	if fakeUAAServer != nil {
		fakeUAAServer.Close()
		fakeUAAServer = nil
	}
}

func testQueryString(QueryString string, QueryStringExp string, t *testing.T) {
	t.Helper()
	if QueryStringExp == "" {
		return
	}

	value, _ := url.QueryUnescape(QueryString)
	if QueryStringExp != value {
		t.Errorf("Error: Query string '%s' should be equal to '%s'", QueryStringExp, value)
	}
}

func testUserAgent(UserAgent string, UserAgentExp string, t *testing.T) {
	t.Helper()
	if len(UserAgentExp) < 1 {
		UserAgentExp = "Go-CF-Client/3.0"
	}
	if UserAgent != UserAgentExp {
		t.Errorf("Error: Agent %s should be equal to %s", UserAgent, UserAgentExp)
	}
}

func testReqBody(req *http.Request, postFormBody string, t *testing.T) {
	t.Helper()
	if postFormBody != "" {
		if body, err := io.ReadAll(req.Body); err != nil {
			t.Error("No request body but expected one")
		} else {
			defer func(Body io.ReadCloser) {
				_ = Body.Close()
			}(req.Body)
			require.JSONEq(t, postFormBody, string(body),
				"Expected request body (%s) does not equal request body (%s)", postFormBody, body)
		}
	}
}

func testBodyContains(req *http.Request, expected string, t *testing.T) {
	t.Helper()
	if expected != "" {
		if body, err := io.ReadAll(req.Body); err != nil {
			t.Error("No request body but expected one")
		} else {
			defer func(Body io.ReadCloser) {
				_ = Body.Close()
			}(req.Body)
			if !strings.Contains(string(body), expected) {
				t.Errorf("Expected request body (%s) was not found in actual request body (%s)", expected, body)
			}
		}
	}
}
