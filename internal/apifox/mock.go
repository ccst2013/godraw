package apifox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	mockMaxRoutes   = 200
	mockMaxBody     = 1 << 20
	mockMaxConfig   = 8 << 20
	mockMaxDelay    = 10000
	mockCSP         = "default-src 'none'; sandbox"
	mockSchemaDepth = 32
	mockSchemaNodes = 10000
)

// MockConfig is independent of Project. Port is a saved preference; Start uses
// its explicit argument (including zero) and never rewrites this preference.
type MockConfig struct {
	Port   int         `json:"port"`
	Routes []MockRoute `json:"routes"`
}

type MockRoute struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Enabled      bool              `json:"enabled"`
	Method       string            `json:"method"`
	Path         string            `json:"path"`
	StatusCode   int               `json:"statusCode"`
	ContentType  string            `json:"contentType"`
	Body         string            `json:"body"`
	Headers      []KV              `json:"headers"`
	DelayMs      int               `json:"delayMs"`
	Expectations []MockExpectation `json:"expectations,omitempty"`
}

// MockCondition is one parameter predicate of an expectation. Source is query,
// header or cookie; Op is eq, ne, gt, gte, lt, lte, contains or notcontains.
type MockCondition struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Name   string `json:"name"`
	Op     string `json:"op"`
	Value  string `json:"value"`
}

// MockExpectation is one conditional response of a route. Matching tries the
// enabled non-default expectations in order and answers with the first whose
// conditions all hold; when none matches it falls back to the Default
// expectation, whose conditions must still hold (empty conditions always
// hold). The default is the route's safety net: it cannot be disabled or
// deleted, and normalization forces Enabled=true on it. The route-level
// response fields are legacy migration sources only.
type MockExpectation struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Enabled     bool            `json:"enabled"`
	Default     bool            `json:"default,omitempty"`
	Conditions  []MockCondition `json:"conditions"`
	StatusCode  int             `json:"statusCode"`
	ContentType string          `json:"contentType"`
	Body        string          `json:"body"`
	Headers     []KV            `json:"headers"`
	DelayMs     int             `json:"delayMs"`
}

type MockStatus struct {
	Running   bool   `json:"running"`
	URL       string `json:"url"`
	Port      int    `json:"port"`
	Requests  int64  `json:"requests"`
	LastError string `json:"lastError"`
}

type mockSegment struct {
	literal string
	param   bool
}

type mockCompiledRoute struct {
	route    MockRoute
	segments []mockSegment
	shape    string
	statics  int
}

type mockRun struct {
	server   *http.Server
	cancel   context.CancelFunc
	done     chan struct{}
	mu       sync.Mutex
	stopping bool
	handlers sync.WaitGroup
}

// MockService owns only the supplied mock.json. It has no automatic startup or
// application lifecycle hooks: its owner must call Stop before exiting.
// Config snapshots, SaveConfig, HTTP handlers and lifecycle calls are race safe.
type MockService struct {
	mu        sync.RWMutex
	lifecycle sync.Mutex
	saveMu    sync.Mutex
	path      string
	config    MockConfig
	routes    []mockCompiledRoute // immutable after publication
	status    MockStatus
	run       *mockRun
}

func NewMockService(path string) (*MockService, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("mock: configuration path is empty")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("mock: configuration path: %w", err)
	}
	s := &MockService{path: abs, config: MockConfig{Routes: []MockRoute{}}}
	info, err := os.Lstat(abs)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("mock: stat configuration: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("mock: configuration must be a regular file, not a symlink")
	}
	if info.Size() > mockMaxConfig {
		return nil, errors.New("mock: configuration exceeds 8 MiB")
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, fmt.Errorf("mock: open configuration: %w", err)
	}
	data, readErr := io.ReadAll(io.LimitReader(f, mockMaxConfig+1))
	closeErr := f.Close()
	if readErr != nil {
		return nil, fmt.Errorf("mock: read configuration: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("mock: close configuration: %w", closeErr)
	}
	if len(data) > mockMaxConfig {
		return nil, errors.New("mock: configuration exceeds 8 MiB")
	}
	if err := mockCheckConfigJSON(data); err != nil {
		return nil, fmt.Errorf("mock: invalid configuration: %w", err)
	}
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return nil, errors.New("mock: configuration must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&s.config); err != nil {
		return nil, fmt.Errorf("mock: decode configuration: %w", err)
	}
	if err = mockJSONEnd(dec); err != nil {
		return nil, fmt.Errorf("mock: configuration: %w", err)
	}
	config, routes, _, err := mockPrepareConfig(s.config)
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(abs, 0600); err != nil {
		return nil, fmt.Errorf("mock: secure configuration permissions: %w", err)
	}
	s.config, s.routes = config, routes
	s.status.Port = config.Port
	return s, nil
}

