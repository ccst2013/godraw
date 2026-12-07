package apifox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// These tests inspect generic JSON/YAML trees, not ImportOpenAPI.
func exportTestProject(requests ...Request) Project {
	return Project{Name: "Export API", Folders: []Folder{{Name: "Users", Requests: requests}}}
}

func exportTestMap(t *testing.T, value any) map[string]any {
	t.Helper()
	m, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("want object, got %T: %v", value, value)
	}
	return m
}

func exportTestAt(t *testing.T, value any, keys ...string) any {
	t.Helper()
	for _, key := range keys {
		m := exportTestMap(t, value)
		var ok bool
		value, ok = m[key]
		if !ok {
			t.Fatalf("missing key %q", key)
		}
	}
	return value
}

func exportTestRun(t *testing.T, p Project, options ExportOptions) (ExportResult, map[string]any) {
	t.Helper()
	result, err := (*Service)(nil).ExportSpec(p, options)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if result.Format == "json" {
		d := json.NewDecoder(strings.NewReader(result.Content))
		d.UseNumber()
		err = d.Decode(&doc)
	} else {
		err = yaml.Unmarshal([]byte(result.Content), &doc)
	}
	if err != nil {
		t.Fatalf("invalid %s: %v", result.Format, err)
	}
	if result.Warnings == nil || result.Filename == "" || len(result.Content) > 8<<20 {
		t.Fatalf("invalid result metadata: %s", result.Filename)
	}
	if doc["openapi"] != "3.0.3" || exportTestAt(t, doc, "info", "title") == "" || exportTestAt(t, doc, "info", "version") == "" {
		t.Fatal("missing OpenAPI metadata")
	}
	paths := exportTestMap(t, doc["paths"])
	ids := map[string]bool{}
	operations := 0
	for path, rawItem := range paths {
		if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "?#") || strings.Contains(path, "{{") {
			t.Fatalf("invalid exported path %q", path)
		}
		for _, rawOp := range exportTestMap(t, rawItem) {
			op := exportTestMap(t, rawOp)
			operations++
			id, ok := op["operationId"].(string)
			if !ok || id == "" || ids[id] {
				t.Fatal("missing or duplicate operationId")
			}
			ids[id] = true
			response := exportTestMap(t, exportTestAt(t, op, "responses", "default"))
			if response["description"] == "" || response["content"] != nil || response["schema"] != nil {
				t.Fatal("default response missing description or inventing metadata")
			}
			if parameters, ok := op["parameters"].([]any); ok {
				seen := map[string]bool{}
				for _, rawParam := range parameters {
					param := exportTestMap(t, rawParam)
					name := param["name"].(string)
					location := param["in"].(string)
					if location == "header" {
						name = strings.ToLower(name)
						switch name {
						case "authorization", "cookie", "proxy-authorization", "set-cookie", "content-type", "accept":
							t.Fatalf("forbidden header parameter: %s", name)
						}
					}
					key := location + ":" + name
					if seen[key] {
						t.Fatalf("duplicate parameter %s", key)
					}
					seen[key] = true
					if location == "path" && (param["required"] != true || !strings.Contains(path, "{"+name+"}")) {
						t.Fatal("invalid path parameter")
					}
				}
			}
		}
	}
	if operations != result.RequestCount {
		t.Fatalf("request count %d != operations %d", result.RequestCount, operations)
	}
	return result, doc
}

func exportTestParam(t *testing.T, op any, location, name string) map[string]any {
	t.Helper()
	parameters, _ := exportTestAt(t, op, "parameters").([]any)
	for _, raw := range parameters {
		p := exportTestMap(t, raw)
		if p["in"] == location && p["name"] == name {
			return p
		}
	}
	t.Fatalf("missing %s parameter %s", location, name)
	return nil
}

func exportTestWarning(t *testing.T, result ExportResult, substring string) {
	t.Helper()
	if !strings.Contains(strings.Join(result.Warnings, "\n"), substring) {
		t.Fatalf("missing warning %q: %v", substring, result.Warnings)
	}
}

