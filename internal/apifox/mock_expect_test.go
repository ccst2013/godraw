package apifox

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// mockExpectRoute builds an enabled GET route whose response lives entirely in
// expectations; the legacy route-level response fields stay zero.
func mockExpectRoute(path string, exps ...MockExpectation) MockRoute {
	return MockRoute{ID: "exp" + path, Name: path, Enabled: true, Method: "GET", Path: path, Expectations: exps}
}

func mockExpect(name string, conds []MockCondition, status int, body string) MockExpectation {
	return MockExpectation{
		ID: name, Name: name, Enabled: true, Conditions: conds,
		StatusCode: status, ContentType: "text/plain; charset=utf-8", Body: body,
	}
}

// mockFallback is the route's Default expectation: an unconditional safety
// net that answers when no conditional expectation matches.
func mockFallback(name string, status int, body string) MockExpectation {
	exp := mockExpect(name, nil, status, body)
	exp.Default = true
	return exp
}

func mockCond(source, name, op, value string) MockCondition {
	return MockCondition{ID: source + "-" + name + "-" + op, Source: source, Name: name, Op: op, Value: value}
}

func mockExpectRequest(t *testing.T, client *http.Client, url string, mutate func(*http.Request)) (int, string) {
	t.Helper()
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(req)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

func TestMockExpectationQueryMatching(t *testing.T) {
	s := mockTestService(t)
	mockTestSave(t, s, mockExpectRoute("/q",
		mockExpect("one", []MockCondition{mockCond("query", "id", "eq", "1")}, 200, "one"),
		mockExpect("two", []MockCondition{mockCond("query", "id", "eq", "2")}, 201, "two"),
		mockFallback("default", 200, "default"),
	))
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	for _, tc := range []struct {
		query string
		code  int
		body  string
	}{
		{"?id=1", 200, "one"},
		{"?id=2", 201, "two"},
		{"?id=3", 200, "default"},
		{"", 200, "default"},
	} {
		code, body := mockExpectRequest(t, client, status.URL+"/q"+tc.query, nil)
		if code != tc.code || body != tc.body {
			t.Fatalf("query %q: got %d %q, want %d %q", tc.query, code, body, tc.code, tc.body)
		}
	}
}

func TestMockExpectationHeaderAndCookieMatching(t *testing.T) {
	s := mockTestService(t)
	mockTestSave(t, s,
		mockExpectRoute("/h",
			mockExpect("vip", []MockCondition{mockCond("header", "X-Kind", "eq", "vip")}, 200, "vip"),
			mockFallback("plain", 200, "plain"),
		),
		mockExpectRoute("/c",
			mockExpect("session", []MockCondition{mockCond("cookie", "session", "eq", "abc")}, 200, "cookie"),
			mockFallback("none", 200, "none"),
		),
	)
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	code, body := mockExpectRequest(t, client, status.URL+"/h", func(r *http.Request) { r.Header.Set("X-Kind", "vip") })
	if code != 200 || body != "vip" {
		t.Fatalf("header vip: %d %q", code, body)
	}
	code, body = mockExpectRequest(t, client, status.URL+"/h", func(r *http.Request) { r.Header.Set("X-Kind", "other") })
	if code != 200 || body != "plain" {
		t.Fatalf("header other: %d %q", code, body)
	}
	code, body = mockExpectRequest(t, client, status.URL+"/h", nil)
	if code != 200 || body != "plain" {
		t.Fatalf("header missing: %d %q", code, body)
	}
	code, body = mockExpectRequest(t, client, status.URL+"/c", func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "session", Value: "abc"}) })
	if code != 200 || body != "cookie" {
		t.Fatalf("cookie abc: %d %q", code, body)
	}
	code, body = mockExpectRequest(t, client, status.URL+"/c", func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "session", Value: "xyz"}) })
	if code != 200 || body != "none" {
		t.Fatalf("cookie xyz: %d %q", code, body)
	}
	code, body = mockExpectRequest(t, client, status.URL+"/c", nil)
	if code != 200 || body != "none" {
		t.Fatalf("cookie missing: %d %q", code, body)
	}
}

