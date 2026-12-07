package apifox

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolatedService(t *testing.T) *Service {
	t.Helper()
	t.Setenv("GODRAW_WORKBENCH_DATA_DIR", t.TempDir())
	svc, err := NewService()
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestGoRequestAndScenarioVariableTransfer(t *testing.T) {
	svc := isolatedService(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/first":
			if r.Method != "POST" {
				t.Errorf("method=%s", r.Method)
			}
			body, _ := io.ReadAll(r.Body)
			if string(body) != `{"name":"local"}` {
				t.Errorf("body=%s", body)
			}
			w.Write([]byte(`{"next":"local-value"}`))
		case "/second":
			if r.URL.Query().Get("value") != "local-value" {
				t.Errorf("missing extracted query: %s", r.URL.RawQuery)
			}
			if r.Header.Get("Authorization") != "Bearer local-value" {
				t.Error("missing extracted auth")
			}
			json.NewEncoder(w).Encode(map[string]string{"value": r.URL.Query().Get("value")})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	p := defaultProject()
	p.Environments = []Environment{{ID: "local", Variables: []KV{{Enabled: true, Key: "baseUrl", Value: server.URL}}}}
	p.ActiveEnvID = "local"
	if err := svc.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	report := svc.RunScenario(TestScenario{Name: "real Go chain", Steps: []TestStep{
		{Name: "create", Request: Request{Method: "POST", URL: "{{baseUrl}}/first", BodyType: "json", Body: `{"name":"local"}`}, Extractors: []Extractor{{Var: "next", Source: "json", Expr: "next"}}, Assertions: []Assertion{{Type: "status", Op: "equals", Expected: "200"}}},
		{Name: "consume", Request: Request{Method: "GET", URL: "{{baseUrl}}/second#fragment", Params: []KV{{Enabled: true, Key: "value", Value: "{{next}}"}}, AuthType: "bearer", AuthRaw: "{{next}}"}, Assertions: []Assertion{{Type: "json", Expr: "value", Op: "equals", Expected: "local-value"}}},
	}})
	if !report.Passed || report.PassCount != 2 {
		t.Fatalf("report=%+v", report)
	}
}

func TestProjectPrivatePersistenceAndCorruption(t *testing.T) {
	svc := isolatedService(t)
	p := defaultProject()
	if err := svc.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(svc.StoragePath())
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0600 {
		t.Fatalf("permissions=%v", st.Mode().Perm())
	}
	loaded, err := svc.GetProject()
	if err != nil || loaded.ID != p.ID {
		t.Fatalf("load=%+v %v", loaded, err)
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(svc.StoragePath()), ".project-*.tmp"))
	if len(files) != 0 {
		t.Fatal("temporary files leaked")
	}
	if err := os.WriteFile(svc.StoragePath(), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.GetProject(); err == nil {
		t.Fatal("corruption silently replaced")
	}
	data, _ := os.ReadFile(svc.StoragePath())
	if string(data) != "broken" {
		t.Fatal("original data changed")
	}
}

func TestResponseLimitAndURLValidation(t *testing.T) {
	svc := isolatedService(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, strings.Repeat("x", (8<<20)+1)) }))
	defer server.Close()
	result := svc.do(Request{Method: "GET", URL: server.URL}, nil)
	if result.OK || !strings.Contains(result.Error, "8 MiB") {
		t.Fatalf("limit result=%+v", result)
	}
	for _, u := range []string{"", "file:///tmp/example", "localhost/path"} {
		result = svc.do(Request{Method: "GET", URL: u}, nil)
		if result.OK || result.Error == "" {
			t.Fatalf("invalid URL accepted: %s", u)
		}
	}
}
