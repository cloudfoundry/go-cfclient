package testutil

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
)

// RequestHistoryEntry records a request received by MockServer.
type RequestHistoryEntry struct {
	Method   string
	Endpoint string
	Headers  http.Header
	Body     []byte
}

// MockServer serves handlers registered for exact HTTP methods and URL paths.
// Its zero value is ready to use. Do not copy a MockServer after first use.
type MockServer struct {
	mu              sync.Mutex
	mockedEndpoints map[string]map[string]http.Handler
	requestHistory  []RequestHistoryEntry

	// Lifecycle locking is separate: Close waits for active requests, which
	// must still be able to acquire mu to record and dispatch their requests.
	lifecycleMu sync.Mutex
	server      *httptest.Server
}

// Start starts the server and returns its URL. If already started, it returns
// the existing URL. Registered handlers and history survive Stop and Start.
func (s *MockServer) Start() string {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.server == nil {
		s.server = httptest.NewServer(s)
	}
	return s.server.URL
}

// Stop closes the server before clearing it. Calling Stop more than once is safe.
func (s *MockServer) Stop() {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.server != nil {
		s.server.Close()
		s.server = nil
	}
}

// Mock registers or replaces a handler for a method and endpoint. A nil handler
// leaves that method and endpoint behaving as an unregistered route (404).
func (s *MockServer) Mock(method string, endpoint string, handler http.Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mockedEndpoints == nil {
		s.mockedEndpoints = make(map[string]map[string]http.Handler)
	}
	if s.mockedEndpoints[method] == nil {
		s.mockedEndpoints[method] = make(map[string]http.Handler)
	}
	s.mockedEndpoints[method][endpoint] = handler
}

// ServeHTTP implements http.Handler.
func (s *MockServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Handle(w, r)
}

// Handle records the request, then invokes its matching handler or returns 404.
// Matching uses URL.Path, excluding the query string. The body is restored so
// the registered handler can read it. Concurrent requests are logged in the
// order they acquire the recording mutex, rather than response completion order.
func (s *MockServer) Handle(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	var body []byte
	var err error
	if r.Body != nil {
		body, err = io.ReadAll(r.Body)
		_ = r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	endpoint := r.URL.Path
	s.requestHistory = append(s.requestHistory, RequestHistoryEntry{
		Method: r.Method, Endpoint: endpoint, Headers: r.Header.Clone(),
		Body: bytes.Clone(body),
	})
	handler := s.mockedEndpoints[r.Method][endpoint]
	s.mu.Unlock()

	if err != nil {
		http.Error(w, "cannot read request body", http.StatusBadRequest)
		return
	}
	if handler == nil {
		http.NotFound(w, r)
		return
	}
	handler.ServeHTTP(w, r)
}

// History returns independent snapshots of requests in recording order.
func (s *MockServer) History() []RequestHistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	history := make([]RequestHistoryEntry, len(s.requestHistory))
	for i, entry := range s.requestHistory {
		entry.Headers = entry.Headers.Clone()
		entry.Body = bytes.Clone(entry.Body)
		history[i] = entry
	}
	return history
}