func exportTestAbsent(t *testing.T, result ExportResult, values ...string) {
	t.Helper()
	all, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range values {
		if strings.Contains(string(all), value) {
			t.Fatalf("export leaked excluded value %q", value)
		}
	}
}

func exportTestNoExamples(t *testing.T, value any) {
	t.Helper()
	switch v := value.(type) {
	case map[string]any:
		for key, item := range v {
			if key == "example" || key == "examples" || key == "enum" || key == "const" {
				t.Fatalf("unexpected value-bearing field %q", key)
			}
			exportTestNoExamples(t, item)
		}
	case []any:
		for _, item := range v {
			exportTestNoExamples(t, item)
		}
	}
}

func TestExportDefaultProjectJSONAndYAML(t *testing.T) {
	for _, format := range []string{"", "json", "yaml", " YAML "} {
		t.Run(format, func(t *testing.T) {
			p := defaultProject()
			result, doc := exportTestRun(t, p, ExportOptions{Format: format})
			if result.RequestCount != 3 || exportTestAt(t, doc, "info", "title") != p.Name {
				t.Fatal("incorrect default project metadata")
			}
			exportTestNoExamples(t, doc)
			exportTestAbsent(t, result, "httpbin.org", "postman-echo.com", "demo-token", "hello", "张三", "admin", "env-test", "基础连通性检查")
			exportTestWarning(t, result, "environment values are never read")
			op := exportTestAt(t, doc, "paths", "/get", "get")
			servers := exportTestAt(t, op, "servers").([]any)
			if exportTestAt(t, servers[0], "url") != "https://example.invalid" {
				t.Fatal("base URL was not replaced by a placeholder")
			}
			if exportTestAt(t, op, "tags").([]any)[0] != "用户模块" {
				t.Fatal("missing folder tag")
			}
			if exportTestAt(t, doc, "paths", "/post", "post", "requestBody", "content", "application/json", "schema", "properties", "name", "type") != "string" {
				t.Fatal("JSON structure not inferred")
			}
		})
	}
}

func TestExportEmptyProjectAndWireAPI(t *testing.T) {
	var options ExportOptions
	if err := json.Unmarshal([]byte(`{"format":"yaml","includeExamples":true}`), &options); err != nil || !options.IncludeExamples {
		t.Fatal("incorrect options JSON API")
	}
	for _, format := range []string{"json", "yaml"} {
		result, doc := exportTestRun(t, Project{}, ExportOptions{Format: format})
		if result.RequestCount != 0 || len(exportTestMap(t, doc["paths"])) != 0 || result.Format != format || !strings.HasSuffix(result.Filename, "."+format) {
			t.Fatal("invalid empty export")
		}
		data, _ := json.Marshal(result)
		var wire map[string]any
		if err := json.Unmarshal(data, &wire); err != nil || len(wire) != 5 {
			t.Fatal("incorrect result JSON API")
		}
		for _, key := range []string{"content", "filename", "format", "requestCount", "warnings"} {
			if _, ok := wire[key]; !ok {
				t.Fatalf("missing wire field %s", key)
			}
		}
	}
	p := Project{Name: "../../bad\\file:?"}
	result, _ := exportTestRun(t, p, ExportOptions{})
	if strings.ContainsAny(result.Filename, `/\\:?`) {
		t.Fatal("unsafe filename")
	}
}

