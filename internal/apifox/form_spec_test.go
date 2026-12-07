package apifox

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func formSpecRequest(rows ...KV) Request {
	return Request{Method: "POST", URL: "/form", BodyType: "form-data", ParameterVersion: currentParameterVersion, FormFields: rows}
}

func formSpecImport(t *testing.T, content string) Request {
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

func formSpecFields(rows []KV) map[string]KV {
	out := map[string]KV{}
	for _, row := range rows {
		out[row.Key] = row
	}
	return out
}

func TestFormSpecTypedRoundTrip(t *testing.T) {
	rows := []KV{
		{Enabled: true, Key: "text", Value: "001"},
		{Enabled: true, Key: "explicit", Type: "string", Value: "false"},
		{Enabled: true, Key: "count", Type: "integer", Value: "9007199254740993"},
		{Enabled: true, Key: "huge", Type: "integer", Value: "123456789012345678901234567890"},
		{Enabled: true, Key: "ratio", Type: "number", Value: "0.123456789012345678901234567890"},
		{Enabled: true, Key: "exponent", Type: "number", Value: "1e400"},
		{Enabled: true, Key: "enabled", Type: "boolean", Value: "false"},
		{Enabled: true, Key: "settings", Type: "object", Value: `{"count":9007199254740993,"ok":true}`, Desc: "Settings"},
		{Enabled: true, Key: "choices", Type: "array", Value: `[false,2.5,{"label":"a"}]`},
	}
	for _, kind := range []string{"form-data", "form-urlencoded"} {
		for _, format := range []string{"json", "yaml"} {
			t.Run(kind+"/"+format, func(t *testing.T) {
				req := formSpecRequest(append([]KV{}, rows...)...)
				req.BodyType = kind
				media := "application/x-www-form-urlencoded"
				if kind == "form-data" {
					media = "multipart/form-data"
					req.FormFields = append(req.FormFields, KV{Enabled: true, Key: "attachment", Type: "file"})
				}
				// No generic YAML decoding here: it would itself round large numbers.
				result, err := exportOpenAPI(exportTestProject(req), ExportOptions{Format: format, IncludeExamples: true})
				if err != nil {
					t.Fatal(err)
				}
				restored := formSpecImport(t, result.Content)
				if restored.BodyType != kind || restored.ParameterVersion != currentParameterVersion || len(restored.QueryParams) != 0 {
					t.Fatal("form placement or parameter version changed")
				}
				fields := formSpecFields(restored.FormFields)
				for _, want := range req.FormFields {
					if want.Type == "" {
						want.Type = "string"
					}
					if got := fields[want.Key]; !reflect.DeepEqual(got, want) {
						t.Errorf("%s: got %+v, want %+v", want.Key, got, want)
					}
				}
				if format != "json" {
					return
				}
				decoded, err := exportDecodeJSON(result.Content)
				if err != nil {
					t.Fatal(err)
				}
				entry := exportTestAt(t, decoded, "paths", "/form", "post", "requestBody", "content", media)
				properties := exportTestMap(t, exportTestAt(t, entry, "schema", "properties"))
				for _, row := range req.FormFields {
					want := exportObject{"type": row.Type}
					switch row.Type {
					case "":
						want["type"] = "string"
					case "array":
						want["items"] = exportObject{}
					case "file":
						want["type"], want["format"] = "string", "binary"
					}
					if row.Desc != "" {
						want["description"] = row.Desc
					}
					if !reflect.DeepEqual(properties[row.Key], want) {
						t.Errorf("%s: inferred an extra contract or lost declared type", row.Key)
					}
				}
				values := exportTestMap(t, exportTestAt(t, entry, "example"))
				if values["enabled"] != false || values["text"] != "001" || values["explicit"] != "false" || values["huge"] != json.Number(rows[3].Value) {
					t.Fatal("form examples did not retain their types and precision")
				}
			})
		}
	}
}

func TestFormSpecFilePrivacy(t *testing.T) {
	file := &FormFile{ID: "PRIVATE_FILE_ID", Name: "PRIVATE_FILE_NAME", Size: 987654321, ContentType: "application/x-private-content-type"}
	req := formSpecRequest(
		KV{Enabled: true, Key: "attachment", Value: "OLD_BINARY_EXAMPLE"},
		KV{Enabled: true, Key: "attachment", Type: "file", File: file, Value: "/private/LOCAL_FILE_PATH_AND_BYTES"},
		KV{Enabled: true, Key: "password", Type: "file", File: file, Value: "BINARY_PASSWORD_VALUE"},
		KV{Enabled: true, Key: "unselected", Type: "file"},
		KV{Enabled: true, Key: "text", Value: "hello", File: file},
		KV{Key: "disabled", Type: "file", File: file},
	)
	before, _ := json.Marshal(req)
	for _, format := range []string{"json", "yaml"} {
		for _, examples := range []bool{false, true} {
			result, doc := exportTestRun(t, exportTestProject(req), ExportOptions{Format: format, IncludeExamples: examples})
			exportTestAbsent(t, result, file.ID, file.Name, "987654321", file.ContentType, "LOCAL_FILE_PATH_AND_BYTES", "OLD_BINARY_EXAMPLE", "BINARY_PASSWORD_VALUE", "disabled")
			entry := exportTestAt(t, doc, "paths", "/form", "post", "requestBody", "content", "multipart/form-data")
			for _, key := range []string{"attachment", "password", "unselected"} {
				property := exportTestAt(t, entry, "schema", "properties", key)
				if !reflect.DeepEqual(property, exportObject{"type": "string", "format": "binary"}) {
					t.Fatal("binary schema must contain no file metadata")
				}
			}
			if examples {
				if !reflect.DeepEqual(exportTestAt(t, entry, "example"), exportObject{"text": "hello"}) {
					t.Fatal("binary example was included")
				}
			} else {
				exportTestNoExamples(t, doc)
			}
			imported := formSpecFields(formSpecImport(t, result.Content).FormFields)
			for _, key := range []string{"attachment", "password", "unselected"} {
				if row := imported[key]; row.Type != "file" || row.File != nil || row.Value != "" {
					t.Fatal("imported file must need user selection")
				}
			}
		}
	}
	after, _ := json.Marshal(req)
	if string(before) != string(after) {
		t.Fatal("export mutated source file references")
	}
	req.BodyType = "form-urlencoded"
	for _, examples := range []bool{false, true} {
		if _, err := exportOpenAPI(exportTestProject(req), ExportOptions{IncludeExamples: examples}); err == nil || !strings.Contains(err.Error(), "multipart") {
			t.Fatal("urlencoded file must be rejected")
		}
	}
}

func TestFormSpecNestedSensitiveExamples(t *testing.T) {
	req := formSpecRequest(
		KV{Enabled: true, Key: "settings", Type: "object", Value: `{"password":"NESTED_PASSWORD","nested":{"token":1234567,"ok":true},"safe":"visible"}`},
		KV{Enabled: true, Key: "entries", Type: "array", Value: `[{"token":{"password":"ARRAY_SECRET","enabled":true,"count":7654321}},"ordinary"]`},
		KV{Enabled: true, Key: "api_key", Type: "object", Value: `{"safe":"WHOLE_FIELD_SECRET"}`},
	)
	for _, format := range []string{"json", "yaml"} {
		result, doc := exportTestRun(t, exportTestProject(req), ExportOptions{Format: format, IncludeExamples: true})
		exportTestAbsent(t, result, "NESTED_PASSWORD", "1234567", "ARRAY_SECRET", "7654321", "WHOLE_FIELD_SECRET")
		exportTestWarning(t, result, "sensitive JSON")
		entry := exportTestAt(t, doc, "paths", "/form", "post", "requestBody", "content", "multipart/form-data")
		values := exportTestMap(t, exportTestAt(t, entry, "example"))
		if _, ok := values["api_key"]; ok {
			t.Fatal("sensitive whole-field example was not omitted")
		}
		if exportTestAt(t, values, "settings", "password") != "[REDACTED]" || exportTestAt(t, values, "settings", "safe") != "visible" {
			t.Fatal("incorrect nested redaction")
		}
		imported := formSpecFields(formSpecImport(t, result.Content).FormFields)
		if imported["entries"].Value != `[{"token":{"count":0,"enabled":false,"password":"[REDACTED]"}},"ordinary"]` {
			t.Fatal("sensitive descendants did not retain sanitized scalar types")
		}
	}
}

func TestFormSpecExamplesValidationAndTemplates(t *testing.T) {
	for _, kind := range []string{"integer", "number", "boolean", "object", "array"} {
		t.Run(kind, func(t *testing.T) {
			req := formSpecRequest(KV{Enabled: true, Key: "field", Type: kind, Value: "{{ runtime_value }}"})
			for _, examples := range []bool{false, true} {
				result, doc := exportTestRun(t, exportTestProject(req), ExportOptions{IncludeExamples: examples})
				entry := exportTestAt(t, doc, "paths", "/form", "post", "requestBody", "content", "multipart/form-data")
				if exportTestAt(t, entry, "schema", "properties", "field", "type") != kind {
					t.Fatal("template changed declared type")
				}
				if examples {
					exportTestWarning(t, result, "unresolved template")
					if len(exportTestMap(t, exportTestAt(t, entry, "example"))) != 0 {
						t.Fatal("unresolved example was included")
					}
				} else {
					exportTestNoExamples(t, doc)
				}
			}
		})
	}
	for _, tc := range []struct{ kind, value string }{
		{"integer", "1.5"}, {"integer", "01"}, {"number", "NaN"}, {"number", "1 2"},
		{"boolean", "1"}, {"object", "[]"}, {"array", "{}"}, {"object", `{"x":1,"x":2}`},
	} {
		req := formSpecRequest(KV{Enabled: true, Key: "field", Type: tc.kind, Value: tc.value})
		if _, err := exportOpenAPI(exportTestProject(req), ExportOptions{IncludeExamples: true}); err == nil {
			t.Errorf("accepted invalid %s example", tc.kind)
		}
		// A schema-only export never casts sample values.
		if _, err := exportOpenAPI(exportTestProject(req), ExportOptions{}); err != nil {
			t.Errorf("schema-only export tried to cast %s: %v", tc.kind, err)
		}
	}
	if _, err := exportOpenAPI(exportTestProject(formSpecRequest(KV{Enabled: true, Key: "field", Type: "unknown"})), ExportOptions{}); err == nil {
		t.Fatal("unknown declared type accepted")
	}
}

func TestFormSpecExampleBudgets(t *testing.T) {
	for _, tc := range []struct {
		rows []KV
		want string
	}{
		{[]KV{{Enabled: true, Key: "deep", Type: "array", Value: strings.Repeat("[", 31) + "0" + strings.Repeat("]", 31)}}, "depth 32"},
		{[]KV{
			{Enabled: true, Key: "one", Type: "array", Value: "[" + strings.Repeat("0,", 4999) + "0]"},
			{Enabled: true, Key: "two", Type: "array", Value: "[" + strings.Repeat("0,", 4999) + "0]"},
		}, "10000 nodes"},
		{[]KV{{Enabled: true, Key: "big", Type: "object", Value: `{"x":"` + strings.Repeat("x", 1<<20) + `"}`}}, "1 MiB"},
	} {
		if _, err := exportOpenAPI(exportTestProject(formSpecRequest(tc.rows...)), ExportOptions{IncludeExamples: true}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("want %s budget error, got %v", tc.want, err)
		}
	}
}

func TestFormSpecImportRefsAndExamples(t *testing.T) {
	const spec = `openapi: 3.0.3
info: {title: Forms, version: "1"}
paths:
  /form:
    post:
      parameters:
        - {in: query, name: count, schema: {type: integer, example: 7}}
        - {in: header, name: X-Flag, schema: {type: boolean, example: false}}
      requestBody:
        content:
          multipart/form-data:
            schema: {$ref: '#/components/schemas/Form'}
components:
  schemas:
    Form:
      type: object
      properties:
        count: {$ref: '#/components/schemas/Count'}
        settings: {type: object, example: {ok: true, count: 2}}
        entries: {type: array, items: {}, example: [1, false, {title: book}]}
        attachment: {$ref: '#/components/schemas/Binary'}
        loop: {$ref: '#/components/schemas/Loop'}
      example: {count: 42, attachment: {id: PRIVATE_ID, name: /private/path, size: 123, contentType: private/type}}
    Count: {type: integer, example: 7}
    Binary: {type: string, format: binary, example: /private/schema-path}
    Loop: {$ref: '#/components/schemas/Loop'}
`
	req := formSpecImport(t, spec)
	fields := formSpecFields(req.FormFields)
	for key, want := range map[string]KV{
		"count":      {Enabled: true, Key: "count", Type: "integer", Value: "42"},
		"settings":   {Enabled: true, Key: "settings", Type: "object", Value: `{"count":2,"ok":true}`},
		"entries":    {Enabled: true, Key: "entries", Type: "array", Value: `[1,false,{"title":"book"}]`},
		"attachment": {Enabled: true, Key: "attachment", Type: "file"},
		"loop":       {Enabled: true, Key: "loop", Type: "string"},
	} {
		if got := fields[key]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", key, got, want)
		}
	}
	if len(req.QueryParams) != 1 || req.QueryParams[0].Type != "" || req.QueryParams[0].Value != "7" || req.Headers[0].Type != "" || req.Headers[0].Value != "false" {
		t.Fatal("query/header types changed")
	}
	urlencoded := formSpecFields(formSpecImport(t, strings.ReplaceAll(spec, "multipart/form-data", "application/x-www-form-urlencoded")).FormFields)
	if row := urlencoded["attachment"]; row.Type != "string" || row.File != nil || row.Value != "" {
		t.Fatal("urlencoded binary must not import as a file or a local path")
	}
}