func mockCloneConfig(config MockConfig) MockConfig {
	copyConfig := MockConfig{Port: config.Port, Routes: make([]MockRoute, len(config.Routes))}
	copy(copyConfig.Routes, config.Routes)
	for i := range copyConfig.Routes {
		copyConfig.Routes[i].Headers = append([]KV{}, config.Routes[i].Headers...)
		if config.Routes[i].Expectations == nil {
			continue
		}
		expectations := make([]MockExpectation, len(config.Routes[i].Expectations))
		copy(expectations, config.Routes[i].Expectations)
		for j := range expectations {
			expectations[j].Conditions = append([]MockCondition{}, config.Routes[i].Expectations[j].Conditions...)
			expectations[j].Headers = append([]KV{}, config.Routes[i].Expectations[j].Headers...)
		}
		copyConfig.Routes[i].Expectations = expectations
	}
	return copyConfig
}

func (s *MockService) GetConfig() MockConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return mockCloneConfig(s.config)
}

// SaveConfig validates even disabled rows. A failed validation/write leaves both
// the previous file and the active routes intact. Concurrent saves are serialized.
func (s *MockService) SaveConfig(config MockConfig) error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	config, routes, data, err := mockPrepareConfig(config)
	if err == nil {
		err = mockAtomicWrite(s.path, data)
	}
	if err != nil {
		s.mu.Lock()
		s.status.LastError = err.Error()
		s.mu.Unlock()
		return err
	}
	s.mu.Lock()
	s.config, s.routes = config, routes
	s.status.LastError = ""
	s.mu.Unlock()
	return nil
}

func mockAtomicWrite(path string, data []byte) error {
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("mock: refusing to replace a non-regular configuration file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("mock: stat configuration: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("mock: create configuration directory: %w", err)
	}
	f, err := os.CreateTemp(dir, ".mock-*.tmp")
	if err != nil {
		return fmt.Errorf("mock: create temporary configuration: %w", err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("mock: write configuration: %w", err)
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return fmt.Errorf("mock: replace configuration: %w", err)
	}
	return nil
}

func mockValidPort(port int) bool { return port >= 0 && port <= 65535 }

// Start listens on IPv4 loopback only. Requests counts all handled requests
// (including rejected Hosts), resets on successful Start and survives Stop.
// A failed/repeated Start changes only LastError, never the existing listener.
func (s *MockService) Start(port int) (MockStatus, error) {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	fail := func(err error) (MockStatus, error) {
		s.status.LastError = err.Error()
		return s.status, err
	}
	if s.run != nil {
		return fail(errors.New("mock: server is already running"))
	}
	if !mockValidPort(port) {
		return fail(errors.New("mock: port must be between 0 and 65535"))
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return fail(fmt.Errorf("mock: listen: %w", err))
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &mockRun{cancel: cancel, done: make(chan struct{})}
	run.server = &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			run.mu.Lock()
			if run.stopping {
				run.mu.Unlock()
				return
			}
			run.handlers.Add(1)
			run.mu.Unlock()
			defer run.handlers.Done()
			s.serveHTTP(w, r)
		}),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	s.run = run
	s.status = MockStatus{Running: true, URL: "http://127.0.0.1:" + strconv.Itoa(actualPort), Port: actualPort}
	go func() {
		err := run.server.Serve(listener)
		cancel()
		s.mu.Lock()
		if s.run == run {
			s.status.Running, s.status.URL = false, ""
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				s.status.LastError = "mock: serve: " + err.Error()
			}
		}
		s.mu.Unlock()
		close(run.done)
	}()
	return s.status, nil
}

// Stop cancels delayed/in-flight requests and closes connections, rather than
// waiting up to ten seconds for configured delays. It is idempotent. Port and
// request count retain their last values; URL is empty when not running.
func (s *MockService) Stop() error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	s.mu.RLock()
	run := s.run
	s.mu.RUnlock()
	if run == nil {
		return nil
	}
	run.mu.Lock()
	run.stopping = true
	run.mu.Unlock()
	run.cancel()
	err := run.server.Close()
	<-run.done
	run.handlers.Wait()
	s.mu.Lock()
	s.run = nil
	s.status.Running, s.status.URL = false, ""
	if err != nil {
		s.status.LastError = "mock: stop: " + err.Error()
	}
	s.mu.Unlock()
	return err
}

func (s *MockService) Status() MockStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

func mockToken(text string) bool {
	if text == "" {
		return false
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", rune(c)) {
			continue
		}
		return false
	}
	return true
}

