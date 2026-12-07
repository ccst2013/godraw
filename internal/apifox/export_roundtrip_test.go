package apifox

import (
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"testing"
)

func TestExportImportRoundTrip(t *testing.T) {
	svc := isolatedService(t)
	p := Project{ID: "roundtrip", Name: "多服务", Folders: []Folder{{ID: "f", Name: "Example", Requests: []Request{
		{ID: "r1", Name: "get", Method: "GET", URL: "https://one.example/v1/items", BodyType: "none", Params: []KV{{Key: "q", Value: "hello", Enabled: true}}, Headers: []KV{{Key: "X-Language", Value: "zh", Enabled: true}}},
		{ID: "r2", Name: "create", Method: "POST", URL: "https://two.example/v2/items", BodyType: "json", Body: `{"id":7,"name":"demo","ok":true}`},
		{ID: "r3", Name: "text", Method: "PUT", URL: "https://one.example/v1/text", BodyType: "text", Body: "hello world"},
		{ID: "r4", Name: "form", Method: "POST", URL: "https://one.example/form", BodyType: "form-urlencoded", Params: []KV{{Key: "title", Value: "book", Enabled: true}}},
	}}}}
	before, _ := json.Marshal(p)
	for _, format := range []string{"json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			result, err := svc.ExportSpec(p, ExportOptions{Format: format, IncludeExamples: true})
			if err != nil {
				t.Fatal(err)
			}
			folders, err := ImportOpenAPI(result.Content)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]Request{}
			for _, f := range folders {
				for _, r := range f.Requests {
					got[r.Name] = r
				}
			}
			if len(got) != 4 {
				t.Fatalf("count=%d", len(got))
			}
			for _, r := range p.Folders[0].Requests {
				restored := got[r.Name]
				if restored.Method != r.Method || restored.URL != r.URL || restored.BodyType != r.BodyType {
					t.Errorf("%s: want %+v got %+v", r.Name, r, restored)
				}
			}
			if got["get"].QueryParams[0].Value != "hello" {
				t.Error("query example lost")
			}
			if got["form"].FormFields[0].Value != "book" {
				t.Error("form example lost")
			}
			if got["text"].Body != "hello world" {
				t.Error("text example lost")
			}
			var body any
			if err := json.Unmarshal([]byte(got["create"].Body), &body); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(body, map[string]any{"id": float64(7), "name": "demo", "ok": true}) {
				t.Fatalf("body=%v", body)
			}
			// Exporting a snapshot must not create a project file.
			if _, err := os.Stat(svc.StoragePath()); !os.IsNotExist(err) {
				t.Fatalf("export touched store: %v", err)
			}
		})
	}
	after, _ := json.Marshal(p)
	if string(before) != string(after) {
		t.Fatal("input mutated")
	}
}

func TestExportDefaultProjectReimportCount(t *testing.T) {
	svc := isolatedService(t)
	p := defaultProject()
	for _, format := range []string{"json", "yaml"} {
		result, err := svc.ExportSpec(p, ExportOptions{Format: format})
		if err != nil {
			t.Fatal(err)
		}
		folders, err := ImportOpenAPI(result.Content)
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, f := range folders {
			for _, r := range f.Requests {
				names = append(names, r.Name)
			}
		}
		sort.Strings(names)
		if len(names) != 3 {
			t.Fatalf("names=%v", names)
		}
	}
}