func TestExportPathsQueriesHeadersServersAndStableIDs(t *testing.T) {
	p := exportTestProject(
		Request{ID: "duplicate", Name: "duplicate", Method: "GET", URL: "https://A.example:443/users/{{id}}/files/{file}?q=url&q=again&urlOnly=a%20b&token=URL_SECRET", Params: []KV{
			{Enabled: true, Key: "q", Value: "param-wins", Desc: "Search"}, {Enabled: true, Key: "extra", Value: "normal-extra"}, {Key: "disabled", Value: "DISABLED"},
		}, Headers: []KV{{Enabled: true, Key: "X-Trace", Value: "old"}, {Enabled: true, Key: "x-trace", Value: "trace-value", Desc: "Trace"}, {Enabled: true, Key: "Accept", Value: "ACCEPT_SECRET"}}},
		Request{ID: "duplicate", Name: "duplicate", Method: "POST", URL: "http://b.example:8080/users/{{id}}/files/{file}"},
		Request{URL: "relative/{slug}"},
		Request{URL: "http://[::1]:8081/ipv6"},
	)
	for _, format := range []string{"json", "yaml"} {
		result, doc := exportTestRun(t, p, ExportOptions{Format: format, IncludeExamples: true})
		op := exportTestAt(t, doc, "paths", "/users/{id}/files/{file}", "get")
		for _, name := range []string{"id", "file"} {
			if exportTestParam(t, op, "path", name)["required"] != true {
				t.Fatal("path parameter must be required")
			}
		}
		if exportTestParam(t, op, "query", "q")["example"] != "param-wins" || exportTestParam(t, op, "query", "urlOnly")["example"] != "a b" || exportTestParam(t, op, "header", "x-trace")["example"] != "trace-value" {
			t.Fatal("query/header merge lost values")
		}
		if _, exists := exportTestParam(t, op, "query", "token")["example"]; exists {
			t.Fatal("sensitive query example was exported")
		}
		for _, tc := range []struct{ path, method, server string }{
			{"/users/{id}/files/{file}", "get", "https://a.example"},
			{"/users/{id}/files/{file}", "post", "http://b.example:8080"},
			{"/relative/{slug}", "get", "/"},
			{"/ipv6", "get", "http://[::1]:8081"},
		} {
			servers := exportTestAt(t, doc, "paths", tc.path, tc.method, "servers").([]any)
			if exportTestAt(t, servers[0], "url") != tc.server {
				t.Fatal("incorrect operation server")
			}
		}
		exportTestAbsent(t, result, "URL_SECRET", "ACCEPT_SECRET", "DISABLED")
		exportTestWarning(t, result, "last enabled Params")
		second, _ := exportTestRun(t, p, ExportOptions{Format: format, IncludeExamples: true})
		if !reflect.DeepEqual(result, second) {
			t.Fatal("export is not deterministic")
		}
	}
	_, before := exportTestRun(t, p, ExportOptions{})
	p.Folders[0].Requests[0], p.Folders[0].Requests[2] = p.Folders[0].Requests[2], p.Folders[0].Requests[0]
	_, after := exportTestRun(t, p, ExportOptions{})
	if exportTestAt(t, before, "paths", "/users/{id}/files/{file}", "get", "operationId") != exportTestAt(t, after, "paths", "/users/{id}/files/{file}", "get", "operationId") {
		t.Fatal("operationId changed on reordering")
	}
}