func TestFormSpecSwaggerFormData(t *testing.T) {
	const spec = `swagger: "2.0"
info: {title: Forms, version: "1"}
consumes: [multipart/form-data]
paths:
  /form:
    post:
      parameters:
        - {in: formData, name: attachment, type: file, example: /private/path}
        - {in: formData, name: count, type: integer, example: 42}
        - {in: formData, name: enabled, type: boolean, example: false}
        - {in: formData, name: text, type: string, example: hello}
        - {in: query, name: q, type: string, example: search}
`
	for _, content := range []string{spec, strings.ReplaceAll(spec, "consumes: [multipart/form-data]\n", "")} {
		req := formSpecImport(t, content)
		fields := formSpecFields(req.FormFields)
		if req.BodyType != "form-data" || len(fields) != 4 || fields["attachment"].Type != "file" || fields["attachment"].File != nil || fields["attachment"].Value != "" {
			t.Fatal("Swagger file formData not imported safely")
		}
		if fields["count"].Type != "integer" || fields["count"].Value != "42" || fields["enabled"].Value != "false" || fields["text"].Value != "hello" || len(req.QueryParams) != 1 {
			t.Fatal("Swagger formData scalar examples not imported")
		}
	}
	urlencoded := strings.ReplaceAll(spec, "multipart/form-data", "application/x-www-form-urlencoded")
	req := formSpecImport(t, urlencoded)
	if req.BodyType != "form-urlencoded" || formSpecFields(req.FormFields)["attachment"].Type == "file" {
		t.Fatal("Swagger file imported outside multipart")
	}
}

