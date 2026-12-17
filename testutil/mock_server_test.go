package testutil_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/cloudfoundry/go-cfclient/v3/testutil"
	"github.com/stretchr/testify/require"
)

func TestMockServerDispatchAndHistory(t *testing.T) {
	var server testutil.MockServer
	server.Mock(http.MethodPost, "/apps", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Handler", "called")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.Copy(w, r.Body)
	}))
	baseURL := server.Start()
	t.Cleanup(server.Stop)
	req, err := http.NewRequest(http.MethodPost, baseURL+"/apps?space=one", strings.NewReader(`{"name":"app"}`))
	require.NoError(t, err)
	req.Header.Add("X-Test", "first")
	req.Header.Add("X-Test", "second")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close response body: %v", err)
		}
	}()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	require.Equal(t, "called", resp.Header.Get("X-Handler"))
	require.Equal(t, `{"name":"app"}`, string(body))

	history := server.History()
	require.Len(t, history, 1)
	require.Equal(t, http.MethodPost, history[0].Method)
	require.Equal(t, "/apps", history[0].Endpoint)
	require.Equal(t, []string{"first", "second"}, history[0].Headers.Values("X-Test"))
	require.Equal(t, `{"name":"app"}`, string(history[0].Body))
	history[0].Body[0] = '!'
	history[0].Headers["X-Test"][0] = "changed"
	require.Equal(t, `{"name":"app"}`, string(server.History()[0].Body))
	require.Equal(t, "first", server.History()[0].Headers.Get("X-Test"))
}

func TestMockServerExactMethodAndPathMatching(t *testing.T) {
	var server testutil.MockServer
	server.Mock(http.MethodGet, "/apps", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "apps")
	}))
	for _, tc := range []struct {
		method string
		path   string
		status int
	}{
		{http.MethodGet, "/apps?name=test", http.StatusOK},
		{http.MethodPost, "/apps", http.StatusNotFound},
		{http.MethodGet, "/apps/other", http.StatusNotFound},
		{http.MethodGet, "/unknown", http.StatusNotFound},
	} {
		w := httptest.NewRecorder()
		server.Handle(w, httptest.NewRequest(tc.method, tc.path, nil))
		require.Equal(t, tc.status, w.Code)
	}
	require.Len(t, server.History(), 4)
	require.Equal(t, "/unknown", server.History()[3].Endpoint)
}

func TestMockServerReplacesHandlersAndAllowsReentrantAccess(t *testing.T) {
	var server testutil.MockServer
	server.Mock(http.MethodGet, "/apps", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("replaced handler was invoked")
	}))
	server.Mock(http.MethodGet, "/apps", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.Mock(http.MethodGet, "/next", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusAccepted)
		}))
		_, _ = io.WriteString(w, strconv.Itoa(len(server.History())))
	}))
	w := httptest.NewRecorder()
	server.Handle(w, httptest.NewRequest(http.MethodGet, "/apps", nil))
	require.Equal(t, "1", w.Body.String())
	w = httptest.NewRecorder()
	server.Handle(w, httptest.NewRequest(http.MethodGet, "/next", nil))
	require.Equal(t, http.StatusAccepted, w.Code)
}

func TestMockServerStartStopAndRestart(t *testing.T) {
	var server testutil.MockServer
	server.Stop()
	server.Mock(http.MethodGet, "/apps", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	baseURL := server.Start()
	require.Equal(t, baseURL, server.Start())
	server.Stop()
	server.Stop()
	_, err := http.Get(baseURL + "/apps")
	require.Error(t, err)
	baseURL = server.Start()
	t.Cleanup(server.Stop)
	resp, err := http.Get(baseURL + "/apps")
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func TestMockServerConcurrentRegistrationAndHistory(t *testing.T) {
	var server testutil.MockServer
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			path := "/" + strconv.Itoa(i)
			server.Mock(http.MethodGet, path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}))
			w := httptest.NewRecorder()
			server.Handle(w, httptest.NewRequest(http.MethodGet, path, nil))
			if w.Code != http.StatusNoContent {
				t.Errorf("%s returned %d", path, w.Code)
			}
			_ = server.History()
		})
	}
	wg.Wait()
	require.Len(t, server.History(), 40)
}

func TestMockServerHistoryOrderDoesNotDependOnResponseCompletion(t *testing.T) {
	var server testutil.MockServer
	entered, release := make(chan struct{}), make(chan struct{})
	server.Mock(http.MethodGet, "/first", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
	}))
	var wg sync.WaitGroup
	wg.Go(func() { server.Handle(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/first", nil)) })
	<-entered
	server.Handle(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/second", nil))
	history := server.History()
	close(release)
	wg.Wait()
	require.Len(t, history, 2)
	require.Equal(t, "/first", history[0].Endpoint)
	require.Equal(t, "/second", history[1].Endpoint)
}