func TestExportExamplesAndSensitiveData(t *testing.T) {
	p := exportTestProject(
		Request{URL: "/bearer?password=QUERY_SECRET&search=ordinary-query", Method: "POST", AuthType: "bearer", AuthRaw: "BEARER_SECRET", BodyType: "json", Body: `{"name":"ordinary-body","password":"BODY_SECRET","nested":[{"access_token":"NESTED_SECRET"}],"credentials":{"value":"CONTAINER_SECRET","n":918273645,"enabled":true},"api-key":["ARRAY_SECRET"],"nullable":null}`, Headers: []KV{
			{Enabled: true, Key: "Authorization", Value: "HEADER_AUTH_SECRET"}, {Enabled: true, Key: "Cookie", Value: "COOKIE_SECRET"},
			{Enabled: true, Key: "Proxy-Authorization", Value: "PROXY_SECRET"}, {Enabled: true, Key: "Set-Cookie", Value: "SET_COOKIE_SECRET"},
			{Enabled: true, Key: "X-Secret", Value: "X_SECRET"}, {Enabled: true, Key: "X-Access-Token", Value: "X_TOKEN_SECRET"},
			{Enabled: true, Key: "X-API-Key", Value: "X_KEY_SECRET"}, {Enabled: true, Key: "X-Password", Value: "X_PASSWORD_SECRET"},
			{Enabled: true, Key: "X-Ordinary", Value: "ordinary-header"},
		}},
		Request{URL: "/basic", AuthType: "basic", AuthRaw: "BASIC_USER_SECRET:BASIC_PASS_SECRET"},
		Request{URL: "/key", AuthType: "apikey", AuthRaw: "X-Custom=APIKEY_SECRET", Headers: []KV{{Enabled: true, Key: "x-custom", Value: "CUSTOM_HEADER_SECRET"}}},
		Request{URL: "/key2", AuthType: "api-key", AuthRaw: "RAW_APIKEY_SECRET"},
		Request{URL: "/text", Method: "POST", BodyType: "text", Body: "ordinary-text"},
	)
	p.Environments = []Environment{{Name: "ENV_NAME_SECRET", Variables: []KV{{Enabled: true, Key: "baseUrl", Value: "ENV_VALUE_SECRET"}}}}
	p.Scenarios = []TestScenario{{Name: "SCENARIO_SECRET"}}
	for _, format := range []string{"json", "yaml"} {
		for _, examples := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", format, examples), func(t *testing.T) {
				result, doc := exportTestRun(t, p, ExportOptions{Format: format, IncludeExamples: examples})
				exportTestAbsent(t, result, "QUERY_SECRET", "BEARER_SECRET", "BODY_SECRET", "NESTED_SECRET", "CONTAINER_SECRET", "918273645", "ARRAY_SECRET", "HEADER_AUTH_SECRET", "COOKIE_SECRET", "PROXY_SECRET", "SET_COOKIE_SECRET", "X_SECRET", "X_TOKEN_SECRET", "X_KEY_SECRET", "X_PASSWORD_SECRET", "BASIC_USER_SECRET", "BASIC_PASS_SECRET", "APIKEY_SECRET", "CUSTOM_HEADER_SECRET", "RAW_APIKEY_SECRET", "ENV_NAME_SECRET", "ENV_VALUE_SECRET", "SCENARIO_SECRET")
				schemes := exportTestMap(t, exportTestAt(t, doc, "components", "securitySchemes"))
				if len(schemes) != 4 || exportTestAt(t, schemes, "bearerAuth", "scheme") != "bearer" || exportTestAt(t, schemes, "basicAuth", "scheme") != "basic" {
					t.Fatal("missing authentication schemes")
				}
				for _, path := range []string{"/bearer", "/basic", "/key", "/key2"} {
					method := "get"
					if path == "/bearer" {
						method = "post"
					}
					security := exportTestAt(t, doc, "paths", path, method, "security").([]any)
					for id, scopes := range exportTestMap(t, security[0]) {
						if schemes[id] == nil || len(scopes.([]any)) != 0 {
							t.Fatal("invalid security scheme reference")
						}
					}
				}
				body := exportTestAt(t, doc, "paths", "/bearer", "post", "requestBody", "content", "application/json")
				exportTestNoExamples(t, exportTestAt(t, body, "schema"))
				if !examples {
					exportTestNoExamples(t, doc)
					exportTestAbsent(t, result, "ordinary-query", "ordinary-header", "ordinary-body", "ordinary-text")
				} else {
					exportTestWarning(t, result, "may contain sensitive data")
					exportTestWarning(t, result, "JSON field values are masked")
					if exportTestAt(t, body, "example", "name") != "ordinary-body" || exportTestAt(t, body, "example", "password") != "[REDACTED]" || exportTestAt(t, body, "example", "credentials", "enabled") != false {
						t.Fatal("JSON masking or ordinary examples incorrect")
					}
					op := exportTestAt(t, doc, "paths", "/bearer", "post")
					if exportTestParam(t, op, "query", "search")["example"] != "ordinary-query" || exportTestParam(t, op, "header", "X-Ordinary")["example"] != "ordinary-header" || exportTestAt(t, doc, "paths", "/text", "post", "requestBody", "content", "text/plain", "example") != "ordinary-text" {
						t.Fatal("opt-in ordinary examples missing")
					}
				}
				exportTestWarning(t, result, "sensitive query, header and form")
			})
		}
	}
}