func TestFormSpecQueryHeaderTypesUnchanged(t *testing.T) {
	req := Request{Method: "GET", URL: "/form", ParameterVersion: currentParameterVersion,
		QueryParams: []KV{{Enabled: true, Key: "count", Type: "integer", Value: "42"}},
		Headers:     []KV{{Enabled: true, Key: "X-Flag", Type: "boolean", Value: "false"}},
	}
	_, doc := exportTestRun(t, exportTestProject(req), ExportOptions{IncludeExamples: true})
	op := exportTestAt(t, doc, "paths", "/form", "get")
	for _, tc := range []struct{ location, name, value string }{{"query", "count", "42"}, {"header", "X-Flag", "false"}} {
		p := exportTestParam(t, op, tc.location, tc.name)
		if exportTestAt(t, p, "schema", "type") != "string" || p["example"] != tc.value {
			t.Fatal("non-form row was exported with a typed schema/example")
		}
	}
}

func TestFormSpecYAMLNumbersAliasesAndBounds(t *testing.T) {
	const spec = `openapi: 3.0.3
info: {title: Forms, version: "1"}
paths:
  /form:
    post:
      requestBody:
        content:
          multipart/form-data:
            schema:
              type: object
              properties:
                first: &number {type: number, example: !!float 1e400}
                alias: *number
                merged:
                  <<: *number
                  example: 0.12345678901234567890
`
	fields := formSpecFields(formSpecImport(t, spec).FormFields)
	for key, want := range map[string]string{"first": "1e400", "alias": "1e400", "merged": "0.12345678901234567890"} {
		if row := fields[key]; row.Type != "number" || row.Value != want {
			t.Errorf("YAML alias/merge lost precision for %s", key)
		}
	}
	for _, bad := range []string{
		"paths: {/form: {post: &cycle {example: *cycle}}}",
		"paths: {/form: {post: {summary: one, summary: two}}}",
	} {
		if _, err := ImportOpenAPI(bad); err == nil {
			t.Fatal("cyclic or duplicate YAML mapping accepted")
		}
	}
}

