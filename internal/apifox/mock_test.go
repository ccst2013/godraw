package apifox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Compile-time check of the binding-facing API, independent of Service.
var _ interface {
	GetConfig() MockConfig
	SaveConfig(MockConfig) error
	Start(int) (MockStatus, error)
	Stop() error
	Status() MockStatus
	GenerateExample(string) (string, error)
} = (*MockService)(nil)
var _ func(string) (*MockService, error) = NewMockService

func mockTestService(t *testing.T) *MockService {
	t.Helper()
	s, err := NewMockService(filepath.Join(t.TempDir(), "mock.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Stop(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func mockTestRoute(method, path, body string) MockRoute {
	return MockRoute{ID: method + path, Name: path, Enabled: true, Method: method, Path: path, StatusCode: 200, ContentType: "text/plain; charset=utf-8", Body: body, Headers: []KV{}}
}

func mockTestSave(t *testing.T, s *MockService, routes ...MockRoute) {
	t.Helper()
	if err := s.SaveConfig(MockConfig{Routes: routes}); err != nil {
		t.Fatal(err)
	}
}

func mockTestRecord(s *MockService, method, path, host string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1"+path, nil)
	r.Host = host
	r.Header.Set("Origin", "https://untrusted.invalid")
	w := httptest.NewRecorder()
	s.serveHTTP(w, r)
	return w
}

func mockTestClient(t *testing.T) *http.Client {
	t.Helper()
	transport := &http.Transport{Proxy: nil}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport, Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func mockTestGet(t *testing.T, client *http.Client, url string) (int, string, http.Header) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body), resp.Header
}

func mockTestWait(t *testing.T, predicate func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !predicate() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for request to enter handler")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestMockLifecycleLoopback(t *testing.T) {
	s := mockTestService(t)
	if s.Status().Running || s.Status().URL != "" {
		t.Fatal("constructor started server")
	}
	if s.GetConfig().Port != 0 || s.GetConfig().Routes == nil || len(s.GetConfig().Routes) != 0 {
		t.Fatal("wrong default config")
	}
	if _, err := os.Stat(s.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("constructor created file: %v", err)
	}
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	for _, port := range []int{-1, 65536} {
		status, err := s.Start(port)
		if err == nil || status.Running || status.LastError == "" {
			t.Fatalf("invalid port %d: %+v %v", port, status, err)
		}
	}
	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	port := occupied.Addr().(*net.TCPAddr).Port
	if status, err := s.Start(port); err == nil || status.Running || status.LastError == "" {
		t.Fatalf("occupied port: %+v %v", status, err)
	}
	mockTestSave(t, s, mockTestRoute("GET", "/", "alive"))
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Running || status.Port <= 0 || status.URL != fmt.Sprintf("http://127.0.0.1:%d", status.Port) || status.Requests != 0 || status.LastError != "" {
		t.Fatalf("bad start: %+v", status)
	}
	for _, retryPort := range []int{0, port, -1} {
		retry, err := s.Start(retryPort)
		if err == nil || !retry.Running || retry.Port != status.Port || retry.URL != status.URL {
			t.Fatalf("repeated Start changed listener: %+v %v", retry, err)
		}
	}
	client := mockTestClient(t)
	if code, body, _ := mockTestGet(t, client, status.URL+"/"); code != 200 || body != "alive" {
		t.Fatalf("%d %q", code, body)
	}
	if s.Status().Requests != 1 {
		t.Fatal("request counter")
	}
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if stopped := s.Status(); stopped.Running || stopped.URL != "" || stopped.Requests != 1 {
		t.Fatalf("bad stop: %+v", stopped)
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", status.Port))
	if err != nil {
		t.Fatalf("Stop did not release listener: %v", err)
	}
	listener.Close()
	if next, err := s.Start(status.Port); err != nil || !next.Running || next.Requests != 0 {
		t.Fatalf("restart: %+v %v", next, err)
	}
}

func TestMockRoutingHeadersAndBodies(t *testing.T) {
	s := mockTestService(t)
	static := mockTestRoute("GET", "/users/me", "static")
	static.Headers = []KV{{Enabled: true, Key: "X-Test", Value: "one"}, {Enabled: true, Key: "X-Test", Value: "two"}, {Enabled: false, Key: "X-Off", Value: "hidden"}}
	post := mockTestRoute("POST", "/users/{user}", "created")
	post.StatusCode = 201
	head := mockTestRoute("HEAD", "/head", "must not send")
	head.StatusCode = 202
	noContent := mockTestRoute("GET", "/empty", "must not send")
	noContent.StatusCode = 204
	notModified := mockTestRoute("GET", "/cached", "must not send")
	notModified.StatusCode = 304
	html := mockTestRoute("GET", "/html", `<script>alert(1)</script>`)
	html.ContentType = "text/html"
	disabled := mockTestRoute("GET", "/disabled", "disabled")
	disabled.Enabled = false
	mockTestSave(t, s,
		mockTestRoute("GET", "/users/{id}", "parameter"), static, post,
		mockTestRoute("GET", "/", "root"), mockTestRoute("GET", "/head", "get"), head,
		noContent, notModified, html, disabled, mockTestRoute("GET", "/slash/", "trailing"),
		mockTestRoute("OPTIONS", "/options", "explicit"), mockTestRoute("GET", "/中文", "unicode"),
	)
	cases := []struct {
		method, path string
		code         int
		body, allow  string
	}{
		{"GET", "/users/me", 200, "static", ""},
		{"GET", "/users/%6de?q=1", 200, "static", ""},
		{"GET", "/users/42", 200, "parameter", ""},
		{"GET", "/users/42/more", 404, "Not Found\n", ""},
		{"GET", "/users/", 404, "Not Found\n", ""},
		{"GET", "/users/a%2fb", 404, "Not Found\n", ""},
		{"GET", "/users/%2e%2e", 404, "Not Found\n", ""},
		{"GET", "/users/%00", 404, "Not Found\n", ""},
		{"GET", "/users/a%5cb", 404, "Not Found\n", ""},
		{"GET", "/users//42", 404, "Not Found\n", ""},
		{"POST", "/users/42", 201, "created", ""},
		{"POST", "/users/me", 405, "Method Not Allowed\n", "GET, HEAD"},
		{"DELETE", "/users/42", 405, "Method Not Allowed\n", "GET, HEAD, POST"},
		{"OPTIONS", "/users/42", 405, "Method Not Allowed\n", "GET, HEAD, POST"},
		{"OPTIONS", "/options", 200, "explicit", ""},
		{"HEAD", "/users/me", 200, "", ""},
		{"HEAD", "/head", 202, "", ""},
		{"HEAD", "/missing", 404, "", ""},
		{"HEAD", "/options", 405, "", "OPTIONS"},
		{"GET", "/empty", 204, "", ""},
		{"GET", "/cached", 304, "", ""},
		{"GET", "/html", 200, html.Body, ""},
		{"GET", "/disabled", 404, "Not Found\n", ""},
		{"GET", "/", 200, "root", ""},
		{"GET", "/slash", 404, "Not Found\n", ""},
		{"GET", "/slash/", 200, "trailing", ""},
		{"GET", "/%E4%B8%AD%E6%96%87", 200, "unicode", ""},
	}
	for _, tc := range cases {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := mockTestRecord(s, tc.method, tc.path, "localhost:12345")
			if w.Code != tc.code || w.Body.String() != tc.body || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("got %d %q Allow=%q", w.Code, w.Body.String(), w.Header().Get("Allow"))
			}
			if w.Header().Get("Content-Security-Policy") != mockCSP || w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("missing safety headers")
			}
			if w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("CORS must not be enabled by default")
			}
		})
	}
	w := mockTestRecord(s, "GET", "/users/me", "127.0.0.1")
	if !reflect.DeepEqual(w.Header().Values("X-Test"), []string{"one", "two"}) || w.Header().Get("X-Off") != "" || w.Header().Get("Content-Type") != static.ContentType {
		t.Fatalf("headers: %v", w.Header())
	}
	if s.Status().Requests != int64(len(cases)+1) {
		t.Fatalf("counter: %+v", s.Status())
	}
}