func mockHeaderValue(value string) bool {
	if !utf8.ValidString(value) {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] == 127 || value[i] < 32 && value[i] != '\t' {
			return false
		}
	}
	return true
}

func mockReservedHeader(key string) bool {
	switch strings.ToLower(key) {
	case "content-security-policy", "content-security-policy-report-only", "x-content-type-options",
		"content-type", "content-length", "transfer-encoding", "connection", "keep-alive", "trailer", "upgrade", "te", "proxy-connection":
		return true
	}
	return false
}

// mockNormalizeRoute migrates a legacy route-level response into a default
// expectation and fills missing expectation/condition IDs and status codes.
// It also guarantees a Default fallback: a migrated expectation is Default,
// and a new-format route without any Default marker adopts its first
// expectation (old files predate the flag). The Default expectation is the
// route's safety net, so it is always enabled. It mutates only the
// caller-owned copy, never the published routes.
func mockNormalizeRoute(route *MockRoute) error {
	if len(route.Expectations) == 0 && (route.Body != "" || route.StatusCode != 0 || len(route.Headers) > 0 || route.DelayMs > 0 || route.ContentType != "") {
		status := route.StatusCode
		if status == 0 {
			status = 200
		}
		route.Expectations = []MockExpectation{{
			Name: "默认期望", Enabled: true, Default: true,
			StatusCode: status, ContentType: route.ContentType, Body: route.Body,
			Headers: append([]KV{}, route.Headers...), DelayMs: route.DelayMs,
		}}
	}
	hasDefault := false
	for i := range route.Expectations {
		if route.Expectations[i].Default {
			hasDefault = true
			break
		}
	}
	if !hasDefault && len(route.Expectations) > 0 {
		route.Expectations[0].Default = true
	}
	for i := range route.Expectations {
		exp := &route.Expectations[i]
		if exp.Default {
			// The fallback cannot be switched off; keep it answering.
			exp.Enabled = true
		}
		if exp.ID == "" {
			id, err := NewID()
			if err != nil {
				return fmt.Errorf("mock: expectation id: %w", err)
			}
			exp.ID = id
		}
		if exp.StatusCode == 0 {
			exp.StatusCode = 200
		}
		if exp.Conditions == nil {
			exp.Conditions = []MockCondition{}
		}
		if exp.Headers == nil {
			exp.Headers = []KV{}
		}
		for j := range exp.Conditions {
			if exp.Conditions[j].ID == "" {
				id, err := NewID()
				if err != nil {
					return fmt.Errorf("mock: condition id: %w", err)
				}
				exp.Conditions[j].ID = id
			}
		}
	}
	return nil
}