func TestExportFormsAndContentType(t *testing.T) {
	for _, kind := range []string{"form-urlencoded", "form-data"} {
		for _, format := range []string{"json", "yaml"} {
			for _, examples := range []bool{false, true} {
				media := "application/x-www-form-urlencoded"
				if kind == "form-data" {
					media = "multipart/form-data"
				}
				p := exportTestProject(Request{URL: "/submit?from=url-query", Method: "POST", BodyType: kind, Body: "IGNORED_FORM_BODY", Params: []KV{
					{Enabled: true, Key: "field", Value: "old"}, {Enabled: true, Key: "field", Value: "form-value", Desc: "Field"},
					{Enabled: true, Key: "password", Value: "FORM_SECRET"}, {Key: "disabled", Value: "DISABLED_FORM"},
				}, Headers: []KV{{Enabled: true, Key: "Content-Type", Value: media + "; boundary=BOUNDARY_SECRET"}}})
				result, doc := exportTestRun(t, p, ExportOptions{Format: format, IncludeExamples: examples})
				op := exportTestAt(t, doc, "paths", "/submit", "post")
				if len(exportTestAt(t, op, "parameters").([]any)) != 1 || exportTestParam(t, op, "query", "from")["name"] != "from" {
					t.Fatal("form Params were duplicated in query")
				}
				entry := exportTestAt(t, op, "requestBody", "content", media)
				if exportTestAt(t, entry, "schema", "properties", "field", "type") != "string" {
					t.Fatal("missing form schema")
				}
				if examples {
					values := exportTestMap(t, exportTestAt(t, entry, "example"))
					if values["field"] != "form-value" || len(values) != 1 {
						t.Fatal("incorrect form examples")
					}
				} else {
					exportTestNoExamples(t, doc)
					exportTestAbsent(t, result, "form-value", "url-query")
				}
				exportTestAbsent(t, result, "FORM_SECRET", "DISABLED_FORM", "IGNORED_FORM_BODY", "BOUNDARY_SECRET")
				exportTestWarning(t, result, "not also exported as query")
			}
		}
	}
	for _, kind := range []string{"json", "text"} {
		p := exportTestProject(Request{URL: "/json-media", Method: "POST", BodyType: kind, Body: `{"v":true}`, Headers: []KV{{Enabled: true, Key: "content-type", Value: "application/vnd.test+json; charset=utf-8"}}})
		_, doc := exportTestRun(t, p, ExportOptions{})
		if exportTestAt(t, doc, "paths", "/json-media", "post", "requestBody", "content", "application/vnd.test+json", "schema", "properties", "v", "type") != "boolean" {
			t.Fatal("JSON media schema not inferred")
		}
	}
}