func TestMockHostProtection(t *testing.T) {
	s := mockTestService(t)
	mockTestSave(t, s, mockTestRoute("GET", "/", "ok"))
	for _, host := range []string{"127.0.0.1", "127.0.0.1:80", "localhost", "LOCALHOST:1234"} {
		if w := mockTestRecord(s, "GET", "/", host); w.Code != 200 {
			t.Errorf("rejected %q", host)
		}
	}
	for _, host := range []string{"", "evil.invalid", "localhost.evil.invalid", "localhost.", "127.0.0.2", "127.1", "2130706433", "0.0.0.0", "[::1]:80", "user@localhost", "127.0.0.1:0", "127.0.0.1:65536", "localhost:", "localhost:abc", "localhost:80:90", "localhost\r\nX-Foo: bar", "[localhost]:80"} {
		w := mockTestRecord(s, "HEAD", "/", host)
		if w.Code != 403 || w.Body.Len() != 0 || w.Header().Get("Content-Security-Policy") != mockCSP {
			t.Errorf("unsafe Host %q: %d %q", host, w.Code, w.Body.String())
		}
	}
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequest("GET", status.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Host = "rebind.invalid"
	response, err := mockTestClient(t).Do(r)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 403 {
		t.Fatal("loopback accepted untrusted Host")
	}
}

func TestMockConfigValidation(t *testing.T) {
	s := mockTestService(t)
	base := MockConfig{Routes: []MockRoute{mockTestRoute("GET", "/ok", "old")}}
	if err := s.SaveConfig(base); err != nil {
		t.Fatal(err)
	}
	// The saved config is normalized (legacy response migrated into a default
	// expectation); compare against that stable snapshot, not the raw input.
	base = s.GetConfig()
	original, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*MockConfig){
		"negative port":           func(c *MockConfig) { c.Port = -1 },
		"large port":              func(c *MockConfig) { c.Port = 65536 },
		"many routes":             func(c *MockConfig) { c.Routes = make([]MockRoute, 201) },
		"method lowercase":        func(c *MockConfig) { c.Routes[0].Method = "get" },
		"method injection":        func(c *MockConfig) { c.Routes[0].Method = "GET\r\n" },
		"method invalid":          func(c *MockConfig) { c.Routes[0].Method = "UNKNOWN" },
		"connect":                 func(c *MockConfig) { c.Routes[0].Method = "CONNECT" },
		"interim status":          func(c *MockConfig) { c.Routes[0].StatusCode = 101 },
		"low expectation status":  func(c *MockConfig) { c.Routes[0].Expectations[0].StatusCode = 199 },
		"high status":             func(c *MockConfig) { c.Routes[0].StatusCode = 600 },
		"negative delay":          func(c *MockConfig) { c.Routes[0].DelayMs = -1 },
		"large delay":             func(c *MockConfig) { c.Routes[0].DelayMs = 10001 },
		"large body":              func(c *MockConfig) { c.Routes[0].Body = strings.Repeat("a", mockMaxBody+1) },
		"invalid utf8":            func(c *MockConfig) { c.Routes[0].Body = "\xff" },
		"content type CRLF":       func(c *MockConfig) { c.Routes[0].ContentType = "text/plain\r\nX-A: b" },
		"content type malformed":  func(c *MockConfig) { c.Routes[0].ContentType = "text/plain; broken" },
		"content type no subtype": func(c *MockConfig) { c.Routes[0].ContentType = "text" },
		"content type wildcard":   func(c *MockConfig) { c.Routes[0].ContentType = "text/*" },
		"duplicate":               func(c *MockConfig) { c.Routes = append(c.Routes, c.Routes[0]) },
		"duplicate template": func(c *MockConfig) {
			c.Routes = []MockRoute{mockTestRoute("GET", "/users/{id}", ""), mockTestRoute("GET", "/users/{name}", "")}
		},
		"ambiguous template": func(c *MockConfig) {
			c.Routes = []MockRoute{mockTestRoute("GET", "/{a}/fixed", ""), mockTestRoute("GET", "/fixed/{b}", "")}
		},
		"ambiguous different methods": func(c *MockConfig) {
			c.Routes = []MockRoute{mockTestRoute("GET", "/{a}/fixed", ""), mockTestRoute("POST", "/fixed/{b}", "")}
		},
		"disabled still validated": func(c *MockConfig) { c.Routes[0].Enabled = false; c.Routes[0].DelayMs = -1 },
		"large config":             func(c *MockConfig) { c.Routes[0].Name = strings.Repeat("x", mockMaxConfig) },
		"encoded config too large": func(c *MockConfig) {
			for i := 0; i < 8; i++ {
				c.Routes = append(c.Routes, mockTestRoute("GET", fmt.Sprintf("/big%d", i), strings.Repeat("x", mockMaxBody)))
			}
		},
	}
	for _, path := range []string{"", "relative", "//host/x", "/a//b", "/a/../b", "/a/.", "/a?x=1", "/a#b", "/a\\b", "/a b", "/a\n", "/a/%2f", "/{id...}", "/{*path}", "/a/*", "/{}", "/{9id}", "/{id}/{id}", "/a{id}", "/{id", "/id}", "/{{id}}", "/" + strings.Repeat("x", 4096)} {
		cases["path "+path] = func(c *MockConfig) { c.Routes[0].Path = path }
	}
	for _, header := range []KV{
		{Key: "", Value: "a"}, {Key: "Bad Header", Value: "a"}, {Key: "X-A:", Value: "a"}, {Key: "X-A\r\n", Value: "a"},
		{Key: "X-A", Value: "a\r\nInjected: yes"}, {Key: "X-A", Value: "a\n"}, {Key: "X-A", Value: "a\x00"}, {Key: "X-A", Value: "\x7f"},
		{Key: "cOnTeNt-SeCuRiTy-PoLiCy", Value: "default-src *"}, {Key: "X-Content-Type-Options", Value: "sniff"},
		{Key: "Content-Length", Value: "1"}, {Key: "Transfer-Encoding", Value: "chunked"}, {Key: "Connection", Value: "X-Content-Type-Options"},
		{Key: "Content-Type", Value: "text/html"},
	} {
		cases["header "+header.Key+header.Value] = func(c *MockConfig) { c.Routes[0].Headers = []KV{header} }
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			config := mockCloneConfig(base)
			mutate(&config)
			if err := s.SaveConfig(config); err == nil {
				t.Fatal("accepted invalid configuration")
			}
			if !reflect.DeepEqual(s.GetConfig(), base) || s.Status().LastError == "" {
				t.Fatal("failed save changed config or lacks error")
			}
			data, err := os.ReadFile(s.path)
			if err != nil || !bytes.Equal(data, original) {
				t.Fatalf("failed save changed file: %v", err)
			}
		})
	}
	// Inclusive limits and valid subset templates.
	valid := MockConfig{Port: 65535, Routes: []MockRoute{
		mockTestRoute("GET", "/{x}/{y}", ""), mockTestRoute("GET", "/fixed/{y}", ""),
		mockTestRoute("GET", "/fixed/value", ""), mockTestRoute("POST", "/fixed/{z}", ""),
	}}
	valid.Routes[0].DelayMs, valid.Routes[0].Body, valid.Routes[0].StatusCode = 10000, strings.Repeat("x", mockMaxBody), 599
	for len(valid.Routes) < 200 {
		valid.Routes = append(valid.Routes, mockTestRoute("GET", fmt.Sprintf("/r%d", len(valid.Routes)), ""))
	}
	if err := s.SaveConfig(valid); err != nil {
		t.Fatal(err)
	}
}

func TestMockPersistenceAndIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "mock.json")
	s, err := NewMockService(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	config := MockConfig{Port: 4321, Routes: []MockRoute{mockTestRoute("GET", "/", "original")}}
	config.Routes[0].Headers = []KV{{Enabled: true, Key: "X-Value", Value: "original"}}
	if err := s.SaveConfig(config); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("permissions: %v %v", info, err)
	}
	config.Routes[0].Body, config.Routes[0].Headers[0].Value = "mutated", "mutated"
	copyConfig := s.GetConfig()
	copyConfig.Routes[0].Body, copyConfig.Routes[0].Headers[0].Value = "copy", "copy"
	if got := s.GetConfig().Routes[0]; got.Body != "original" || got.Headers[0].Value != "original" {
		t.Fatal("config aliasing")
	}
	loaded, err := NewMockService(path)
	if err != nil {
		t.Fatal(err)
	}
	defer loaded.Stop()
	if !reflect.DeepEqual(loaded.GetConfig(), s.GetConfig()) || loaded.Status().Running {
		t.Fatal("reload mismatch/auto-start")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = NewMockService(path); err != nil {
		t.Fatal(err)
	}
	info, _ = os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal("load did not secure permissions")
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || entries[0].Name() != "mock.json" {
		t.Fatalf("temporary file leaked: %v %v", entries, err)
	}
	// No cross-service/Project/global configuration state.
	other := mockTestService(t)
	if len(other.GetConfig().Routes) != 0 {
		t.Fatal("service instances share state")
	}
}