func mockPrepareConfig(config MockConfig) (MockConfig, []mockCompiledRoute, []byte, error) {
	bad := func(err error) (MockConfig, []mockCompiledRoute, []byte, error) { return MockConfig{}, nil, nil, err }
	if !mockValidPort(config.Port) {
		return bad(errors.New("mock: port must be between 0 and 65535"))
	}
	if len(config.Routes) > mockMaxRoutes {
		return bad(errors.New("mock: at most 200 routes are allowed"))
	}
	config = mockCloneConfig(config)
	for i := range config.Routes {
		if err := mockNormalizeRoute(&config.Routes[i]); err != nil {
			return bad(err)
		}
	}
	routes := make([]mockCompiledRoute, 0, len(config.Routes))
	budget := mockMaxConfig
	for i, route := range config.Routes {
		fail := func(text string) (MockConfig, []mockCompiledRoute, []byte, error) {
			return bad(fmt.Errorf("mock: route %d (%q): %s", i+1, route.ID, text))
		}
		switch route.Method {
		case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
		default:
			return fail("method must be GET, HEAD, POST, PUT, PATCH, DELETE or OPTIONS (uppercase)")
		}
		if route.StatusCode != 0 && (route.StatusCode < 200 || route.StatusCode > 599) {
			return fail("statusCode must be between 200 and 599 (no interim responses)")
		}
		if len(route.Body) > mockMaxBody {
			return fail("body exceeds 1 MiB")
		}
		if route.DelayMs < 0 || route.DelayMs > mockMaxDelay {
			return fail("delayMs must be between 0 and 10000")
		}
		if route.ContentType != "" {
			if !mockHeaderValue(route.ContentType) {
				return fail("invalid contentType")
			}
			mediaType, _, err := mime.ParseMediaType(route.ContentType)
			if err != nil {
				return fail("invalid contentType: " + err.Error())
			}
			if !strings.Contains(mediaType, "/") || strings.Contains(mediaType, "*") {
				return fail("contentType must be a concrete type/subtype")
			}
		}
		for _, text := range []string{route.ID, route.Name, route.Method, route.Path, route.ContentType, route.Body} {
			if !utf8.ValidString(text) {
				return fail("configuration strings must be valid UTF-8")
			}
			budget -= len(text)
			if budget < 0 {
				return bad(errors.New("mock: configuration exceeds 8 MiB"))
			}
		}
		for _, header := range route.Headers {
			if !mockToken(header.Key) || !mockHeaderValue(header.Value) || !utf8.ValidString(header.Desc) {
				return fail("invalid header name/value (control characters including CRLF are forbidden)")
			}
			if mockReservedHeader(header.Key) {
				return fail("reserved response header: " + header.Key + "; use contentType for Content-Type")
			}
			budget -= len(header.Key) + len(header.Value) + len(header.Desc) + 32
			if budget < 0 {
				return bad(errors.New("mock: configuration exceeds 8 MiB"))
			}
		}
		for j, exp := range route.Expectations {
			expFail := func(text string) (MockConfig, []mockCompiledRoute, []byte, error) {
				return bad(fmt.Errorf("mock: route %d (%q) expectation %d (%q): %s", i+1, route.ID, j+1, exp.Name, text))
			}
			if exp.StatusCode < 200 || exp.StatusCode > 599 {
				return expFail("statusCode must be between 200 and 599 (no interim responses)")
			}
			if len(exp.Body) > mockMaxBody {
				return expFail("body exceeds 1 MiB")
			}
			if exp.DelayMs < 0 || exp.DelayMs > mockMaxDelay {
				return expFail("delayMs must be between 0 and 10000")
			}
			if exp.ContentType != "" {
				if !mockHeaderValue(exp.ContentType) {
					return expFail("invalid contentType")
				}
				mediaType, _, err := mime.ParseMediaType(exp.ContentType)
				if err != nil {
					return expFail("invalid contentType: " + err.Error())
				}
				if !strings.Contains(mediaType, "/") || strings.Contains(mediaType, "*") {
					return expFail("contentType must be a concrete type/subtype")
				}
			}
			for _, text := range []string{exp.ID, exp.Name, exp.ContentType, exp.Body} {
				if !utf8.ValidString(text) {
					return expFail("configuration strings must be valid UTF-8")
				}
				budget -= len(text)
				if budget < 0 {
					return bad(errors.New("mock: configuration exceeds 8 MiB"))
				}
			}
			for _, header := range exp.Headers {
				if !mockToken(header.Key) || !mockHeaderValue(header.Value) || !utf8.ValidString(header.Desc) {
					return expFail("invalid header name/value (control characters including CRLF are forbidden)")
				}
				if mockReservedHeader(header.Key) {
					return expFail("reserved response header: " + header.Key + "; use contentType for Content-Type")
				}
				budget -= len(header.Key) + len(header.Value) + len(header.Desc) + 32
				if budget < 0 {
					return bad(errors.New("mock: configuration exceeds 8 MiB"))
				}
			}
			for k, cond := range exp.Conditions {
				condFail := func(text string) (MockConfig, []mockCompiledRoute, []byte, error) {
					return bad(fmt.Errorf("mock: route %d (%q) expectation %d (%q) condition %d: %s", i+1, route.ID, j+1, exp.Name, k+1, text))
				}
				switch cond.Source {
				case "query", "header", "cookie":
				default:
					return condFail("source must be query, header or cookie")
				}
				switch cond.Op {
				case "eq", "ne", "gt", "gte", "lt", "lte", "contains", "notcontains":
				default:
					return condFail("op must be eq, ne, gt, gte, lt, lte, contains or notcontains")
				}
				if strings.TrimSpace(cond.Name) == "" {
					return condFail("condition name must not be empty")
				}
				for _, text := range []string{cond.ID, cond.Source, cond.Name, cond.Op, cond.Value} {
					if !utf8.ValidString(text) {
						return condFail("configuration strings must be valid UTF-8")
					}
					budget -= len(text)
					if budget < 0 {
						return bad(errors.New("mock: configuration exceeds 8 MiB"))
					}
				}
				budget -= 32
				if budget < 0 {
					return bad(errors.New("mock: configuration exceeds 8 MiB"))
				}
			}
		}
		segments, shape, statics, err := mockParsePath(route.Path)
		if err != nil {
			return fail(err.Error())
		}
		candidate := mockCompiledRoute{route: route, segments: segments, shape: shape, statics: statics}
		for _, prev := range routes {
			if prev.shape == shape {
				if prev.route.Method == route.Method {
					return fail("duplicate path/template and method: " + prev.route.Path)
				}
				continue
			}
			if mockAmbiguous(prev.segments, segments) {
				return fail("ambiguous overlapping template: " + prev.route.Path)
			}
		}
		routes = append(routes, candidate)
	}
	for i := range routes {
		routes[i].route = config.Routes[i]
	}
	// Overlapping routes must have a strict subset relationship. Thus static
	// segment count implements specificity without registration-order effects.
	sort.SliceStable(routes, func(i, j int) bool { return routes[i].statics > routes[j].statics })
	data, err := json.Marshal(config)
	if err != nil {
		return bad(fmt.Errorf("mock: encode configuration: %w", err))
	}
	if len(data) > mockMaxConfig {
		return bad(errors.New("mock: configuration exceeds 8 MiB"))
	}
	return config, routes, data, nil
}