func TestExportJSONTypesAndPrecision(t *testing.T) {
	for _, tc := range []struct{ body, kind string }{
		{`{}`, "object"}, {`[]`, "array"}, {`[1,2]`, "array"}, {`[1,"x",null,{},[]]`, "array"},
		{`"hello"`, "string"}, {`true`, "boolean"}, {`false`, "boolean"}, {`null`, "string"},
		{`42`, "integer"}, {`-12`, "integer"}, {`1.25`, "number"}, {`1e10`, "number"},
	} {
		for _, format := range []string{"json", "yaml"} {
			_, doc := exportTestRun(t, exportTestProject(Request{URL: "/scalar", Method: "POST", BodyType: "json", Body: tc.body}), ExportOptions{Format: format, IncludeExamples: true})
			schema := exportTestMap(t, exportTestAt(t, doc, "paths", "/scalar", "post", "requestBody", "content", "application/json", "schema"))
			if schema["type"] != tc.kind {
				t.Fatalf("%s inferred as %v", tc.body, schema)
			}
			if tc.body == "null" && schema["nullable"] != true {
				t.Fatal("OAS 3.0 null requires type and nullable")
			}
			if tc.kind == "array" {
				exportTestMap(t, schema["items"])
			}
		}
	}
	for _, number := range []string{"9007199254740993", "123456789012345678901234567890", "0.123456789012345678901234567890", "1e400", "-0"} {
		p := exportTestProject(Request{URL: "/number", Method: "POST", BodyType: "json", Body: number})
		_, doc := exportTestRun(t, p, ExportOptions{IncludeExamples: true})
		value := exportTestAt(t, doc, "paths", "/number", "post", "requestBody", "content", "application/json", "example")
		if n, ok := value.(json.Number); !ok || n.String() != number {
			t.Fatalf("rounded JSON number: %v", value)
		}
		result, err := exportOpenAPI(p, ExportOptions{Format: "yaml", IncludeExamples: true})
		if err != nil {
			t.Fatal(err)
		}
		// Inspect YAML nodes, because decoding huge numbers into machine numeric
		// types in a test would itself introduce overflow/rounding.
		var root yaml.Node
		if err := yaml.Unmarshal([]byte(result.Content), &root); err != nil {
			t.Fatal(err)
		}
		node := root.Content[0]
		for _, key := range []string{"paths", "/number", "post", "requestBody", "content", "application/json", "example"} {
			var next *yaml.Node
			for i := 0; i+1 < len(node.Content); i += 2 {
				if node.Content[i].Value == key {
					next = node.Content[i+1]
					break
				}
			}
			if next == nil {
				t.Fatalf("missing YAML key %s", key)
			}
			node = next
		}
		if node.Value != number || node.Tag != "!!int" && node.Tag != "!!float" {
			t.Fatalf("rounded or stringified YAML number: %#v", node)
		}
	}
}

func TestExportConflicts(t *testing.T) {
	for _, tc := range []struct{ a, b, method string }{
		{"/users", "/users", "GET"},
		{"https://a.example/users", "https://b.example/users", "GET"},
		{"/users?q=1", "/users?q=2", "GET"},
		{"/users/{id}", "/users/{{id}}", "GET"},
		{"/users/{id}", "/users/{name}", "GET"},
		{"/users/{id}", "/users/{name}", "POST"},
		{"https://a.example", "https://a.example/", "GET"},
	} {
		p := exportTestProject(Request{URL: tc.a, Method: "GET"}, Request{URL: tc.b, Method: tc.method})
		result, err := exportOpenAPI(p, ExportOptions{})
		if err == nil || !strings.Contains(err.Error(), "conflict") || result.Content != "" {
			t.Fatalf("expected explicit conflict for %q / %q, got %v", tc.a, tc.b, err)
		}
	}
}

