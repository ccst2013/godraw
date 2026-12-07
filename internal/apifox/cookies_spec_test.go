package apifox

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func cookiesSpecImport(t *testing.T, content string) Request {
	t.Helper()
	folders, err := ImportOpenAPI(content)
	if err != nil {
		t.Fatal(err)
	}
	if len(folders) != 1 || len(folders[0].Requests) != 1 {
		t.Fatal("expected one imported request")
	}
	return folders[0].Requests[0]
}

func TestCookiesSpecExportPrivacyAndRoundTrip(t *testing.T) {
	req := Request{URL: "/cookies", Method: "GET", ParameterVersion: 2, Cookies: []KV{
		{Enabled: true, Key: "sid", Value: "FIRST_COOKIE_SECRET", Desc: "first"},
		{Enabled: true, Key: "sid", Value: "LAST_COOKIE_SECRET", Desc: "last description", Type: "integer"},
		{Enabled: true, Key: "SID", Value: "CASE_COOKIE_SECRET"},
		{Enabled: true, Key: "preference", Value: "{{VARIABLE_COOKIE_SECRET}}", Desc: "Preference"},
		{Enabled: true, Key: "empty"},
		{Key: "disabled", Value: "DISABLED_COOKIE_SECRET"},
		{Enabled: true, Value: "EMPTY_KEY_COOKIE_SECRET"},
	}, Headers: []KV{{Enabled: true, Key: "Cookie", Value: "legacy=RAW_COOKIE_SECRET"}}}
	p := exportTestProject(req)
	p.Environments = []Environment{{ID: "private", Variables: []KV{{Enabled: true, Key: "VARIABLE_COOKIE_SECRET", Value: "RESOLVED_ENV_SECRET"}, {Enabled: true, Key: "bad", Value: "\xff"}}}}
	p.ActiveEnvID = "private"
	before, _ := json.Marshal(p)
	for _, format := range []string{"json", "yaml"} {
		for _, examples := range []bool{false, true} {
			t.Run(format+map[bool]string{false: "/schema", true: "/examples"}[examples], func(t *testing.T) {
				result, doc := exportTestRun(t, p, ExportOptions{Format: format, IncludeExamples: examples})
				for _, secret := range []string{"FIRST_COOKIE_SECRET", "LAST_COOKIE_SECRET", "CASE_COOKIE_SECRET", "VARIABLE_COOKIE_SECRET", "DISABLED_COOKIE_SECRET", "EMPTY_KEY_COOKIE_SECRET", "RAW_COOKIE_SECRET", "RESOLVED_ENV_SECRET"} {
					if strings.Contains(result.Content+strings.Join(result.Warnings, " "), secret) {
						t.Fatal("export exposed a cookie or environment value")
					}
				}
				exportTestNoExamples(t, doc)
				exportTestWarning(t, result, "schema-only")
				exportTestWarning(t, result, "Duplicate cookie")
				parameters, ok := exportTestAt(t, doc, "paths", "/cookies", "get", "parameters").([]any)
				if !ok || len(parameters) != 4 {
					t.Fatal("disabled / blank / duplicate / raw cookies were not handled correctly")
				}
				want := map[string]string{"sid": "last description", "SID": "", "preference": "Preference", "empty": ""}
				for _, raw := range parameters {
					param := exportTestMap(t, raw)
					name, _ := param["name"].(string)
					desc, exists := want[name]
					if !exists {
						t.Fatal("unexpected cookie parameter")
					}
					expected := exportObject{"name": name, "in": "cookie", "schema": exportObject{"type": "string"}}
					if desc != "" {
						expected["description"] = desc
					}
					if !reflect.DeepEqual(param, expected) {
						t.Fatal("cookie schema includes extra contract or lost metadata")
					}
				}
				imported := cookiesSpecImport(t, result.Content)
				if len(imported.Cookies) != 4 || len(imported.Headers)+len(imported.QueryParams)+len(imported.FormFields) != 0 {
					t.Fatal("schema roundtrip did not isolate cookies")
				}
				for _, row := range imported.Cookies {
					if !row.Enabled || row.Value != "" || row.Desc != want[row.Key] {
						t.Fatal("schema-only roundtrip invented a value or lost description")
					}
				}
			})
		}
	}
	after, _ := json.Marshal(p)
	if string(before) != string(after) {
		t.Fatal("export modified original cookie rows")
	}
}

func TestCookiesSpecInvalidNamesAreSafe(t *testing.T) {
	for _, key := range []string{"{{PRIVATE_VARIABLE_NAME}}", "NAME_SECRET bad", "NAME_SECRET\r\nInjected", "NAME_SECRET;", "NAME_SECRET中文"} {
		p := exportTestProject(Request{URL: "/cookies", Cookies: []KV{{}, {Enabled: true, Key: key, Value: "COOKIE_VALUE_SECRET"}}})
		p.Environments = []Environment{{ID: "active", Variables: []KV{{Enabled: true, Key: "PRIVATE_VARIABLE_NAME", Value: "validButMustNotResolve"}}}}
		p.ActiveEnvID = "active"
		for _, format := range []string{"json", "yaml"} {
			result, err := exportOpenAPI(p, ExportOptions{Format: format, IncludeExamples: true})
			if err == nil || !strings.Contains(err.Error(), "cookie row 2") || result.Content != "" {
				t.Fatal("invalid / templated cookie name not safely rejected", err)
			}
			if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "PRIVATE_VARIABLE_NAME") || strings.Contains(err.Error(), "validButMustNotResolve") {
				t.Fatal("export error disclosed input or environment")
			}
		}
	}
}