func mockParsePath(path string) ([]mockSegment, string, int, error) {
	bad := func() ([]mockSegment, string, int, error) {
		return nil, "", 0, errors.New("invalid path: use an absolute literal path with optional whole-segment {name} parameters; no escapes, catch-all, query, fragment, dot or empty interior segments")
	}
	if len(path) == 0 || len(path) > 4096 || path[0] != '/' || strings.ContainsAny(path, "?#\\%*") || !utf8.ValidString(path) {
		return bad()
	}
	for _, c := range path {
		if unicode.IsSpace(c) || unicode.IsControl(c) {
			return bad()
		}
	}
	parts := strings.Split(path[1:], "/")
	segments := make([]mockSegment, len(parts))
	shape := make([]string, len(parts))
	names := make(map[string]bool)
	statics := 0
	for i, part := range parts {
		if part == "." || part == ".." || part == "" && i != len(parts)-1 {
			return bad()
		}
		if strings.ContainsAny(part, "{}") {
			if len(part) < 3 || part[0] != '{' || part[len(part)-1] != '}' {
				return bad()
			}
			name := part[1 : len(part)-1]
			for j, c := range name {
				if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || j > 0 && c >= '0' && c <= '9' {
					continue
				}
				return bad()
			}
			if names[name] {
				return bad()
			}
			names[name] = true
			segments[i].param, shape[i] = true, "{}"
		} else {
			segments[i].literal, shape[i] = part, part
			statics++
		}
	}
	return segments, strings.Join(shape, "/"), statics, nil
}

func mockAmbiguous(a, b []mockSegment) bool {
	if len(a) != len(b) {
		return false
	}
	aMore, bMore := false, false
	for i := range a {
		if !a[i].param && !b[i].param && a[i].literal != b[i].literal {
			return false
		}
		// Parameters never match an empty trailing segment.
		if a[i].param && !b[i].param && b[i].literal == "" || b[i].param && !a[i].param && a[i].literal == "" {
			return false
		}
		if !a[i].param && b[i].param {
			aMore = true
		}
		if a[i].param && !b[i].param {
			bMore = true
		}
	}
	return aMore && bMore
}

func mockAllowedHost(host string) bool {
	if strings.ContainsAny(host, "[]") {
		return false
	}
	if strings.Contains(host, ":") {
		name, port, err := net.SplitHostPort(host)
		if err != nil || port == "" {
			return false
		}
		for _, c := range port {
			if c < '0' || c > '9' {
				return false
			}
		}
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return false
		}
		host = name
	}
	return host == "127.0.0.1" || strings.EqualFold(host, "localhost")
}

func mockRequestParts(r *http.Request) ([]string, bool) {
	path := r.URL.EscapedPath()
	if len(path) == 0 || len(path) > 12288 || path[0] != '/' {
		return nil, false
	}
	parts := strings.Split(path[1:], "/")
	for i, part := range parts {
		decoded, err := url.PathUnescape(part)
		if err != nil || !utf8.ValidString(decoded) || strings.ContainsAny(decoded, "/\\") || decoded == "." || decoded == ".." || decoded == "" && i != len(parts)-1 {
			return nil, false
		}
		for _, c := range decoded {
			if unicode.IsControl(c) {
				return nil, false
			}
		}
		parts[i] = decoded
	}
	return parts, true
}

func mockMatches(segments []mockSegment, parts []string) bool {
	if len(segments) != len(parts) {
		return false
	}
	for i, segment := range segments {
		if segment.param {
			if parts[i] == "" {
				return false
			}
		} else if segment.literal != parts[i] {
			return false
		}
	}
	return true
}

