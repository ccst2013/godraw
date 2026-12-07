package apifox

import (
	"context"
	"io"
	"mime"
	"mime/multipart"
	"strings"
	"testing"
)

func TestFormFieldTextTypesAndPrecision(t *testing.T) {
	valid := []struct{ kind, value, want string }{
		{"", "  legacy \n", "  legacy \n"}, {"string", "", ""},
		{"integer", "-0", "-0"}, {"integer", "900719925474099312345678901234567890", "900719925474099312345678901234567890"},
		{"number", "-12345678901234567890.12345678901234567890e+9999", "-12345678901234567890.12345678901234567890e+9999"},
		{"number", "1e-9999", "1e-9999"}, {"boolean", " TRUE ", "true"}, {"boolean", "False", "false"},
		{"object", ` { "n": 9007199254740993, "n": 1.234567890123456789, "a": [true,null] } `, `{"n":9007199254740993,"n":1.234567890123456789,"a":[true,null]}`},
		{"array", "[ 1e9999, { \"a\": \"空\" }, false ]", `[1e9999,{"a":"空"},false]`},
	}
	for _, tc := range valid {
		got, err := FormFieldText(tc.kind, tc.value)
		if err != nil || got != tc.want {
			t.Errorf("%s %q => %q, %v; want %q", tc.kind, tc.value, got, err, tc.want)
		}
	}
	invalid := map[string][]string{
		"integer": {"", " ", "+1", "01", "-01", "1.0", "1e2", "--1", "NaN", "1 2", "١"},
		"number":  {"", "+1", "01", "-01", ".1", "1.", "1e", "Infinity", "-Inf", "NaN", "1_000", "0x1", "1 2"},
		"boolean": {"", "1", "0", "yes", "null"},
		"object":  {"", "null", "[]", `{"a":NaN}`, `{} {}`, `{"a":1`, "{]"},
		"array":   {"", "null", "{}", "[01]", "[1,]", "[] []", "["},
		"file":    {"/tmp/file"}, "date": {"2026-01-01"},
	}
	for kind, values := range invalid {
		for _, value := range values {
			if _, err := FormFieldText(kind, value); err == nil {
				t.Errorf("accepted %s %q", kind, value)
			}
		}
	}
}

func TestFormJSONAndTextLimits(t *testing.T) {
	for _, depth := range []int{32, 33} {
		_, err := FormFieldText("array", strings.Repeat("[", depth)+strings.Repeat("]", depth))
		if (err == nil) != (depth == 32) {
			t.Errorf("depth %d err=%v", depth, err)
		}
	}
	for _, count := range []int{9999, 10000} {
		_, err := FormFieldText("array", "["+strings.Repeat("0,", count-1)+"0]")
		if (err == nil) != (count == 9999) {
			t.Errorf("nodes %d err=%v", count+1, err)
		}
	}
	if _, err := FormFieldText("string", strings.Repeat("x", maxFormTextBytes+1)); err == nil {
		t.Fatal("text limit not enforced")
	}
}