func TestCookiesSpecImportInlineExamplesAndLocations(t *testing.T) {
	const document = `{"openapi":"3.0.3","servers":[{"url":"http://127.0.0.1"}],"paths":{"/cookies":{"parameters":[{"name":"pathLevel","in":"cookie","example":"not inherited"}],"get":{"parameters":[
		{"name":"same","in":"query","example":"query"},
		{"name":"same","in":"header","example":"header"},
		{"name":"same","in":"cookie","description":"cookie description","example":"cookie","schema":{"type":"string","example":"lower priority"}},
		{"name":"fromSchema","in":"cookie","schema":{"type":"string","example":"schema-example"}},
		{"name":"number","in":"cookie","example":9007199254740993},
		{"name":"boolean","in":"cookie","example":false},
		{"name":"empty","in":"cookie","example":"","schema":{"example":"must-not-win"}},
		{"name":"noExample","in":"cookie","required":true,"schema":{"type":"number"}},
		{"$ref":"#/components/parameters/ignored"}
	]}}}}`
	var doc map[string]any
	if err := json.Unmarshal([]byte(document), &doc); err != nil {
		t.Fatal(err)
	}
	// Keep the large integer exact when producing the YAML fixture too.
	parameters := doc["paths"].(map[string]any)["/cookies"].(map[string]any)["get"].(map[string]any)["parameters"].([]any)
	parameters[4].(map[string]any)["example"] = int64(9007199254740993)
	yamlDoc, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{document, string(yamlDoc)} {
		req := cookiesSpecImport(t, content)
		want := []KV{
			{Enabled: true, Key: "same", Value: "cookie", Desc: "cookie description"},
			{Enabled: true, Key: "fromSchema", Value: "schema-example"},
			{Enabled: true, Key: "number", Value: "9007199254740993"},
			{Enabled: true, Key: "boolean", Value: "false"},
			{Enabled: true, Key: "empty"},
			{Enabled: true, Key: "noExample"},
		}
		if !reflect.DeepEqual(req.Cookies, want) || req.ParameterVersion != 2 || len(req.QueryParams) != 1 || req.QueryParams[0].Value != "query" || len(req.Headers) != 1 || req.Headers[0].Value != "header" || len(req.FormFields) != 0 {
			t.Fatal("inline cookie import lost examples/description or mixed locations")
		}
	}
	for _, version := range []string{`"swagger":"2.0"`, `"openapi":"2.0"`, `"openapi":"3.0.3","swagger":"2.0"`} {
		content := strings.Replace(document, `"openapi":"3.0.3"`, version, 1)
		if req := cookiesSpecImport(t, content); len(req.Cookies) != 0 || len(req.QueryParams) != 1 || len(req.Headers) != 1 {
			t.Fatal("invented Swagger 2 cookie support or broke query/header import")
		}
	}
}

func TestCookiesSpecInputBudgets(t *testing.T) {
	// All rows, including disabled / unnamed cookies, count toward aggregate input.
	r := Request{URL: "/cookies", Cookies: make([]KV, exportMaxRows-1)}
	if _, err := exportCheckInput(exportTestProject(r)); err != nil {
		t.Fatal("exact row budget rejected", err)
	}
	r.Headers = []KV{{}}
	if _, err := exportCheckInput(exportTestProject(r)); err == nil {
		t.Fatal("cookies excluded from aggregate input row budget")
	}
	// Byte accounting also covers values which will never be emitted as examples.
	for _, field := range []string{"value", "name", "description"} {
		row := KV{}
		switch field {
		case "value":
			row.Value = strings.Repeat("s", exportMaxInput)
		case "name":
			row.Key = strings.Repeat("s", exportMaxInput)
		case "description":
			row.Desc = strings.Repeat("s", exportMaxInput)
		}
		for _, examples := range []bool{false, true} {
			result, err := exportOpenAPI(exportTestProject(Request{URL: "/cookies", Cookies: []KV{row}}), ExportOptions{IncludeExamples: examples})
			if err == nil || result.Content != "" || !strings.Contains(err.Error(), "32 MiB") {
				t.Fatal("cookie field excluded from byte budget", field, err)
			}
		}
	}
	if _, err := exportCheckInput(exportTestProject(Request{Cookies: []KV{{Value: "\xff"}}})); err == nil {
		t.Fatal("invalid cookie input UTF-8 bypassed input validation")
	}
}