// mockExpectationMatches reports whether every condition of exp holds for r.
// An expectation without conditions always matches and acts as the default.
// Numeric comparisons require both sides to parse as float64; otherwise the
// condition fails. Missing query/header/cookie values compare as "".
func mockExpectationMatches(exp *MockExpectation, r *http.Request) bool {
	for _, cond := range exp.Conditions {
		var actual string
		switch cond.Source {
		case "query":
			actual = r.URL.Query().Get(cond.Name)
		case "header":
			actual = r.Header.Get(cond.Name)
		case "cookie":
			if cookie, err := r.Cookie(cond.Name); err == nil {
				actual = cookie.Value
			}
		default:
			return false
		}
		switch cond.Op {
		case "eq":
			if actual != cond.Value {
				return false
			}
		case "ne":
			if actual == cond.Value {
				return false
			}
		case "contains":
			if !strings.Contains(actual, cond.Value) {
				return false
			}
		case "notcontains":
			if strings.Contains(actual, cond.Value) {
				return false
			}
		case "gt", "gte", "lt", "lte":
			left, errLeft := strconv.ParseFloat(actual, 64)
			right, errRight := strconv.ParseFloat(cond.Value, 64)
			if errLeft != nil || errRight != nil {
				return false
			}
			switch cond.Op {
			case "gt":
				if left <= right {
					return false
				}
			case "gte":
				if left < right {
					return false
				}
			case "lt":
				if left >= right {
					return false
				}
			case "lte":
				if left > right {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

func mockErrorResponse(w http.ResponseWriter, r *http.Request, status int) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	if r.Method != "HEAD" {
		_, _ = io.WriteString(w, http.StatusText(status)+"\n")
	}
}

// Routing selects the most-specific enabled PATH first, then the method within
// that template. A static path therefore cannot fall through to a parameter
// route for another method. HEAD falls back to GET; OPTIONS is not synthesized.
func (s *MockService) serveHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", mockCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	s.mu.Lock()
	s.status.Requests++
	routes := s.routes
	s.mu.Unlock()
	if !mockAllowedHost(r.Host) {
		mockErrorResponse(w, r, http.StatusForbidden)
		return
	}
	parts, valid := mockRequestParts(r)
	if !valid {
		mockErrorResponse(w, r, http.StatusNotFound)
		return
	}
	shape, found := "", false
	var selected, headFallback *MockRoute
	allowed := make(map[string]bool)
	for i := range routes {
		entry := &routes[i]
		if !entry.route.Enabled || !mockMatches(entry.segments, parts) {
			continue
		}
		if !found {
			shape, found = entry.shape, true
		}
		if entry.shape != shape {
			continue
		}
		allowed[entry.route.Method] = true
		if entry.route.Method == "GET" {
			allowed["HEAD"] = true
			if r.Method == "HEAD" {
				headFallback = &entry.route
			}
		}
		if entry.route.Method == r.Method {
			selected = &entry.route
		}
	}
	if !found {
		mockErrorResponse(w, r, http.StatusNotFound)
		return
	}
	if selected == nil {
		selected = headFallback
	}
	if selected == nil {
		methods := make([]string, 0, len(allowed))
		for method := range allowed {
			methods = append(methods, method)
		}
		sort.Strings(methods)
		w.Header().Set("Allow", strings.Join(methods, ", "))
		mockErrorResponse(w, r, http.StatusMethodNotAllowed)
		return
	}
	// Conditional expectations win over the default: try the enabled
	// non-default ones in order first, then fall back to the Default
	// expectation (its conditions must still hold). No match at all is 404.
	var exp, fallback *MockExpectation
	for i := range selected.Expectations {
		candidate := &selected.Expectations[i]
		if !candidate.Enabled {
			continue
		}
		if candidate.Default {
			if fallback == nil {
				fallback = candidate
			}
			continue
		}
		if mockExpectationMatches(candidate, r) {
			exp = candidate
			break
		}
	}
	if exp == nil && fallback != nil && mockExpectationMatches(fallback, r) {
		exp = fallback
	}
	if exp == nil {
		mockErrorResponse(w, r, http.StatusNotFound)
		return
	}
	if r.Context().Err() != nil {
		return
	}
	if exp.DelayMs > 0 {
		timer := time.NewTimer(time.Duration(exp.DelayMs) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-r.Context().Done():
			return
		}
	}
	if r.Context().Err() != nil {
		return
	}
	for _, header := range exp.Headers {
		if header.Enabled && !mockReservedHeader(header.Key) {
			w.Header().Add(header.Key, header.Value)
		}
	}
	contentType := exp.ContentType
	if contentType == "" {
		contentType = "application/json; charset=utf-8"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(exp.StatusCode)
	if r.Method != "HEAD" && exp.StatusCode != 204 && exp.StatusCode != 304 {
		_, _ = io.WriteString(w, exp.Body)
	}
}

func mockJSONEnd(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
}

// GenerateExample is a bounded example generator, not a full JSON Schema
// validator. Priority: example, default, first enum value, $ref, then type.
// Constraints/formats/composition keywords are not evaluated. It never performs
// network or filesystem I/O, and does not use the importer example generator.
func (s *MockService) GenerateExample(schemaJSON string) (string, error) {
	if len(schemaJSON) > mockMaxBody {
		return "", errors.New("mock schema: input exceeds 1 MiB")
	}
	if !utf8.ValidString(schemaJSON) {
		return "", errors.New("mock schema: input must be valid UTF-8")
	}
	dec := json.NewDecoder(strings.NewReader(schemaJSON))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return "", fmt.Errorf("mock schema: invalid JSON: %w", err)
	}
	if err := mockJSONEnd(dec); err != nil {
		return "", fmt.Errorf("mock schema: %w", err)
	}
	if _, ok := root.(map[string]any); !ok {
		return "", errors.New("mock schema: root must be a schema object")
	}
	nodes := 0
	if err := mockCheckJSON(root, 0, &nodes); err != nil {
		return "", err
	}
	generator := mockExampleGenerator{root: root, activeRefs: make(map[string]bool), budget: mockMaxBody}
	value, err := generator.generate(root, 0)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("mock schema: encode example: %w", err)
	}
	if len(data) > mockMaxBody {
		return "", errors.New("mock schema: example exceeds 1 MiB")
	}
	return string(data), nil
}

// This preflight also bounds nested literal examples/defaults, not just schemas.
func mockCheckJSON(value any, depth int, nodes *int) error {
	(*nodes)++
	if depth > 64 || *nodes > mockSchemaNodes {
		return errors.New("mock schema: JSON depth/node limit exceeded (64/10000)")
	}
	switch v := value.(type) {
	case map[string]any:
		for _, child := range v {
			if err := mockCheckJSON(child, depth+1, nodes); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range v {
			if err := mockCheckJSON(child, depth+1, nodes); err != nil {
				return err
			}
		}
	}
	return nil
}

type mockExampleGenerator struct {
	root       any
	activeRefs map[string]bool
	nodes      int
	budget     int
}

func (g *mockExampleGenerator) charge(value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("mock schema: invalid example: %w", err)
	}
	g.budget -= len(data)
	if g.budget < 0 {
		return errors.New("mock schema: example exceeds 1 MiB")
	}
	return nil
}

func (g *mockExampleGenerator) generate(raw any, depth int) (any, error) {
	g.nodes++
	if depth > mockSchemaDepth || g.nodes > mockSchemaNodes {
		return nil, errors.New("mock schema: generation depth/node limit exceeded (32/10000)")
	}
	schema, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("mock schema: each schema must be an object")
	}
	// Reject nonlocal references even if an example would otherwise mask them.
	if ref, exists := schema["$ref"]; exists {
		text, ok := ref.(string)
		if !ok || text != "#" && !strings.HasPrefix(text, "#/") {
			return nil, errors.New("mock schema: $ref must be a local JSON pointer (# or #/...)")
		}
	}
	for _, key := range []string{"example", "default"} {
		if value, exists := schema[key]; exists {
			return value, g.charge(value)
		}
	}
	if rawEnum, exists := schema["enum"]; exists {
		values, ok := rawEnum.([]any)
		if !ok || len(values) == 0 {
			return nil, errors.New("mock schema: enum must be a nonempty array")
		}
		return values[0], g.charge(values[0])
	}
	if rawRef, exists := schema["$ref"]; exists {
		ref := rawRef.(string)
		target, canonical, err := g.resolve(ref)
		if err != nil {
			return nil, err
		}
		if g.activeRefs[canonical] {
			return nil, fmt.Errorf("mock schema: cyclic $ref %q", ref)
		}
		g.activeRefs[canonical] = true
		defer delete(g.activeRefs, canonical)
		return g.generate(target, depth+1)
	}
	kind, exists := schema["type"]
	if !exists {
		switch {
		case schema["properties"] != nil:
			kind = "object"
		case schema["items"] != nil:
			kind = "array"
		default:
			return nil, errors.New("mock schema: missing type, example/default/enum or $ref")
		}
	}
	var value any
	switch kind {
	case "object":
		properties := map[string]any{}
		if rawProps, exists := schema["properties"]; exists {
			var ok bool
			properties, ok = rawProps.(map[string]any)
			if !ok {
				return nil, errors.New("mock schema: properties must be an object")
			}
		}
		value := make(map[string]any, len(properties))
		keys := make([]string, 0, len(properties))
		for key := range properties {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		g.budget -= 2
		for _, key := range keys {
			if err := g.charge(key); err != nil {
				return nil, err
			}
			g.budget-- // colon
			if len(value) > 0 {
				g.budget--
			} // comma
			child, err := g.generate(properties[key], depth+1)
			if err != nil {
				return nil, fmt.Errorf("mock schema: property %q: %w", key, err)
			}
			value[key] = child
		}
		if g.budget < 0 {
			return nil, errors.New("mock schema: example exceeds 1 MiB")
		}
		return value, nil
	case "array":
		g.budget -= 2
		if g.budget < 0 {
			return nil, errors.New("mock schema: example exceeds 1 MiB")
		}
		items, exists := schema["items"]
		if !exists {
			return []any{}, nil
		}
		child, err := g.generate(items, depth+1)
		if err != nil {
			return nil, fmt.Errorf("mock schema: items: %w", err)
		}
		return []any{child}, nil
	case "string":
		value = "string"
	case "number":
		value = json.Number("0")
	case "integer":
		value = json.Number("0")
	case "boolean":
		value = false
	case "null":
		value = nil
	default:
		return nil, fmt.Errorf("mock schema: unsupported type %v", kind)
	}
	return value, g.charge(value)
}

func (g *mockExampleGenerator) resolve(ref string) (any, string, error) {
	pointer, err := url.PathUnescape(strings.TrimPrefix(ref, "#"))
	if err != nil {
		return nil, "", fmt.Errorf("mock schema: invalid $ref escape: %w", err)
	}
	if pointer == "" {
		return g.root, "", nil
	}
	if !strings.HasPrefix(pointer, "/") {
		return nil, "", errors.New("mock schema: invalid JSON pointer")
	}
	value := g.root
	for _, encoded := range strings.Split(pointer[1:], "/") {
		var token strings.Builder
		for i := 0; i < len(encoded); i++ {
			if encoded[i] != '~' {
				token.WriteByte(encoded[i])
				continue
			}
			if i+1 >= len(encoded) || encoded[i+1] != '0' && encoded[i+1] != '1' {
				return nil, "", errors.New("mock schema: invalid JSON pointer ~ escape")
			}
			i++
			if encoded[i] == '0' {
				token.WriteByte('~')
			} else {
				token.WriteByte('/')
			}
		}
		key := token.String()
		switch node := value.(type) {
		case map[string]any:
			var found bool
			value, found = node[key]
			if !found {
				return nil, "", fmt.Errorf("mock schema: unresolved $ref %q", ref)
			}
		case []any:
			if key == "" || len(key) > 1 && key[0] == '0' {
				return nil, "", fmt.Errorf("mock schema: invalid array pointer %q", ref)
			}
			for _, c := range key {
				if c < '0' || c > '9' {
					return nil, "", fmt.Errorf("mock schema: invalid array pointer %q", ref)
				}
			}
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(node) {
				return nil, "", fmt.Errorf("mock schema: array pointer out of bounds %q", ref)
			}
			value = node[index]
		default:
			return nil, "", fmt.Errorf("mock schema: $ref traverses a non-container %q", ref)
		}
	}
	return value, pointer, nil
}

// Validate the on-disk envelope separately: encoding/json otherwise accepts
// duplicate keys and null scalar values by silently retaining zero values.
func mockCheckConfigJSON(data []byte) error {
	if !utf8.Valid(data) {
		return errors.New("JSON must be valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 8 {
			return errors.New("configuration JSON nesting is too deep")
		}
		token, err := dec.Token()
		if err != nil {
			return err
		}
		if token == nil {
			return errors.New("null configuration values are not allowed; use empty arrays")
		}
		delim, container := token.(json.Delim)
		if !container {
			return nil
		}
		switch delim {
		case '{':
			keys := make(map[string]bool)
			for dec.More() {
				keyToken, err := dec.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return errors.New("JSON object key must be a string")
				}
				if keys[key] {
					return fmt.Errorf("duplicate JSON key %q", key)
				}
				keys[key] = true
				if err := walk(depth + 1); err != nil {
					return err
				}
			}
		case '[':
			for dec.More() {
				if err := walk(depth + 1); err != nil {
					return err
				}
			}
		default:
			return errors.New("unexpected JSON delimiter")
		}
		_, err = dec.Token()
		return err
	}
	if err := walk(0); err != nil {
		return err
	}
	if err := mockJSONEnd(dec); err != nil {
		return err
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	if envelope["port"] == nil || envelope["routes"] == nil {
		return errors.New("configuration requires port and routes")
	}
	return nil
}