func TestExportInvalidInput(t *testing.T) {
	for _, format := range []string{"xml", "yml", "toml"} {
		if _, err := exportOpenAPI(Project{}, ExportOptions{Format: format}); err == nil {
			t.Fatalf("accepted format %q", format)
		}
	}
	for _, raw := range []string{
		"", " ", "?q=x", "//host/path", "https:///x", "ftp://host/path", "mailto:user@example.com", "https://host/path#secret", "https://host/path#",
		"http://USER_SECRET:PASS_SECRET@host/path", "http://USER_SECRET:PASS_SECRET@host:bad/path", "http://USER_SECRET:%xx@host/path",
		"/bad/{", "/bad/}", "/bad/{}", "/bad/{{id}", "/bad/{id}}", "/bad/{{{id}}}", "/bad/{id}/{id}", "/bad/{a/b}", "/bad/{a b}",
		"/bad/%7Bid%7D", "/bad/%2F", "/bad/%5c", "/bad/%00", "/bad/%xx", "/bad/../x", "/bad/%2e%2e/x", "/bad//x", "/bad\\x", "/bad\nx",
		"{{baseUrl}}suffix/path", "https://{{host}}/path", "https://host:/x", "https://host:65536/x", "https://host:0/x", "http://::1/x", "/path?x=%xx", "/path?=x", "/path?x=a;b",
		"/path?x=%ff", "/path?%ff=x", "/bad/<x>", "/bad/[x]", "/bad/\"x\"",
	} {
		result, err := exportOpenAPI(exportTestProject(Request{URL: raw}), ExportOptions{IncludeExamples: true})
		if err == nil || result.Content != "" {
			t.Errorf("accepted invalid URL %q", raw)
			continue
		}
		if strings.Contains(err.Error(), "USER_SECRET") || strings.Contains(err.Error(), "PASS_SECRET") {
			t.Fatal("URL credentials leaked in error")
		}
	}
	for _, body := range []string{`{`, `[1,]`, `{"a":1,}`, `{"a":1,"a":2}`, `01`, `NaN`, `{} {}`, `"bad\x"`, `}`} {
		if _, err := exportOpenAPI(exportTestProject(Request{URL: "/body", BodyType: "json", Body: body}), ExportOptions{}); err == nil {
			t.Errorf("accepted invalid JSON %q", body)
		}
	}
	for _, req := range []Request{
		{URL: "/x", Method: "CONNECT"}, {URL: "/x", BodyType: "binary"}, {URL: "/x", AuthType: "oauth2"},
		{URL: "/x", AuthType: "apikey", AuthRaw: "{{header}}=CREDENTIAL_SECRET"},
		{URL: "/x", Headers: []KV{{Enabled: true, Key: "Bad\nHeader"}}},
		{URL: "/x", Params: []KV{{Enabled: true, Key: ""}}},
		{URL: "/x", BodyType: "json", Body: "{}", Headers: []KV{{Enabled: true, Key: "Content-Type", Value: "text/plain"}}},
		{URL: "/x", BodyType: "form-data", Headers: []KV{{Enabled: true, Key: "Content-Type", Value: "application/json"}}},
		{URL: "/x", Headers: []KV{{Enabled: true, Key: "Content-Type", Value: "NOT_A_MEDIA_TYPE"}}},
		{URL: "/x", BodyType: "text", Body: string([]byte{0xff})},
	} {
		if result, err := exportOpenAPI(exportTestProject(req), ExportOptions{}); err == nil || result.Content != "" {
			t.Errorf("accepted invalid request %+v", req)
		}
	}
	result, doc := exportTestRun(t, exportTestProject(Request{URL: "/empty", BodyType: "json", Body: " \n\t"}), ExportOptions{})
	exportTestWarning(t, result, "empty JSON")
	if exportTestMap(t, exportTestAt(t, doc, "paths", "/empty", "get"))["requestBody"] != nil {
		t.Fatal("empty JSON body should be omitted")
	}
	for _, raw := range []string{"https://host", "{{baseUrl}}", "relative/path"} {
		result, _ := exportTestRun(t, exportTestProject(Request{URL: raw}), ExportOptions{})
		if len(result.Warnings) == 0 {
			t.Fatal("root/relative normalization needs a warning")
		}
	}
}

type exportTestNoNetwork struct{}

func (exportTestNoNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	panic("export must never access the network")
}

