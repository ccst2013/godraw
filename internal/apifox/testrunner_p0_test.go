package apifox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestExistsSemanticsAndMalformedIndex(t *testing.T) {
	res := RequestResult{StatusCode: 200, Body: `{"empty":"","zero":0,"arr":[10,20]}`, Headers: map[string]string{"X-Empty": ""}}
	cases := []struct {
		a    Assertion
		want bool
	}{
		{Assertion{Type: "json", Expr: "empty", Op: "exists"}, true}, // present empty string
		{Assertion{Type: "json", Expr: "zero", Op: "exists"}, true},  // present zero
		{Assertion{Type: "json", Expr: "missing", Op: "exists"}, false},
		{Assertion{Type: "header", Expr: "x-empty", Op: "exists"}, true},
		{Assertion{Type: "header", Expr: "x-missing", Op: "exists"}, false},
		{Assertion{Type: "json", Expr: "arr[x]", Op: "exists"}, false}, // malformed index must not read arr[0]
		{Assertion{Type: "json", Expr: "arr[-1]", Op: "exists"}, false},
		{Assertion{Type: "json", Expr: "arr[0]", Op: "equals", Expected: "10"}, true},
	}
	for i, c := range cases {
		if got := evalAssertion(c.a, res); got.Passed != c.want {
			t.Errorf("case %d (%s): passed=%v want=%v actual=%q", i, describeAssertion(c.a), got.Passed, c.want, got.Actual)
		}
	}
	if _, ok := jsonPath(`{"a":[1]}`, "a[bad]"); ok {
		t.Error("malformed index should fail lookup")
	}
}

func TestScenarioLoadErrorAbortsWithoutSteps(t *testing.T) {
	svc := isolatedService(t)
	if err := os.WriteFile(svc.StoragePath(), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	rep := svc.RunScenario(TestScenario{Name: "x", Steps: []TestStep{{Name: "s1", Request: Request{Method: "GET", URL: "https://example.invalid"}}}})
	if rep.Error == "" || rep.Passed || len(rep.Steps) != 0 {
		t.Fatalf("load error must abort: %+v", rep)
	}
}

func TestScenarioStopOnFailureAndSkipped(t *testing.T) {
	svc := isolatedService(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"ok":true}`)) }))
	defer srv.Close()
	p := defaultProject()
	p.Environments = []Environment{{ID: "e", Variables: []KV{{Enabled: true, Key: "baseUrl", Value: srv.URL}}}}
	p.ActiveEnvID = "e"
	if err := svc.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	step := func(name string, a Assertion) TestStep {
		return TestStep{Name: name, Request: Request{Method: "GET", URL: "{{baseUrl}}/"}, Assertions: []Assertion{a}}
	}
	rep := svc.RunScenario(TestScenario{Name: "stop", StopOnFailure: true, Steps: []TestStep{
		step("fail", Assertion{Type: "status", Op: "equals", Expected: "500"}),
		step("skip", Assertion{Type: "status", Op: "equals", Expected: "200"}),
	}})
	if rep.Passed || rep.FailCount != 1 || rep.SkippedCount != 1 {
		t.Fatalf("stopOnFailure: %+v", rep)
	}
	if rep.Steps[1].State != "skipped" {
		t.Fatalf("second step should be skipped: %+v", rep.Steps[1])
	}
}

func TestScenarioCancellation(t *testing.T) {
	svc := isolatedService(t)
	p := defaultProject()
	if err := svc.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rep := svc.RunScenarioContext(ctx, TestScenario{Name: "c", Steps: []TestStep{
		{Name: "a", Request: Request{Method: "GET", URL: "https://example.invalid"}},
		{Name: "b", Request: Request{Method: "GET", URL: "https://example.invalid"}},
	}})
	if !rep.Cancelled || rep.Passed || rep.SkippedCount != 2 {
		t.Fatalf("cancel: %+v", rep)
	}
}

func TestScenarioExpectedVariableSubstitution(t *testing.T) {
	svc := isolatedService(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"token":"abc","empty":""}`))
	}))
	defer srv.Close()
	p := defaultProject()
	p.Environments = []Environment{{ID: "e", Variables: []KV{{Enabled: true, Key: "baseUrl", Value: srv.URL}}}}
	p.ActiveEnvID = "e"
	if err := svc.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	rep := svc.RunScenario(TestScenario{Name: "vars", Steps: []TestStep{{
		Name: "s", Request: Request{Method: "GET", URL: "{{baseUrl}}/"},
		Extractors: []Extractor{{Var: "tok", Source: "json", Expr: "token"}},
		Assertions: []Assertion{
			{Type: "json", Expr: "token", Op: "equals", Expected: "{{tok}}"},
			{Type: "json", Expr: "empty", Op: "exists"},
		},
	}}})
	if !rep.Passed || rep.PassCount != 1 {
		t.Fatalf("expected var substitution: %+v", rep)
	}
}