func TestMockExpectationOrderAndDisabled(t *testing.T) {
	s := mockTestService(t)
	disabled := mockExpect("disabled", []MockCondition{mockCond("query", "x", "eq", "1")}, 200, "disabled")
	disabled.Enabled = false
	mockTestSave(t, s,
		mockExpectRoute("/o",
			mockExpect("first", []MockCondition{mockCond("query", "x", "eq", "1")}, 200, "first"),
			mockExpect("second", []MockCondition{mockCond("query", "x", "eq", "1")}, 200, "second"),
			mockFallback("default", 200, "default"),
		),
		mockExpectRoute("/d",
			disabled,
			mockExpect("enabled", []MockCondition{mockCond("query", "x", "eq", "1")}, 200, "enabled"),
		),
	)
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	// Both first and second match; registration order wins.
	if code, body := mockExpectRequest(t, client, status.URL+"/o?x=1", nil); code != 200 || body != "first" {
		t.Fatalf("order: %d %q", code, body)
	}
	// A disabled matching expectation is skipped.
	if code, body := mockExpectRequest(t, client, status.URL+"/d?x=1", nil); code != 200 || body != "enabled" {
		t.Fatalf("disabled: %d %q", code, body)
	}
}

func TestMockExpectationNoMatchIs404(t *testing.T) {
	s := mockTestService(t)
	mockTestSave(t, s, mockExpectRoute("/n",
		mockExpect("hit", []MockCondition{mockCond("query", "x", "eq", "1")}, 200, "hit"),
	))
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	for _, query := range []string{"?x=2", ""} {
		code, body := mockExpectRequest(t, client, status.URL+"/n"+query, nil)
		if code != http.StatusNotFound || body != "Not Found\n" {
			t.Fatalf("no match %q: %d %q", query, code, body)
		}
	}
}

func TestMockExpectationOperators(t *testing.T) {
	s := mockTestService(t)
	ops := []struct{ path, op, value string }{
		{"/gt", "gt", "10"}, {"/gte", "gte", "10"}, {"/lt", "lt", "10"}, {"/lte", "lte", "10"},
		{"/contains", "contains", "ell"}, {"/notcontains", "notcontains", "ell"}, {"/ne", "ne", "hello"},
	}
	var routes []MockRoute
	for _, o := range ops {
		routes = append(routes, mockExpectRoute(o.path,
			mockExpect(o.path+"-hit", []MockCondition{mockCond("query", "v", o.op, o.value)}, 200, "hit"),
			mockFallback(o.path+"-default", 200, "fallback"),
		))
	}
	mockTestSave(t, s, routes...)
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	queries := []struct{ path, query, want string }{
		{"/gt", "?v=11", "hit"}, {"/gt", "?v=10", "fallback"}, {"/gt", "?v=abc", "fallback"}, {"/gt", "", "fallback"},
		{"/gte", "?v=10", "hit"}, {"/gte", "?v=9", "fallback"},
		{"/lt", "?v=9", "hit"}, {"/lt", "?v=10", "fallback"},
		{"/lte", "?v=10", "hit"}, {"/lte", "?v=11", "fallback"},
		{"/contains", "?v=hello", "hit"}, {"/contains", "?v=world", "fallback"},
		{"/notcontains", "?v=world", "hit"}, {"/notcontains", "?v=hello", "fallback"},
		{"/ne", "?v=world", "hit"}, {"/ne", "?v=hello", "fallback"}, {"/ne", "", "hit"},
	}
	for _, tc := range queries {
		code, body := mockExpectRequest(t, client, status.URL+tc.path+tc.query, nil)
		if code != 200 || body != tc.want {
			t.Fatalf("%s%s: got %d %q, want %q", tc.path, tc.query, code, body, tc.want)
		}
	}
}

func TestMockExpectationMultipleConditionsAnd(t *testing.T) {
	s := mockTestService(t)
	mockTestSave(t, s, mockExpectRoute("/and",
		mockExpect("both", []MockCondition{
			mockCond("query", "a", "eq", "1"),
			mockCond("header", "X-B", "eq", "2"),
		}, 200, "both"),
		mockFallback("default", 200, "default"),
	))
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	code, body := mockExpectRequest(t, client, status.URL+"/and?a=1", func(r *http.Request) { r.Header.Set("X-B", "2") })
	if code != 200 || body != "both" {
		t.Fatalf("both: %d %q", code, body)
	}
	// Only one condition holds: the conjunction fails and the default answers.
	code, body = mockExpectRequest(t, client, status.URL+"/and?a=1", func(r *http.Request) { r.Header.Set("X-B", "9") })
	if code != 200 || body != "default" {
		t.Fatalf("partial: %d %q", code, body)
	}
}