func TestFormSpecSchemaOnlyImport(t *testing.T) {
	req := formSpecRequest()
	for _, kind := range []string{"string", "integer", "number", "boolean", "object", "array", "file"} {
		req.FormFields = append(req.FormFields, KV{Enabled: true, Key: kind, Type: kind})
	}
	result, err := exportOpenAPI(exportTestProject(req), ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range formSpecImport(t, result.Content).FormFields {
		if row.Type != row.Key || row.File != nil {
			t.Fatal("schema-only import lost a declared type")
		}
		if row.Type == "file" {
			if row.Value != "" {
				t.Fatal("schema-only file import needs an empty value")
			}
		} else if _, err := FormFieldText(row.Type, row.Value); err != nil {
			t.Errorf("schema-only import produced invalid %s placeholder", row.Type)
		}
	}
}

func TestFormSpecPreservesIndependentQuery(t *testing.T) {
	for _, mode := range []string{"form-urlencoded", "form-data"} {
		req := formSpecRequest(KV{Enabled: true, Key: "body-only", Type: "string", Value: "text"})
		req.BodyType = mode
		req.QueryParams = []KV{{Enabled: true, Key: "upload_id", Value: "123"}}
		result, doc := exportTestRun(t, exportTestProject(req), ExportOptions{IncludeExamples: true})
		op := exportTestAt(t, doc, "paths", "/form", "post")
		p := exportTestParam(t, op, "query", "upload_id")
		if p["example"] != "123" {
			t.Fatal(p)
		}
		imported := formSpecImport(t, result.Content)
		if len(imported.QueryParams) != 1 || imported.QueryParams[0].Key != "upload_id" || imported.QueryParams[0].Value != "123" {
			t.Fatal(imported.QueryParams)
		}
		if len(imported.FormFields) != 1 || imported.FormFields[0].Key != "body-only" {
			t.Fatal(imported.FormFields)
		}
	}
}
