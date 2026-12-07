package apifox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func cookiesTestRequest(rows ...KV) Request {
	return Request{Method: "GET", URL: "http://127.0.0.1/cookies", ParameterVersion: 2, Cookies: rows}
}

func cookiesTestService(t *testing.T) *Service {
	t.Helper()
	return &Service{store: &Store{path: filepath.Join(t.TempDir(), "project.json")}, client: &http.Client{}}
}

func TestCookiesNormalizeLegacyAndCopy(t *testing.T) {
	for _, version := range []int{0, 1, 2} {
		for _, rows := range [][]KV{nil, {}, {{Enabled: true, Key: "sid", Value: "keep", Desc: "description"}}} {
			input := Request{ParameterVersion: version, Cookies: rows, Headers: []KV{{Enabled: true, Key: "cOoKiE", Value: `sid="legacy"; another=raw value`}}, Params: []KV{{Enabled: true, Key: "q", Value: "v"}}}
			before, _ := json.Marshal(input)
			got := normalizeRequest(input)
			after, _ := json.Marshal(input)
			if string(before) != string(after) || got.ParameterVersion != 2 || got.Cookies == nil || !reflect.DeepEqual(got.Headers, input.Headers) {
				t.Fatal("normalization mutated input, migrated a raw header, or failed to default cookies")
			}
			encoded, _ := json.Marshal(got)
			if len(rows) == 0 && !strings.Contains(string(encoded), `"cookies":[]`) {
				t.Fatal("empty cookies must serialize as an array")
			}
			if len(rows) > 0 {
				got.Cookies[0].Value = "changed"
				if input.Cookies[0].Value != "keep" {
					t.Fatal("cookie rows alias input")
				}
			}
			got.Headers[0].Value = "changed"
			if input.Headers[0].Value == "changed" {
				t.Fatal("raw header aliases input")
			}
		}
	}
	p := Project{Folders: []Folder{{ID: "f", Requests: []Request{cookiesTestRequest(KV{Enabled: true, Key: "a", Value: "original"})}}}, Scenarios: []TestScenario{{Steps: []TestStep{{Request: cookiesTestRequest(KV{Enabled: true, Key: "b", Value: "original"})}}}}}
	got, err := normalizeProject(p)
	if err != nil {
		t.Fatal(err)
	}
	got.Folders[0].Requests[0].Cookies[0].Value = "changed"
	got.Scenarios[0].Steps[0].Request.Cookies[0].Value = "changed"
	if p.Folders[0].Requests[0].Cookies[0].Value != "original" || p.Scenarios[0].Steps[0].Request.Cookies[0].Value != "original" {
		t.Fatal("normalized project cookie rows alias input")
	}
}