func TestMockExpectationLegacyMigration(t *testing.T) {
	s := mockTestService(t)
	legacy := MockRoute{
		ID: "legacy", Name: "legacy", Enabled: true, Method: "GET", Path: "/legacy",
		StatusCode: 0, ContentType: "text/plain; charset=utf-8", Body: "legacy-body",
		Headers: []KV{{Enabled: true, Key: "X-Legacy", Value: "yes"}},
	}
	mockTestSave(t, s, legacy)
	got := s.GetConfig().Routes[0]
	if len(got.Expectations) != 1 {
		t.Fatalf("migration produced %d expectations", len(got.Expectations))
	}
	exp := got.Expectations[0]
	if exp.StatusCode != 200 || exp.Body != "legacy-body" || exp.ContentType != legacy.ContentType || !exp.Enabled || !exp.Default {
		t.Fatalf("migrated expectation: %+v", exp)
	}
	if exp.ID == "" || len(exp.Headers) != 1 || exp.Headers[0].Key != "X-Legacy" {
		t.Fatalf("migrated expectation id/headers: %+v", exp)
	}
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	req, _ := http.NewRequest("GET", status.URL+"/legacy", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "legacy-body" || resp.Header.Get("X-Legacy") != "yes" {
		t.Fatalf("legacy serve: %d %q %q", resp.StatusCode, body, resp.Header.Get("X-Legacy"))
	}
	// An existing expectation is never overwritten by legacy fields.
	route := mockExpectRoute("/keep", mockExpect("kept", nil, 202, "kept-body"))
	route.Body = "ignored-legacy"
	route.StatusCode = 500
	mockTestSave(t, s, route)
	kept := s.GetConfig().Routes[0]
	if len(kept.Expectations) != 1 || kept.Expectations[0].Body != "kept-body" || kept.Expectations[0].StatusCode != 202 {
		t.Fatalf("existing expectation clobbered: %+v", kept.Expectations)
	}
}

func TestMockExpectationResponseFields(t *testing.T) {
	s := mockTestService(t)
	exp := mockExpect("rich", nil, 201, `{"ok":true}`)
	exp.ContentType = "application/json"
	exp.Headers = []KV{{Enabled: true, Key: "X-Exp", Value: "yes"}, {Enabled: false, Key: "X-Off", Value: "no"}}
	exp.DelayMs = 60
	mockTestSave(t, s, mockExpectRoute("/rich", exp))
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	start := time.Now()
	req, _ := http.NewRequest("GET", status.URL+"/rich", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 201 || string(body) != `{"ok":true}` || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("response: %d %q %q", resp.StatusCode, body, resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("X-Exp") != "yes" || resp.Header.Get("X-Off") != "" {
		t.Fatalf("headers: %v", resp.Header)
	}
	if time.Since(start) < 50*time.Millisecond {
		t.Fatal("expectation delay not applied")
	}
}

func TestMockExpectationValidation(t *testing.T) {
	s := mockTestService(t)
	base := MockConfig{Routes: []MockRoute{mockExpectRoute("/ok", mockExpect("valid", nil, 200, "ok"))}}
	if err := s.SaveConfig(base); err != nil {
		t.Fatal(err)
	}
	base = s.GetConfig()
	cases := map[string]func(*MockConfig){
		"expectation low status":  func(c *MockConfig) { c.Routes[0].Expectations[0].StatusCode = 199 },
		"expectation high status": func(c *MockConfig) { c.Routes[0].Expectations[0].StatusCode = 600 },
		"expectation delay":       func(c *MockConfig) { c.Routes[0].Expectations[0].DelayMs = mockMaxDelay + 1 },
		"expectation body":        func(c *MockConfig) { c.Routes[0].Expectations[0].Body = strings.Repeat("x", mockMaxBody+1) },
		"expectation utf8":        func(c *MockConfig) { c.Routes[0].Expectations[0].Body = "\xff" },
		"expectation contentType": func(c *MockConfig) { c.Routes[0].Expectations[0].ContentType = "text/*" },
		"expectation header": func(c *MockConfig) {
			c.Routes[0].Expectations[0].Headers = []KV{{Enabled: true, Key: "Content-Type", Value: "text/html"}}
		},
		"condition source": func(c *MockConfig) {
			c.Routes[0].Expectations[0].Conditions = []MockCondition{{ID: "c", Source: "body", Name: "x", Op: "eq", Value: "1"}}
		},
		"condition op": func(c *MockConfig) {
			c.Routes[0].Expectations[0].Conditions = []MockCondition{{ID: "c", Source: "query", Name: "x", Op: "regex", Value: "1"}}
		},
		"condition empty name": func(c *MockConfig) {
			c.Routes[0].Expectations[0].Conditions = []MockCondition{{ID: "c", Source: "query", Name: " ", Op: "eq", Value: "1"}}
		},
		"condition utf8": func(c *MockConfig) {
			c.Routes[0].Expectations[0].Conditions = []MockCondition{{ID: "c", Source: "query", Name: "x", Op: "eq", Value: "\xff"}}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			config := mockCloneConfig(base)
			mutate(&config)
			err := s.SaveConfig(config)
			if err == nil {
				t.Fatal("accepted invalid expectation")
			}
			if !strings.Contains(err.Error(), "expectation") && !strings.Contains(err.Error(), "condition") {
				t.Fatalf("error lacks expectation/condition locator: %v", err)
			}
		})
	}
}

// The Default expectation may sit first in the slice; a matching conditional
// expectation later in the slice still wins, and a disabled conditional falls
// back to the Default.
func TestMockExpectationDefaultFallback(t *testing.T) {
	s := mockTestService(t)
	conditional := mockExpect("vip", []MockCondition{mockCond("query", "kind", "eq", "vip")}, 201, "vip")
	disabled := mockExpect("off", []MockCondition{mockCond("query", "kind", "eq", "vip")}, 202, "off")
	disabled.Enabled = false
	mockTestSave(t, s,
		mockExpectRoute("/first",
			mockFallback("default", 200, "default"),
			conditional,
		),
		mockExpectRoute("/disabled",
			mockFallback("default", 200, "default"),
			disabled,
		),
	)
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	// Default is first, yet the matching conditional expectation answers.
	if code, body := mockExpectRequest(t, client, status.URL+"/first?kind=vip", nil); code != 201 || body != "vip" {
		t.Fatalf("conditional priority: %d %q", code, body)
	}
	// No conditional match: the Default answers.
	if code, body := mockExpectRequest(t, client, status.URL+"/first?kind=other", nil); code != 200 || body != "default" {
		t.Fatalf("fallback: %d %q", code, body)
	}
	if code, body := mockExpectRequest(t, client, status.URL+"/first", nil); code != 200 || body != "default" {
		t.Fatalf("empty fallback: %d %q", code, body)
	}
	// A disabled conditional expectation is skipped; the Default answers.
	if code, body := mockExpectRequest(t, client, status.URL+"/disabled?kind=vip", nil); code != 200 || body != "default" {
		t.Fatalf("disabled fallback: %d %q", code, body)
	}
}

// A Default expectation still has to satisfy its own conditions; when they
// fail and nothing else matches, the route answers 404.
func TestMockExpectationDefaultConditionsStillApply(t *testing.T) {
	s := mockTestService(t)
	fallback := mockExpect("guarded", []MockCondition{mockCond("query", "ok", "eq", "1")}, 200, "guarded")
	fallback.Default = true
	mockTestSave(t, s, mockExpectRoute("/guarded", fallback))
	status, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	client := mockTestClient(t)
	if code, body := mockExpectRequest(t, client, status.URL+"/guarded?ok=1", nil); code != 200 || body != "guarded" {
		t.Fatalf("default match: %d %q", code, body)
	}
	if code, body := mockExpectRequest(t, client, status.URL+"/guarded?ok=2", nil); code != http.StatusNotFound || body != "Not Found\n" {
		t.Fatalf("default mismatch: %d %q", code, body)
	}
}

// Normalization adopts the first expectation as Default for old files without
// the flag and forces a Default expectation to stay enabled.
func TestMockExpectationDefaultNormalization(t *testing.T) {
	s := mockTestService(t)
	off := mockFallback("off", 200, "off")
	off.Enabled = false
	mockTestSave(t, s,
		mockExpectRoute("/adopt", mockExpect("a", nil, 200, "a"), mockExpect("b", nil, 200, "b")),
		mockExpectRoute("/forced", off),
	)
	got := s.GetConfig()
	adopt := got.Routes[0].Expectations
	if !adopt[0].Default || adopt[1].Default {
		t.Fatalf("index 0 must become the only Default: %+v", adopt)
	}
	forced := got.Routes[1].Expectations[0]
	if !forced.Default || !forced.Enabled {
		t.Fatalf("Default must be forced enabled: %+v", forced)
	}
}