func TestExportDoesNotMutateSnapshotOrDisk(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GODRAW_WORKBENCH_DATA_DIR", dir)
	path := filepath.Join(dir, "project.json")
	original := []byte("intentionally invalid project file; must not be read or overwritten")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	beforeStat, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	p := defaultProject()
	before, _ := json.Marshal(p)
	service := &Service{store: &Store{path: path}, client: &http.Client{Transport: exportTestNoNetwork{}}}
	// An accidental Store.Load/Save would deadlock; test timeout also catches it.
	service.store.mu.Lock()
	defer service.store.mu.Unlock()
	for _, format := range []string{"json", "yaml"} {
		if _, err := service.ExportSpec(p, ExportOptions{Format: format, IncludeExamples: true}); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := json.Marshal(p)
	if !bytes.Equal(before, after) {
		t.Fatal("input snapshot mutated")
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatal("disk data changed")
	}
	afterStat, err := os.Stat(path)
	if err != nil || !beforeStat.ModTime().Equal(afterStat.ModTime()) {
		t.Fatal("disk metadata changed")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal("export created files")
	}
}

func TestExportLimits(t *testing.T) {
	requests := make([]Request, 1001)
	for i := range requests {
		requests[i] = Request{URL: fmt.Sprintf("/r%d", i)}
	}
	result, _ := exportTestRun(t, exportTestProject(requests[:1000]...), ExportOptions{})
	if result.RequestCount != 1000 {
		t.Fatal("1000 requests should be accepted")
	}
	if _, err := exportOpenAPI(exportTestProject(requests...), ExportOptions{}); err == nil || !strings.Contains(err.Error(), "1000") {
		t.Fatal("missing request limit")
	}
	body := strings.Repeat("x", 1<<20)
	exportTestRun(t, exportTestProject(Request{URL: "/body", BodyType: "text", Body: body}), ExportOptions{})
	for _, examples := range []bool{false, true} {
		if _, err := exportOpenAPI(exportTestProject(Request{URL: "/body", BodyType: "text", Body: body + "x"}), ExportOptions{IncludeExamples: examples}); err == nil || !strings.Contains(err.Error(), "1 MiB") {
			t.Fatal("missing body size limit")
		}
	}
	if _, err := exportOpenAPI(exportTestProject(Request{URL: "/form", BodyType: "form-data", Params: []KV{{Enabled: true, Key: "x", Value: body}}}), ExportOptions{}); err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatal("missing form body size limit")
	}
	for _, examples := range []bool{false, true} {
		for _, tc := range []struct{ body, want string }{
			{strings.Repeat("[", 31) + "0" + strings.Repeat("]", 31), ""},
			{strings.Repeat("[", 32) + "0" + strings.Repeat("]", 32), "depth 32"},
			{"[" + strings.Repeat("0,", 9998) + "0]", ""},
			{"[" + strings.Repeat("0,", 9999) + "0]", "10000 nodes"},
			{strings.Repeat(`{"v":`, 32) + "0" + strings.Repeat("}", 32), "depth 32"},
		} {
			_, err := exportOpenAPI(exportTestProject(Request{URL: "/json", BodyType: "json", Body: tc.body}), ExportOptions{IncludeExamples: examples})
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("JSON budget: want %q, got %v", tc.want, err)
			}
		}
	}
	for _, format := range []string{"json", "yaml"} {
		large := make([]Request, 9)
		for i := range large {
			large[i] = Request{URL: fmt.Sprintf("/large%d", i), Method: "POST", BodyType: "text", Body: body}
		}
		if result, err := exportOpenAPI(exportTestProject(large...), ExportOptions{Format: format, IncludeExamples: true}); err == nil || !strings.Contains(err.Error(), "8 MiB") || result.Content != "" {
			t.Fatalf("missing %s output size limit: %v", format, err)
		}
	}
	largeName := Project{Name: strings.Repeat("x", 32<<20+1)}
	if _, err := exportOpenAPI(largeName, ExportOptions{}); err == nil {
		t.Fatal("missing aggregate input limit")
	}
	if _, err := exportOpenAPI(exportTestProject(Request{URL: "/rows", Params: make([]KV, 100001)}), ExportOptions{}); err == nil {
		t.Fatal("missing row count limit")
	}
}

func TestExportAdditionalInputBudgets(t *testing.T) {
	for _, raw := range []string{"/" + strings.Repeat("x", 64<<10), "/?" + strings.Repeat("x=1&", 10000)} {
		if _, err := exportOpenAPI(exportTestProject(Request{URL: raw}), ExportOptions{}); err == nil {
			t.Fatal("missing URL parser budget")
		}
	}
	rows := make([]KV, 10000)
	for i := range rows {
		rows[i] = KV{Enabled: true, Key: fmt.Sprintf("f%d", i)}
	}
	if _, err := exportOpenAPI(exportTestProject(Request{URL: "/form", BodyType: "form-data", Params: rows}), ExportOptions{}); err == nil || !strings.Contains(err.Error(), "10000 nodes") {
		t.Fatal("missing form structure budget")
	}
}