func TestCookiesSaveRestartProjectIsolation(t *testing.T) {
	svc := cookiesTestService(t)
	legacy := `{"id":"cookies-legacy","name":"Legacy","folders":[{"id":"f","requests":[{"headers":[{"enabled":true,"key":"Cookie","value":"raw=keep; quoted=\"value\""}]}]}],"scenarios":[{"id":"s","steps":[{"request":{"headers":[{"enabled":true,"key":"Cookie","value":"step=keep"}]}}]}]}`
	if err := os.WriteFile(svc.StoragePath(), []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	old, err := svc.GetProject()
	if err != nil {
		t.Fatal(err)
	}
	if old.Folders[0].Requests[0].Cookies == nil || len(old.Folders[0].Requests[0].Cookies) != 0 || old.Scenarios[0].Steps[0].Request.Cookies == nil {
		t.Fatal("old requests did not receive empty cookies")
	}
	unchanged, err := os.ReadFile(svc.StoragePath())
	if err != nil || string(unchanged) != legacy {
		t.Fatal("load rewrote old Cookie headers")
	}
	rows := []KV{{Enabled: true, Key: "sid", Value: "{{secret}}", Desc: "session"}, {Key: "disabled", Value: "private"}, {Enabled: true}}
	old.Folders[0].Requests[0].Cookies = rows
	old.Scenarios[0].Steps[0].Request.Cookies = rows
	if err := svc.SaveProject(old); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListProjects(); err != nil {
		t.Fatal(err)
	}
	other, err := svc.CreateProject("Other")
	if err != nil {
		t.Fatal(err)
	}
	other, err = svc.SwitchProject(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	other.Folders = []Folder{{ID: "other-f", Requests: []Request{cookiesTestRequest(KV{Enabled: true, Key: "other", Value: "isolated"})}}}
	other.Scenarios = []TestScenario{{ID: "other-s", Steps: []TestStep{{Request: other.Folders[0].Requests[0]}}}}
	if err := svc.SaveProject(other); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveProject(old); err == nil {
		t.Fatal("stale project save accepted")
	}
	restarted := &Service{store: &Store{path: svc.StoragePath()}}
	got, err := restarted.GetProject()
	if err != nil || got.ID != other.ID || !reflect.DeepEqual(got.Folders[0].Requests[0].Cookies, other.Folders[0].Requests[0].Cookies) || !reflect.DeepEqual(got.Scenarios[0].Steps[0].Request.Cookies, other.Scenarios[0].Steps[0].Request.Cookies) {
		t.Fatal("other project cookies not preserved on restart", err)
	}
	got, err = restarted.SwitchProject(old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Folders[0].Requests[0].Cookies, rows) || !reflect.DeepEqual(got.Scenarios[0].Steps[0].Request.Cookies, rows) || !reflect.DeepEqual(got.Folders[0].Requests[0].Headers, old.Folders[0].Requests[0].Headers) || !reflect.DeepEqual(got.Scenarios[0].Steps[0].Request.Headers, old.Scenarios[0].Steps[0].Request.Headers) {
		t.Fatal("switch lost or mixed cookies / legacy headers")
	}
}

func TestCookiesPrepareValuesAndIsolation(t *testing.T) {
	req := cookiesTestRequest(
		KV{Enabled: true, Key: "{{name}}", Value: "{{value}}"},
		KV{Enabled: true, Key: "empty"},
		KV{Key: "bad name", Value: "{{missing}}"},
		KV{Enabled: true, Value: "{{missing}}"},
		KV{Enabled: true, Key: "SID", Value: "case-sensitive"},
	)
	req.Method, req.BodyType, req.Body = "POST", "text", "body remains"
	req.URL += "?q=unchanged"
	req.QueryParams = []KV{{Enabled: true, Key: "another", Value: "query"}}
	r, body, err := prepareRequest(context.Background(), req, map[string]string{"name": "sid", "value": "a%20b%3Bc+/:=[]!#$&'()*-<>?@^_`|~"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	actual, _ := io.ReadAll(r.Body)
	if r.Header.Get("Cookie") != "sid=a%20b%3Bc+/:=[]!#$&'()*-<>?@^_`|~; empty=; SID=case-sensitive" || len(r.Header.Values("Cookie")) != 1 {
		t.Fatal("cookies were encoded, dropped or reordered")
	}
	if body != req.Body || string(actual) != req.Body || r.URL.String() != "http://127.0.0.1/cookies?another=query&q=unchanged" {
		t.Fatal("cookies polluted URL or body")
	}
}

func TestCookiesAllOctetsAndTokenNames(t *testing.T) {
	for b := 0; b <= 255; b++ {
		value := string([]byte{byte(b)})
		want := b == 0x21 || b >= 0x23 && b <= 0x2b || b >= 0x2d && b <= 0x3a || b >= 0x3c && b <= 0x5b || b >= 0x5d && b <= 0x7e
		_, _, err := prepareRequest(context.Background(), cookiesTestRequest(KV{Enabled: true, Key: "n", Value: value}), nil)
		if (err == nil) != want {
			t.Errorf("value octet %02x: accepted=%v", b, err == nil)
		}
		wantName := b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", rune(b))
		_, _, err = prepareRequest(context.Background(), cookiesTestRequest(KV{Enabled: true, Key: value}), nil)
		if (err == nil) != wantName {
			t.Errorf("name octet %02x: accepted=%v", b, err == nil)
		}
	}
}

func TestCookiesValidationErrorsArePrivate(t *testing.T) {
	cases := []struct {
		name, key, value string
		vars             map[string]string
	}{
		{name: "duplicate", key: "sid", value: "VALUE_SECRET"},
		{name: "resolved duplicate", key: "{{NAME_SECRET}}", value: "VALUE_SECRET", vars: map[string]string{"NAME_SECRET": "sid"}},
		{name: "name injection", key: "NAME_SECRET\r\nX-Evil", value: "VALUE_SECRET"},
		{name: "empty resolved name", key: "{{NAME_SECRET}}", vars: map[string]string{"NAME_SECRET": ""}},
		{name: "name separator", key: "NAME_SECRET=bad", value: "VALUE_SECRET"},
		{name: "name unicode", key: "NAME_SECRET中文"},
		{name: "value injection", key: "other", value: "VALUE_SECRET\r\nX-Evil: yes"},
		{name: "value separator", key: "other", value: "VALUE_SECRET; injected=yes"},
		{name: "value unicode", key: "other", value: "VALUE_SECRET中文"},
		{name: "value whitespace", key: "other", value: " VALUE_SECRET"},
		{name: "value comma", key: "other", value: "VALUE_SECRET,"},
		{name: "value quote", key: "other", value: `"VALUE_SECRET"`},
		{name: "value backslash", key: "other", value: `VALUE_SECRET\`},
		{name: "value control", key: "other", value: "VALUE_SECRET\x00"},
		{name: "missing name", key: "{{NAME_SECRET}}"},
		{name: "missing value", key: "other", value: "{{VALUE_SECRET}}"},
		{name: "nested variable", key: "other", value: "{{VALUE_SECRET}}", vars: map[string]string{"VALUE_SECRET": "{{NESTED_SECRET}}"}},
		{name: "substituted invalid value", key: "other", value: "{{VALUE_SECRET}}", vars: map[string]string{"VALUE_SECRET": "RESOLVED_SECRET; inject=yes"}},
		{name: "substituted invalid name", key: "{{NAME_SECRET}}", vars: map[string]string{"NAME_SECRET": "RESOLVED_SECRET\n"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := cookiesTestRequest(KV{Enabled: true, Key: "sid"}, KV{}, KV{Enabled: true, Key: tc.key, Value: tc.value})
			_, _, err := prepareRequest(context.Background(), req, tc.vars)
			if err == nil || !strings.Contains(err.Error(), "第 3 行") {
				t.Fatal("expected row-numbered error", err)
			}
			for _, secret := range []string{"NAME_SECRET", "VALUE_SECRET", "RESOLVED_SECRET", "NESTED_SECRET", "X-Evil", "injected", "sid"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatal("error exposed cookie data")
				}
			}
			headers := http.Header{"X-Keep": {"unchanged"}}
			before := headers.Clone()
			if err := prepareCookies(headers, req.Cookies, tc.vars); err == nil || !reflect.DeepEqual(headers, before) {
				t.Fatal("validation partially wrote headers")
			}
		})
	}
}

func TestCookiesRawAndAuthConflicts(t *testing.T) {
	cases := []Request{
		{Headers: []KV{{Enabled: true, Key: "Cookie", Value: "raw=RAW_SECRET"}}},
		{Headers: []KV{{Enabled: true, Key: "cOoKiE", Value: ""}}},
		{Headers: []KV{{Enabled: true, Key: "{{header}}", Value: "{{empty}}"}}},
		{AuthType: "apikey", AuthRaw: "Cookie=raw=RAW_SECRET"},
		{AuthType: "apikey", AuthRaw: "cOoKiE="},
		{AuthType: "apikey", AuthRaw: "{{header}}={{empty}}"},
	}
	vars := map[string]string{"header": "Cookie", "empty": ""}
	for i, req := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			req.URL = "http://127.0.0.1/"
			req.Cookies = []KV{{}, {Enabled: true, Key: "sid", Value: "STRUCTURED_SECRET"}}
			_, _, err := prepareRequest(context.Background(), req, vars)
			if err == nil || !strings.Contains(err.Error(), "第 2 行") || !strings.Contains(err.Error(), "同时使用") || strings.Contains(err.Error(), "SECRET") {
				t.Fatal("raw/auth conflict was not rejected safely", err)
			}
			// Skipped cookies must not change legacy header/auth behavior.
			req.Cookies = []KV{{Key: "sid", Value: "{{missing}}"}, {Enabled: true, Value: "{{missing}}"}}
			built, _, err := prepareRequest(context.Background(), req, vars)
			if err != nil {
				t.Fatal(err)
			}
			if _, exists := built.Header["Cookie"]; !exists {
				t.Fatal("empty raw cookie header was lost")
			}
		})
	}
	req := cookiesTestRequest(KV{Enabled: true, Key: "sid"})
	req.Headers = []KV{{Key: "Cookie", Value: "{{missing}}"}}
	req.AuthType, req.AuthRaw = "apikey", "X-Key=safe"
	if r, _, err := prepareRequest(context.Background(), req, nil); err != nil || r.Header.Get("Cookie") != "sid=" || r.Header.Get("X-Key") != "safe" {
		t.Fatal("disabled raw Cookie or unrelated auth interfered", err)
	}
	// No structured rows: preserve even values not valid for structured cookies.
	req.Cookies = nil
	req.Headers = []KV{{Enabled: true, Key: "Cookie", Value: `old="quoted value"; raw=comma,back\slash`}}
	if r, _, err := prepareRequest(context.Background(), req, nil); err != nil || r.Header.Get("Cookie") != req.Headers[0].Value {
		t.Fatal("legacy Cookie value changed", err)
	}
}

func TestCookiesHeaderAndRowBudgets(t *testing.T) {
	for _, size := range []int{8191, 8192, 8193} {
		for _, two := range []bool{false, true} {
			rows := []KV{{Enabled: true, Key: "n", Value: "{{large}}"}}
			overhead := 2
			if two {
				rows = append(rows, KV{Enabled: true, Key: "x"})
				overhead += 4 // '; x='
			}
			r, _, err := prepareRequest(context.Background(), cookiesTestRequest(rows...), map[string]string{"large": strings.Repeat("v", size-overhead)})
			if (err == nil) != (size <= 8192) {
				t.Fatalf("size %d (two=%v): %v", size, two, err)
			}
			if err == nil && len(r.Header.Get("Cookie")) != size {
				t.Fatal("unexpected cookie header size")
			}
			if err != nil && (!strings.Contains(err.Error(), "8 KiB") || !strings.Contains(err.Error(), "行")) {
				t.Fatal("size error lacks safe limit and row", err)
			}
		}
	}
	_, _, err := prepareRequest(context.Background(), cookiesTestRequest(KV{Enabled: true, Key: strings.Repeat("n", 8192)}), nil)
	if err == nil {
		t.Fatal("name length not counted")
	}
	req := cookiesTestRequest(make([]KV, 9996)...)
	req.QueryParams, req.PathParams, req.FormFields, req.Headers = []KV{{}}, []KV{{}}, []KV{{}}, []KV{{}}
	if _, _, err := prepareRequest(context.Background(), req, nil); err != nil {
		t.Fatal("10000 total rows rejected", err)
	}
	req.Cookies = append(req.Cookies, KV{})
	if _, _, err := prepareRequest(context.Background(), req, nil); err == nil {
		t.Fatal("cookies excluded from aggregate row budget")
	}
}

func TestCookiesLoopbackSendPreviewScenarioNoJar(t *testing.T) {
	svc := cookiesTestService(t)
	var received atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		data, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Add("Set-Cookie", "serverOnly=must-not-persist; Path=/")
		json.NewEncoder(w).Encode(map[string]string{"cookie": r.Header.Get("Cookie"), "url": r.URL.RequestURI(), "body": string(data), "next": "runtime%20value"})
	}))
	defer server.Close()
	p := Project{ID: "cookies", Name: "Cookies", ActiveEnvID: "local", Environments: []Environment{{ID: "local", Variables: []KV{
		{Enabled: true, Key: "base", Value: server.URL}, {Enabled: true, Key: "name", Value: "sid"}, {Enabled: true, Key: "value", Value: "local%20value"},
	}}}}
	if err := svc.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(svc.StoragePath())
	req := cookiesTestRequest(KV{Enabled: true, Key: "{{name}}", Value: "{{value}}"}, KV{Enabled: true, Key: "empty"}, KV{Key: "disabled", Value: "{{missing}}"}, KV{Enabled: true, Value: "{{missing}}"})
	req.URL, req.Method, req.BodyType, req.Body = "{{base}}/echo?q=kept", "POST", "text", "untouched"
	preview := svc.Preview(req)
	want := "sid=local%20value; empty="
	if !preview.OK || preview.RequestHeaders["Cookie"] != want || preview.RequestBody != req.Body || received.Load() != 0 {
		t.Fatal("preview did not resolve cookies without sending", preview.Error)
	}
	result := svc.SendRequest(req)
	if !result.OK || result.RequestHeaders["Cookie"] != want || result.ResolvedURL != server.URL+"/echo?q=kept" {
		t.Fatal("SendRequest failed to expose actual Cookie header", result.Error)
	}
	var echo map[string]string
	if err := json.Unmarshal([]byte(result.Body), &echo); err != nil || echo["cookie"] != want || echo["body"] != req.Body || echo["url"] != "/echo?q=kept" {
		t.Fatal("loopback did not receive exact cookies without URL/body pollution", err)
	}
	next := req
	next.Cookies = []KV{{Enabled: true, Key: "{{name}}", Value: "{{next}}"}}
	plain := Request{URL: server.URL + "/plain"}
	report := svc.RunScenario(TestScenario{Steps: []TestStep{
		{Request: req, Extractors: []Extractor{{Var: "next", Source: "json", Expr: "next"}}, Assertions: []Assertion{{Type: "json", Expr: "cookie", Op: "equals", Expected: want}}},
		{Request: next, Assertions: []Assertion{{Type: "json", Expr: "cookie", Op: "equals", Expected: "sid=runtime%20value"}}},
		{Request: plain, Assertions: []Assertion{{Type: "json", Expr: "cookie", Op: "equals", Expected: ""}}},
	}})
	if !report.Passed || report.PassCount != 3 {
		t.Fatalf("scenario cookies / extraction / no-jar failed: %+v", report)
	}
	if received.Load() != 4 || svc.client.Jar != nil {
		t.Fatal("unexpected requests or cookie jar")
	}
	after, _ := os.ReadFile(svc.StoragePath())
	if string(before) != string(after) {
		t.Fatal("response Set-Cookie was persisted")
	}
	// All public execution paths must reject bad cookies before any network I/O.
	bad := req
	bad.Cookies = []KV{{Enabled: true, Key: "sid", Value: "SECRET\r\nInjected: yes"}}
	for _, got := range []RequestResult{svc.Preview(bad), svc.SendRequest(bad), svc.SendRequestContext(context.Background(), bad)} {
		if got.OK || !strings.Contains(got.Error, "第 1 行") || strings.Contains(got.Error, "SECRET") || len(got.RequestHeaders) != 0 {
			t.Fatal("public path accepted or disclosed invalid cookies")
		}
	}
	failed := svc.RunScenario(TestScenario{Steps: []TestStep{{Request: bad}}})
	if failed.Passed || failed.FailCount != 1 || received.Load() != 4 {
		t.Fatal("invalid scenario cookie reached network")
	}
	// No cookies is otherwise identical to an ordinary request, including raw headers.
	plain.Headers = []KV{{Enabled: true, Key: "Cookie", Value: "legacy=unchanged"}}
	result = svc.SendRequest(plain)
	if !result.OK || result.RequestHeaders["Cookie"] != "legacy=unchanged" {
		t.Fatal("legacy request changed", result.Error)
	}
}