func TestTypedFormOrderSubstitutionAndDisabled(t *testing.T) {
	rows := []KV{
		{Enabled: true, Key: "z", Value: "{{precise}}", Type: "integer"},
		{Enabled: true, Key: "a", Value: "FALSE", Type: "boolean"},
		{Enabled: true, Key: "z", Value: `{ "n": {{precise}} }`, Type: "object"},
		{Enabled: false, Key: "bad", Value: "{{missing}}", Type: "integer"},
		{Enabled: true, Key: "", Type: "array"},
		{Enabled: false, Key: "file", Type: "file"},
	}
	vars := map[string]string{"precise": "9007199254740993"}
	for _, kind := range []string{"form-urlencoded", "form-data"} {
		t.Run(kind, func(t *testing.T) {
			r, preview, err := prepareRequest(context.Background(), Request{URL: "http://127.0.0.1/", Method: "POST", BodyType: kind, FormFields: rows}, vars)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			if string(body) != preview {
				t.Fatal("text-only preview differs")
			}
			if kind == "form-urlencoded" {
				if preview != "z=9007199254740993&a=false&z=%7B%22n%22%3A9007199254740993%7D" {
					t.Fatal(preview)
				}
			} else {
				_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
				mr := multipart.NewReader(strings.NewReader(preview), params["boundary"])
				for i, want := range []string{"9007199254740993", "false", `{"n":9007199254740993}`} {
					part, err := mr.NextPart()
					if err != nil {
						t.Fatal(err)
					}
					got, _ := io.ReadAll(part)
					if string(got) != want || part.FormName() != rows[i].Key {
						t.Fatalf("part %d %q %q", i, part.FormName(), got)
					}
				}
				if _, err := mr.NextPart(); err != io.EOF {
					t.Fatal("extra field", err)
				}
			}
		})
	}
	for _, kind := range []string{"integer", "number", "boolean", "object", "array"} {
		for _, value := range []string{"", "{{bad}}", "{{missing}}"} {
			_, _, err := prepareRequest(context.Background(), Request{URL: "http://127.0.0.1/", BodyType: "form-urlencoded", FormFields: []KV{{Enabled: true, Key: "k", Type: kind, Value: value}}}, map[string]string{"bad": "not a value"})
			if err == nil {
				t.Fatalf("accepted enabled empty/unresolved %s %q", kind, value)
			}
		}
	}
}

func TestTypedFormEncodingLimitsAndNilStore(t *testing.T) {
	for _, tc := range []struct{ kind, value string }{
		{"form-urlencoded", strings.Repeat("x", maxFormTextBytes)},
		{"form-urlencoded", strings.Repeat("%", (maxFormEncodedBytes/3)+1)},
		{"form-data", strings.Repeat("x", maxFormTextBytes)},
	} {
		_, _, err := prepareRequest(context.Background(), Request{URL: "http://127.0.0.1/", BodyType: tc.kind, FormFields: []KV{{Enabled: true, Key: "k", Value: tc.value}}}, nil)
		if err == nil {
			t.Fatalf("accepted limit %s", tc.kind)
		}
	}
	// Quotes in names double on the wire, while the input remains under 1 MiB.
	rows := make([]KV, 10000)
	for i := range rows {
		rows[i] = KV{Enabled: true, Key: strings.Repeat(`"`, 100)}
	}
	_, _, err := prepareRequest(context.Background(), Request{URL: "http://127.0.0.1/", BodyType: "form-data", FormFields: rows}, nil)
	if err == nil {
		t.Fatal("multipart encoded limit not enforced")
	}
	s := &Service{}
	r := s.Preview(Request{URL: "http://127.0.0.1/", BodyType: "form-data", FormFields: []KV{{Enabled: true, Key: "old", Value: "ok"}}})
	if !r.OK {
		t.Fatal(r.Error)
	}
	if _, err := s.ImportFormFile("x", "", ""); err == nil {
		t.Fatal("nil store accepted attachment")
	}
}

func TestTypedFormNestedObjectSubstitution(t *testing.T) {
	want := `{"user":{"id":9007199254740993}}`
	for _, mode := range []string{"form-urlencoded", "form-data"} {
		for _, input := range []string{want, `{"user":{"id":{{id}}}}`, "{{nested}}"} {
			req := Request{URL: "http://127.0.0.1/", Method: "POST", BodyType: mode, FormFields: []KV{{Enabled: true, Key: "metadata", Type: "object", Value: input}}}
			r, _, err := prepareRequest(context.Background(), req, map[string]string{"id": "9007199254740993", "nested": want})
			if err != nil {
				t.Fatalf("%s %s: %v", mode, input, err)
			}
			if mode == "form-data" {
				err = r.ParseMultipartForm(1 << 20)
			} else {
				err = r.ParseForm()
			}
			r.Body.Close()
			if err != nil || r.PostForm.Get("metadata") != want {
				t.Fatalf("%s: form=%v err=%v", mode, r.PostForm, err)
			}
		}
	}
	for _, input := range []string{"{{missing}}", "{{broken", "{{nested}}"} {
		if _, err := substituteStrict(input, map[string]string{"nested": "{{other}}"}); err == nil {
			t.Fatalf("accepted unresolved %q", input)
		}
	}
}
