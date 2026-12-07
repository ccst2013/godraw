package apifox

import "testing"

func TestJSONPath(t *testing.T) {
	body := `{"data":{"items":[{"id":7,"name":"x"},{"id":8}],"total":2},"ok":true}`
	cases := []struct {
		path, want string
		ok         bool
	}{
		{"data.total", "2", true},
		{"data.items[0].id", "7", true},
		{"data.items[1].name", "", false},
		{"ok", "true", true},
		{"data.missing", "", false},
		{"data.items[5].id", "", false},
	}
	for _, c := range cases {
		got, ok := jsonPath(body, c.path)
		if ok != c.ok || (c.ok && got != c.want) {
			t.Errorf("jsonPath(%q) = %q,%v want %q,%v", c.path, got, ok, c.want, c.ok)
		}
	}
}

func TestAssertions(t *testing.T) {
	res := RequestResult{StatusCode: 200, DurationMs: 150, Body: `{"id":42,"name":"kitchen"}`, Headers: map[string]string{"Content-Type": "application/json"}}
	cases := []struct {
		a    Assertion
		want bool
	}{
		{Assertion{Type: "status", Op: "equals", Expected: "200"}, true},
		{Assertion{Type: "status", Op: "equals", Expected: "404"}, false},
		{Assertion{Type: "json", Expr: "id", Op: "equals", Expected: "42"}, true},
		{Assertion{Type: "json", Expr: "name", Op: "contains", Expected: "kit"}, true},
		{Assertion{Type: "json", Expr: "nope", Op: "exists", Expected: ""}, false},
		{Assertion{Type: "time", Op: "lt", Expected: "500"}, true},
		{Assertion{Type: "time", Op: "gt", Expected: "500"}, false},
		{Assertion{Type: "body_contains", Expected: "kitchen"}, true},
		{Assertion{Type: "header", Expr: "content-type", Op: "contains", Expected: "json"}, true},
	}
	for i, c := range cases {
		got := evalAssertion(c.a, res)
		if got.Passed != c.want {
			t.Errorf("case %d (%s): passed=%v want=%v actual=%q", i, describeAssertion(c.a), got.Passed, c.want, got.Actual)
		}
	}
}

func TestExtractValue(t *testing.T) {
	res := RequestResult{StatusCode: 201, Body: `{"token":"abc"}`, Headers: map[string]string{"X-Id": "99"}}
	if v, ok := extractValue(Extractor{Source: "json", Expr: "token"}, res); !ok || v != "abc" {
		t.Errorf("json extract = %q,%v", v, ok)
	}
	if v, ok := extractValue(Extractor{Source: "header", Expr: "x-id"}, res); !ok || v != "99" {
		t.Errorf("header extract = %q,%v", v, ok)
	}
	if v, ok := extractValue(Extractor{Source: "status"}, res); !ok || v != "201" {
		t.Errorf("status extract = %q,%v", v, ok)
	}
}