func TestMockBadFilesAndFailedWrite(t *testing.T) {
	if _, err := NewMockService(""); err == nil {
		t.Fatal("empty path")
	}
	for i, text := range []string{"", "null", "[]", "{", `{"port":"bad"}`, `{"port":-1,"routes":[]}`, `{"port":0,"unknown":1}`, `{"port":0,"routes":[]} {}`, `{"routes":[{"method":"GET","path":"/","statusCode":0}]}`, strings.Repeat(" ", mockMaxConfig+1)} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "mock.json")
			if err := os.WriteFile(path, []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := NewMockService(path); err == nil {
				t.Fatal("bad file silently defaulted")
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != text {
				t.Fatal("bad file changed")
			}
		})
	}
	dir := t.TempDir()
	if _, err := NewMockService(dir); err == nil {
		t.Fatal("directory accepted")
	}
	target := filepath.Join(dir, "target.json")
	if err := os.WriteFile(target, []byte(`{"port":0,"routes":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := NewMockService(link); err == nil {
		t.Fatal("symlink accepted")
	}
	s := mockTestService(t)
	mockTestSave(t, s, mockTestRoute("GET", "/", "original"))
	// Make the destination non-regular; this works even when tests run as root.
	if err := os.Rename(s.path, s.path+".backup"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveConfig(MockConfig{Routes: []MockRoute{mockTestRoute("GET", "/", "new")}}); err == nil {
		t.Fatal("failed write accepted")
	}
	if w := mockTestRecord(s, "GET", "/", "localhost"); w.Body.String() != "original" {
		t.Fatal("failed write published new routes")
	}
	if len(s.GetConfig().Routes) != 1 || s.GetConfig().Routes[0].Body != "original" {
		t.Fatal("failed write changed memory")
	}
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := mockAtomicWrite(filepath.Join(blocker, "mock.json"), []byte("{}")); err == nil {
		t.Fatal("invalid parent accepted")
	}
}

func TestMockLiveUpdateAndDelay(t *testing.T) {
	s := mockTestService(t)
	route := mockTestRoute("GET", "/", "old")
	route.DelayMs = 100
	mockTestSave(t, s, route)
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	start := time.Now()
	code, body, _ := mockTestGet(t, client, status.URL+"/")
	if code != 200 || body != "old" || time.Since(start) < 90*time.Millisecond {
		t.Fatal("delay not applied")
	}
	// A request already in flight retains its immutable old route snapshot.
	result := make(chan string, 1)
	go func() {
		resp, err := client.Get(status.URL + "/")
		if err != nil {
			result <- "ERROR: " + err.Error()
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			result <- "ERROR: " + err.Error()
			return
		}
		result <- string(body)
	}()
	mockTestWait(t, func() bool { return s.Status().Requests == 2 })
	route.Body, route.DelayMs, route.StatusCode = "new", 0, 201
	if err := s.SaveConfig(MockConfig{Port: 65535, Routes: []MockRoute{route}}); err != nil {
		t.Fatal(err)
	}
	if got := <-result; got != "old" {
		t.Fatalf("in-flight route mutated: %q", got)
	}
	if code, body, _ := mockTestGet(t, client, status.URL+"/"); code != 201 || body != "new" {
		t.Fatalf("live update: %d %q", code, body)
	}
	if now := s.Status(); now.Port != status.Port || now.URL != status.URL || !now.Running {
		t.Fatal("save moved listener")
	}
	route.Enabled = false
	mockTestSave(t, s, route)
	if code, _, _ := mockTestGet(t, client, status.URL+"/"); code != 404 {
		t.Fatal("disable did not update")
	}
}

func TestMockCancellation(t *testing.T) {
	t.Run("request context", func(t *testing.T) {
		s := mockTestService(t)
		route := mockTestRoute("GET", "/", "never")
		route.DelayMs = 10000
		mockTestSave(t, s, route)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r := httptest.NewRequest("GET", "http://localhost/", nil).WithContext(ctx)
		w := httptest.NewRecorder()
		done := make(chan struct{})
		go func() { s.serveHTTP(w, r); close(done) }()
		mockTestWait(t, func() bool { return s.Status().Requests == 1 })
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("request cancellation ignored")
		}
		if w.Body.Len() != 0 {
			t.Fatal("canceled handler wrote body")
		}
	})
	t.Run("client cancel and stop", func(t *testing.T) {
		s := mockTestService(t)
		route := mockTestRoute("GET", "/", "never")
		route.DelayMs = 10000
		mockTestSave(t, s, route)
		status, err := s.Start(0)
		if err != nil {
			t.Fatal(err)
		}
		client := mockTestClient(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r, _ := http.NewRequestWithContext(ctx, "GET", status.URL+"/", nil)
		result := make(chan error, 1)
		go func() {
			resp, err := client.Do(r)
			if resp != nil {
				resp.Body.Close()
			}
			result <- err
		}()
		mockTestWait(t, func() bool { return s.Status().Requests == 1 })
		cancel()
		select {
		case err := <-result:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("cancel: %v", err)
			}
		case <-time.After(time.Second):
			t.Fatal("client cancellation timed out")
		}
		go func() {
			resp, err := client.Get(status.URL + "/")
			if resp != nil {
				resp.Body.Close()
			}
			result <- err
		}()
		mockTestWait(t, func() bool { return s.Status().Requests == 2 })
		stopped := make(chan error, 1)
		go func() { stopped <- s.Stop() }()
		select {
		case err := <-stopped:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("Stop waited for configured delay")
		}
		select {
		case <-result:
		case <-time.After(time.Second):
			t.Fatal("Stop left client blocked")
		}
	})
}

func TestMockConcurrentSnapshotsAndLifecycle(t *testing.T) {
	s := mockTestService(t)
	mockTestSave(t, s, mockTestRoute("GET", "/", "0"))
	var wg sync.WaitGroup
	for worker := 0; worker < 6; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				switch worker {
				case 0, 1:
					config := MockConfig{Routes: []MockRoute{mockTestRoute("GET", "/", fmt.Sprint(i))}}
					if err := s.SaveConfig(config); err != nil {
						t.Error(err)
					}
				case 2, 3:
					if w := mockTestRecord(s, "GET", "/", "localhost"); w.Code != 200 {
						t.Error(w.Code)
					}
					config := s.GetConfig()
					config.Routes[0].Body = "outside"
					_ = s.Status()
				case 4, 5:
					_, _ = s.Start(0) // another worker can win; repeated Start must fail safely
					if err := s.Stop(); err != nil {
						t.Error(err)
					}
				}
			}
		}(worker)
	}
	wg.Wait()
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	loaded, err := NewMockService(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.GetConfig(), loaded.GetConfig()) {
		t.Fatal("concurrent saves reordered disk and memory")
	}
	if s.GetConfig().Routes[0].Body == "outside" {
		t.Fatal("snapshot leaked")
	}
}

func TestMockGenerateExample(t *testing.T) {
	s := mockTestService(t)
	cases := []struct{ schema, want string }{
		{`{"type":"string"}`, `"string"`},
		{`{"type":"number"}`, `0`}, {`{"type":"integer"}`, `0`},
		{`{"type":"boolean"}`, `false`}, {`{"type":"null"}`, `null`},
		{`{"type":"object"}`, `{}`}, {`{"type":"array"}`, `[]`},
		{`{"type":"array","items":{"type":"integer"}}`, `[0]`},
		{`{"type":"object","properties":{"s":{"type":"string"},"n":{"type":"number"},"i":{"type":"integer"},"b":{"type":"boolean"},"nil":{"type":"null"},"a":{"type":"array","items":{"type":"string"}}}}`, `{"a":["string"],"b":false,"i":0,"n":0,"nil":null,"s":"string"}`},
		{`{"type":"string","example":"example","default":"default","enum":["enum"]}`, `"example"`},
		{`{"example":null,"default":"default"}`, `null`},
		{`{"default":false}`, `false`}, {`{"default":0}`, `0`}, {`{"default":""}`, `""`},
		{`{"default":{"x":[1,"s"]}}`, `{"x":[1,"s"]}`},
		{`{"enum":[null,"s"]}`, `null`}, {`{"enum":[2,1]}`, `2`},
		{`{"example":9007199254740993}`, `9007199254740993`},
		{`{"properties":{"x":{"type":"integer"}}}`, `{"x":0}`},
		{`{"items":{"type":"boolean"}}`, `[false]`},
		{`{"$defs":{"User":{"type":"object","properties":{"id":{"type":"integer","default":7}}}},"$ref":"#/$defs/User"}`, `{"id":7}`},
		{`{"$defs":{"x":{"type":"string","example":"ok"}},"properties":{"a":{"$ref":"#/$defs/x"},"b":{"$ref":"#/$defs/x"}}}`, `{"a":"ok","b":"ok"}`},
		{`{"$defs":{"a/b~c":{"type":"string","default":"escaped"}},"$ref":"#/$defs/a~1b~0c"}`, `"escaped"`},
		{`{"$defs":{"a b":{"type":"string","default":"space"}},"$ref":"#/$defs/a%20b"}`, `"space"`},
		{`{"definitions":[{"type":"integer"}],"$ref":"#/definitions/0"}`, `0`},
		{`{"":{"type":"boolean"},"$ref":"#/"}`, `false`},
	}
	for _, tc := range cases {
		got, err := s.GenerateExample(tc.schema)
		if err != nil || got != tc.want || !json.Valid([]byte(got)) {
			t.Errorf("%s => %q, %v; want %s", tc.schema, got, err, tc.want)
		}
	}
	if _, err := os.Stat(s.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("generator persisted configuration")
	}
}

func TestMockSchemaErrorsAndBounds(t *testing.T) {
	s := mockTestService(t)
	var remoteCalls atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteCalls.Add(1)
		_, _ = io.WriteString(w, `{"type":"string"}`)
	}))
	defer remote.Close()
	cases := []string{
		"", "null", "[]", "true", "{", "{} {}", `{"type":"string"} trailing`, `{}`, `{"type":"unknown"}`, `{"type":["string","null"]}`, `{"type":{}}`,
		`{"type":"object","properties":[]}`, `{"type":"object","properties":{"x":null}}`, `{"type":"array","items":false}`,
		`{"enum":[]}`, `{"enum":"x"}`, `{"$ref":1}`, `{"$ref":"#missing"}`, `{"$ref":"#/$defs/missing"}`,
		`{"$ref":"#"}`, `{"$defs":{"a":{"$ref":"#/$defs/b"},"b":{"$ref":"#/$defs/a"}},"$ref":"#/$defs/a"}`,
		`{"$defs":{"node":{"properties":{"next":{"$ref":"#/$defs/node"}}}},"$ref":"#/$defs/node"}`,
		`{"$ref":"#/bad~2escape"}`, `{"$ref":"#/bad%ZZ"}`, `{"$ref":"#/bad~"}`,
		`{"x":[{}],"$ref":"#/x/01"}`, `{"x":[{}],"$ref":"#/x/-1"}`, `{"x":[{}],"$ref":"#/x/-"}`, `{"x":[{}],"$ref":"#/x/2"}`,
		`{"x":3,"$ref":"#/x/y"}`, `{"x":3,"$ref":"#/x"}`,
		`{"$ref":"relative.json"}`, `{"$ref":"file:///not-read/schema.json"}`,
		fmt.Sprintf(`{"$ref":%q}`, remote.URL+"/schema"), fmt.Sprintf(`{"$ref":%q,"example":1}`, remote.URL+"/schema"),
		strings.Repeat(" ", mockMaxBody+1), "\xff",
		`{"example":` + strings.Repeat("[", 65) + "0" + strings.Repeat("]", 65) + "}",
		`{"example":[` + strings.Repeat("0,", 10000) + "0]}",
	}
	deep := `{"type":"string"}`
	for i := 0; i < 40; i++ {
		deep = `{"type":"array","items":` + deep + `}`
	}
	cases = append(cases, deep)
	// An acyclic ref chain must also stop at the generation depth limit.
	defs := map[string]any{}
	for i := 0; i < 40; i++ {
		defs[fmt.Sprint(i)] = map[string]any{"$ref": fmt.Sprintf("#/$defs/%d", i+1)}
	}
	defs["40"] = map[string]any{"type": "string"}
	chain, _ := json.Marshal(map[string]any{"$defs": defs, "$ref": "#/$defs/0"})
	cases = append(cases, string(chain))
	// A small DAG can produce exponential output; the node/output budgets stop it.
	defs = map[string]any{"0": map[string]any{"type": "string"}}
	for i := 1; i < 16; i++ {
		ref := map[string]any{"$ref": fmt.Sprintf("#/$defs/%d", i-1)}
		defs[fmt.Sprint(i)] = map[string]any{"properties": map[string]any{"a": ref, "b": ref}}
	}
	expansion, _ := json.Marshal(map[string]any{"$defs": defs, "$ref": "#/$defs/15"})
	cases = append(cases, string(expansion))
	// Repeated large examples exceed output size even though input fits.
	large, _ := json.Marshal(map[string]any{"$defs": map[string]any{"x": map[string]any{"example": strings.Repeat("x", 600000)}}, "properties": map[string]any{"a": map[string]any{"$ref": "#/$defs/x"}, "b": map[string]any{"$ref": "#/$defs/x"}}})
	cases = append(cases, string(large))
	for i, schema := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			got, err := s.GenerateExample(schema)
			if err == nil || got != "" || !strings.Contains(err.Error(), "mock schema:") {
				t.Fatalf("invalid schema accepted: output length %d, err %v", len(got), err)
			}
		})
	}
	if remoteCalls.Load() != 0 {
		t.Fatal("generator fetched a remote schema")
	}
}

func TestMockJSONContract(t *testing.T) {
	assertKeys := func(value any, want []string) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var object map[string]json.RawMessage
		if err := json.Unmarshal(data, &object); err != nil {
			t.Fatal(err)
		}
		if len(object) != len(want) {
			t.Fatalf("JSON contract: %s", data)
		}
		for _, key := range want {
			if _, ok := object[key]; !ok {
				t.Errorf("missing JSON key %q in %s", key, data)
			}
		}
	}
	assertKeys(MockConfig{}, []string{"port", "routes"})
	assertKeys(MockRoute{}, []string{"id", "name", "enabled", "method", "path", "statusCode", "contentType", "body", "headers", "delayMs"})
	assertKeys(MockStatus{}, []string{"running", "url", "port", "requests", "lastError"})
}

func TestMockStrictFileJSON(t *testing.T) {
	for _, text := range []string{
		`{}`, `{"port":0}`, `{"routes":[]}`, `{"port":null,"routes":[]}`,
		`{"port":0,"routes":null}`, `{"port":0,"port":1,"routes":[]}`,
		`{"port":0,"routes":[{"method":"GET","path":"/","statusCode":200,"enabled":null}]}`,
		`{"port":0,"routes":[{"method":"GET","path":"/","statusCode":200,"headers":[{"key":"X-A","value":"x","key":"X-B"}]}]}`,
		"{\"port\":0,\"routes\":[],\"bad\":\"\xff\"}",
	} {
		path := filepath.Join(t.TempDir(), "mock.json")
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewMockService(path); err == nil {
			t.Errorf("accepted malformed file %s", text)
		}
	}
}

func TestMockExactSizeBoundaries(t *testing.T) {
	s := mockTestService(t)
	config := MockConfig{Routes: []MockRoute{mockTestRoute("GET", "/", "")}}
	config.Routes[0].Name = ""
	_, _, base, err := mockPrepareConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	config.Routes[0].Name = strings.Repeat("x", mockMaxConfig-len(base))
	if err := s.SaveConfig(config); err != nil {
		t.Fatal("exactly 8 MiB rejected:", err)
	}
	info, err := os.Stat(s.path)
	if err != nil || info.Size() != mockMaxConfig {
		t.Fatalf("size: %v %v", info, err)
	}
	if _, err := NewMockService(s.path); err != nil {
		t.Fatal("exact size reload:", err)
	}
	config.Routes[0].Name += "x"
	if err := s.SaveConfig(config); err == nil {
		t.Fatal("8 MiB + 1 accepted")
	}
	// The reference is used twice: the generated object is exactly 1 MiB.
	for _, extra := range []int{0, 1} {
		schema, err := json.Marshal(map[string]any{
			"$defs":      map[string]any{"x": map[string]any{"example": strings.Repeat("x", (mockMaxBody-24)/2+extra)}},
			"properties": map[string]any{"a": map[string]any{"$ref": "#/$defs/x"}, "b": map[string]any{"$ref": "#/$defs/x"}, "c": map[string]any{"example": "ab"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.GenerateExample(string(schema))
		if extra == 0 && (err != nil || len(got) != mockMaxBody) {
			t.Fatalf("exact output size: %d %v", len(got), err)
		}
		if extra == 1 && err == nil {
			t.Fatal("oversized output accepted")
		}
	}
}

func TestMockWireBodySuppression(t *testing.T) {
	s := mockTestService(t)
	var routes []MockRoute
	for _, code := range []int{200, 204, 304} {
		route := mockTestRoute("GET", fmt.Sprintf("/%d", code), "payload")
		route.StatusCode, route.ContentType = code, ""
		routes = append(routes, route)
	}
	mockTestSave(t, s, routes...)
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	for _, tc := range []struct {
		method, path string
		code         int
	}{{"HEAD", "/200", 200}, {"GET", "/204", 204}, {"GET", "/304", 304}} {
		req, err := http.NewRequest(tc.method, status.URL+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || len(body) != 0 || response.StatusCode != tc.code {
			t.Fatalf("%s %s: status %d body %q err %v", tc.method, tc.path, response.StatusCode, body, err)
		}
		if response.Header.Get("Content-Security-Policy") != mockCSP || response.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("wire safety headers missing")
		}
	}
}
