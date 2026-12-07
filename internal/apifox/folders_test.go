package apifox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func folderTestStore(t *testing.T) *Store {
	t.Helper()
	t.Setenv("GODRAW_WORKBENCH_DATA_DIR", t.TempDir())
	return folderTestRestart(t)
}

func folderTestRestart(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func folderTestJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func folderTestRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func folderTestWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Include index, backups and unexpected temporary files, not just project.json.
func folderTestDisk(t *testing.T, s *Store) map[string]string {
	t.Helper()
	root := filepath.Dir(s.Path())
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files[rel] = string(folderTestRead(t, path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func folderTestProject() Project {
	return Project{
		ID: "folder-project", Name: "Folder project",
		Folders: []Folder{
			{ID: "root", Name: " 根目录 \n", Requests: []Request{{
				ID: "root-request", Name: "Root request", Method: "GET", URL: "http://127.0.0.1/root",
				Params:  []KV{{Enabled: true, Key: "q", Value: "legacy"}},
				Headers: []KV{{Enabled: true, Key: "X-Test", Value: "preserved"}},
			}}},
			{ID: "child", ParentID: "root", Name: "同名目录", Requests: []Request{{
				ID: "child-request", Name: "Child request", Method: "POST", URL: "http://127.0.0.1/child",
				BodyType: "form-urlencoded", Params: []KV{{Enabled: true, Key: "form", Value: "kept"}},
			}}},
			{ID: "grandchild", ParentID: "child", Name: "同名目录", Requests: []Request{{
				ID: "grandchild-request", Name: "Grandchild request", Method: "GET", URL: "http://127.0.0.1/grandchild",
				ParameterVersion: 2, QueryParams: []KV{{Enabled: true, Key: "marker", Value: "{{marker}}"}},
			}}},
		},
		Environments: []Environment{{ID: "local", Variables: []KV{{Enabled: true, Key: "marker", Value: "local"}}}},
		ActiveEnvID:  "local",
		Scenarios: []TestScenario{{ID: "scenario", Steps: []TestStep{{
			Request: Request{ID: "step", Params: []KV{{Enabled: true, Key: "step", Value: "legacy"}}},
		}}}},
	}
}

func folderTestNormalize(t *testing.T, p Project) Project {
	t.Helper()
	got, err := normalizeProject(p)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func folderTestChain(length int) []Folder {
	folders := make([]Folder, length)
	for i := range folders {
		folders[i] = Folder{ID: fmt.Sprintf("f%d", i)}
		if i > 0 {
			folders[i].ParentID = folders[i-1].ID
		}
	}
	return folders
}

func folderTestInvalidCases() []struct {
	name    string
	folders []Folder
	want    string
} {
	reversed := folderTestChain(33)
	slices.Reverse(reversed)
	return []struct {
		name    string
		folders []Folder
		want    string
	}{
		{"missing-parent", []Folder{{ID: "child", ParentID: "missing"}}, "不存在"},
		{"parent-is-not-trimmed", []Folder{{ID: "root"}, {ID: "child", ParentID: " root "}}, "不存在"},
		{"self-parent", []Folder{{ID: "self", ParentID: "self"}}, "自身"},
		{"two-node-cycle", []Folder{{ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}}, "循环"},
		{"disconnected-cycle", []Folder{{ID: "root"}, {ID: "leaf", ParentID: "root"}, {ID: "a", ParentID: "b"}, {ID: "b", ParentID: "c"}, {ID: "c", ParentID: "a"}}, "循环"},
		{"tail-into-cycle", []Folder{{ID: "tail", ParentID: "a"}, {ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}}, "循环"},
		{"missing-child-id", []Folder{{ID: "root"}, {ParentID: "root"}}, "缺少 id"},
		{"duplicate-parent-id", []Folder{{ID: "root"}, {ID: "root"}, {ID: "root"}, {ID: "child", ParentID: "root"}}, "不唯一"},
		{"child-id-matches-root", []Folder{{ID: "root"}, {ID: "child"}, {ID: "child", ParentID: "root"}}, "重复"},
		{"duplicate-child-id", []Folder{{ID: "r1"}, {ID: "r2"}, {ID: "child", ParentID: "r1"}, {ID: "child", ParentID: "r2"}}, "重复"},
		{"depth-33", folderTestChain(33), "32"},
		{"depth-33-reversed", reversed, "32"},
	}
}

func TestFoldersLegacyJSONCompatibility(t *testing.T) {
	s := folderTestStore(t)
	legacy := []byte(`  {"id":"legacy","name":"Legacy","folders":[{"name":" \n","requests":[{"id":"request","params":[{"enabled":true,"key":"old","value":"kept"}]}]},{"id":"duplicate","name":""},{"id":"duplicate","name":"same"},{"name":"same","parentId":""}],"environments":[]} `)
	folderTestWrite(t, s.Path(), legacy)
	p, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Folders) != 4 || p.Folders[0].ID != "" || p.Folders[0].Name != " \n" || p.Folders[1].ID != p.Folders[2].ID {
		t.Fatalf("legacy folders changed: %+v", p.Folders)
	}
	for _, f := range p.Folders {
		if f.ParentID != "" {
			t.Fatalf("legacy folder acquired parent: %+v", f)
		}
	}
	if p.Folders[0].Requests[0].QueryParams[0].Value != "kept" {
		t.Fatal("legacy request normalization regressed")
	}
	if !bytes.Equal(folderTestRead(t, s.Path()), legacy) {
		t.Fatal("Load rewrote historical bytes")
	}
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(folderTestRead(t, s.Path()), []byte(`"parentId"`)) {
		t.Fatal("root parentId must be omitted")
	}
	if !bytes.Equal(folderTestRead(t, s.Path()+".v1.bak"), legacy) {
		t.Fatal("legacy backup was not preserved")
	}
	got, err := folderTestRestart(t).Load()
	if err != nil || !reflect.DeepEqual(got, p) {
		t.Fatalf("legacy restart changed data: %+v, %v", got, err)
	}
}

func TestFoldersNormalizeDoesNotMutateInput(t *testing.T) {
	for _, mode := range []string{"valid", "bad-hierarchy", "future-request", "future-step"} {
		t.Run(mode, func(t *testing.T) {
			p := folderTestProject()
			switch mode {
			case "bad-hierarchy":
				p.Folders[2].ParentID = "missing"
			case "future-request":
				p.Folders[2].Requests[0].ParameterVersion = 3
			case "future-step":
				p.Scenarios[0].Steps[0].Request.ParameterVersion = 3
			}
			var before Project
			if err := json.Unmarshal(folderTestJSON(t, p), &before); err != nil {
				t.Fatal(err)
			}
			got, err := normalizeProject(p)
			if (err == nil) != (mode == "valid") {
				t.Fatalf("unexpected normalize result: %v", err)
			}
			if !reflect.DeepEqual(p, before) {
				t.Fatal("normalize mutated input, including on failure")
			}
			if err != nil {
				return
			}
			for i, f := range got.Folders {
				if f.ID != p.Folders[i].ID || f.ParentID != p.Folders[i].ParentID || f.Name != p.Folders[i].Name {
					t.Fatal("normalize changed folder identity, name or relationship")
				}
				if !reflect.DeepEqual(f.Requests[0], normalizeRequest(p.Folders[i].Requests[0])) {
					t.Fatal("normalize skipped nested folder requests")
				}
			}
			got.Folders[0].Name = "renamed"
			got.Folders[1].ParentID = "other"
			got.Folders[0].Requests[0].Name = "changed"
			got.Folders[0].Requests[0].QueryParams[0].Value = "changed"
			got.Folders[0].Requests[0].Headers[0].Value = "changed"
			got.Folders[1].Requests[0].FormFields[0].Value = "changed"
			got.Scenarios[0].Steps[0].Request.QueryParams[0].Value = "changed"
			if !reflect.DeepEqual(p, before) {
				t.Fatal("normalized folder/request slices alias input")
			}
		})
	}
}

func TestFoldersValidRelationshipsAndDepthBoundary(t *testing.T) {
	reversed := folderTestChain(32)
	slices.Reverse(reversed)
	branched := append(folderTestChain(32), Folder{ID: "sibling", ParentID: "f30"}, Folder{ID: "other-root"})
	for name, folders := range map[string][]Folder{
		"nil":                  nil,
		"empty":                {},
		"legacy-roots":         {{}, {}, {ID: "duplicate"}, {ID: "duplicate"}},
		"mixed-legacy":         {{ID: "child", ParentID: "root"}, {}, {}, {ID: "old"}, {ID: "old"}, {ID: "root"}},
		"opaque-ids-and-names": {{ID: " root ", Name: "\n"}, {ID: " child ", ParentID: " root ", Name: strings.Repeat("名", 200)}},
		"depth-32":             folderTestChain(32),
		"depth-32-reversed":    reversed,
		"branches-and-roots":   branched,
	} {
		t.Run(name, func(t *testing.T) {
			p := Project{Folders: folders}
			before := folderTestJSON(t, p)
			got := folderTestNormalize(t, p)
			if !bytes.Equal(before, folderTestJSON(t, p)) {
				t.Fatal("validation mutated input")
			}
			if len(got.Folders) != len(folders) {
				t.Fatal("validation changed flat folder count")
			}
			for i, f := range got.Folders {
				if f.ID != folders[i].ID || f.Name != folders[i].Name || f.ParentID != folders[i].ParentID {
					t.Fatal("validation rewrote or reordered folder metadata")
				}
			}
		})
	}
}

func TestFoldersSaveRestartAndRename(t *testing.T) {
	s := folderTestStore(t)
	p := folderTestProject()
	// Parents need not precede descendants in the flat storage order.
	slices.Reverse(p.Folders)
	before := folderTestJSON(t, p)
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, folderTestJSON(t, p)) {
		t.Fatal("Save mutated caller's project")
	}
	want := folderTestNormalize(t, p)
	got, err := folderTestRestart(t).Load()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("hierarchy restart mismatch: %+v, %v", got, err)
	}
	if count := bytes.Count(folderTestRead(t, s.Path()), []byte(`"parentId"`)); count != 2 {
		t.Fatalf("want two stored parent references, got %d", count)
	}
	// Renaming both an ancestor and its child is only a Name change.
	for i := range got.Folders {
		if got.Folders[i].ID == "root" || got.Folders[i].ID == "child" {
			got.Folders[i].Name = "重命名 " + got.Folders[i].ID
			want.Folders[i].Name = got.Folders[i].Name
		}
	}
	if err := s.Save(got); err != nil {
		t.Fatal(err)
	}
	renamed, err := folderTestRestart(t).Load()
	if err != nil || !reflect.DeepEqual(renamed, want) {
		t.Fatalf("rename changed relationships or requests: %+v, %v", renamed, err)
	}
}

func TestFoldersManagedProjectSwitchIsolation(t *testing.T) {
	s := folderTestStore(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.URL.Query().Get("marker"))
	}))
	defer server.Close()
	configure := func(id, name, marker string) Project {
		p := folderTestProject()
		p.ID, p.Name = id, name
		p.Environments[0].Variables[0].Value = marker
		p.Folders[2].Requests[0].URL = server.URL + "/grandchild"
		return folderTestNormalize(t, p)
	}
	legacy := configure("legacy", "Legacy", "legacy")
	if err := s.Save(legacy); err != nil {
		t.Fatal(err)
	}
	projects := []Project{legacy}
	for i := 1; i <= 2; i++ {
		created, err := s.CreateProject(fmt.Sprintf("Managed %d", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.SwitchProject(created.ID); err != nil {
			t.Fatal(err)
		}
		p := configure(created.ID, created.Name, created.ID)
		if err := s.Save(p); err != nil {
			t.Fatal(err)
		}
		projects = append(projects, p)
	}
	previous := projects[2]
	for _, want := range projects {
		got, err := s.SwitchProject(want.ID)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("switch changed hierarchy: %+v, %v", got, err)
		}
		restarted := folderTestRestart(t)
		got, err = restarted.Load()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("active hierarchy not retained after restart: %+v, %v", got, err)
		}
		disk := folderTestDisk(t, s)
		if err := restarted.Save(previous); err == nil {
			t.Fatal("stale project save succeeded after switching")
		}
		svc := &Service{store: restarted, client: server.Client()}
		result := svc.SendRequest(got.Folders[2].Requests[0])
		if !result.OK || result.Body != want.Environments[0].Variables[0].Value {
			t.Fatalf("grandchild request used wrong project environment: %+v", result)
		}
		exported, err := svc.ExportSpec(got, ExportOptions{Format: "json"})
		if err != nil || exported.RequestCount != 3 {
			t.Fatalf("flat request export regressed: %+v, %v", exported, err)
		}
		if !reflect.DeepEqual(folderTestDisk(t, s), disk) {
			t.Fatal("rejected stale save or request/export changed stored files")
		}
		previous = want
	}
	catalog, err := s.ListProjects()
	if err != nil || len(catalog.Projects) != 3 {
		t.Fatalf("catalog: %+v, %v", catalog, err)
	}
	for _, summary := range catalog.Projects {
		if summary.RequestCount != 3 {
			t.Fatalf("flat catalog traversal missed nested requests: %+v", summary)
		}
	}
}

func TestFoldersInvalidSavesPreserveDisk(t *testing.T) {
	for _, managed := range []bool{false, true} {
		t.Run(fmt.Sprintf("managed=%t", managed), func(t *testing.T) {
			s := folderTestStore(t)
			good := folderTestProject()
			// Keep v1 bytes so failed saves must not even create a migration backup.
			folderTestWrite(t, s.Path(), append([]byte("  "), folderTestJSON(t, good)...))
			if managed {
				created, err := s.CreateProject("Managed")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := s.SwitchProject(created.ID); err != nil {
					t.Fatal(err)
				}
				good.ID, good.Name = created.ID, created.Name
				folderTestWrite(t, filepath.Join(filepath.Dir(s.Path()), "projects", created.ID, "project.json"), folderTestJSON(t, good))
			}
			before := folderTestDisk(t, s)
			for _, tc := range folderTestInvalidCases() {
				t.Run(tc.name, func(t *testing.T) {
					bad := good
					bad.Folders = tc.folders
					input := folderTestJSON(t, bad)
					if _, err := normalizeProject(bad); err == nil || !strings.Contains(err.Error(), tc.want) {
						t.Fatalf("normalize: want %q, got %v", tc.want, err)
					}
					if err := s.Save(bad); err == nil || !strings.Contains(err.Error(), tc.want) {
						t.Fatalf("Save: want %q, got %v", tc.want, err)
					}
					if !bytes.Equal(input, folderTestJSON(t, bad)) {
						t.Fatal("invalid input was repaired or mutated")
					}
					if !reflect.DeepEqual(before, folderTestDisk(t, s)) {
						t.Fatal("invalid save changed existing disk data")
					}
					got, err := folderTestRestart(t).Load()
					if err != nil || !reflect.DeepEqual(got, folderTestNormalize(t, good)) {
						t.Fatalf("last good project not retained: %+v, %v", got, err)
					}
				})
			}
		})
	}
}

func TestFoldersInvalidStoredRelationshipsAreNotRepaired(t *testing.T) {
	for _, tc := range folderTestInvalidCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := folderTestStore(t)
			bad := folderTestProject()
			bad.Folders = tc.folders
			folderTestWrite(t, s.Path(), folderTestJSON(t, bad))
			before := folderTestDisk(t, s)
			if _, err := folderTestRestart(t).Load(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load: want %q, got %v", tc.want, err)
			}
			if err := s.Save(folderTestProject()); err == nil {
				t.Fatal("valid save overwrote a project containing invalid relationships")
			}
			if _, err := s.ListProjects(); err == nil {
				t.Fatal("catalog initialized from invalid relationships")
			}
			if !reflect.DeepEqual(before, folderTestDisk(t, s)) {
				t.Fatal("invalid stored relationships were silently repaired")
			}
		})
	}
}

func TestFoldersInvalidManagedSwitchPreservesActiveProject(t *testing.T) {
	s := folderTestStore(t)
	good := folderTestProject()
	if err := s.Save(good); err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateProject("Broken managed")
	if err != nil {
		t.Fatal(err)
	}
	created.Folders = []Folder{{ID: "child", ParentID: "missing"}}
	folderTestWrite(t, filepath.Join(filepath.Dir(s.Path()), "projects", created.ID, "project.json"), folderTestJSON(t, created))
	before := folderTestDisk(t, s)
	if _, err := s.SwitchProject(created.ID); err == nil {
		t.Fatal("switched to a project containing invalid relationships")
	}
	got, err := folderTestRestart(t).Load()
	if err != nil || !reflect.DeepEqual(got, folderTestNormalize(t, good)) {
		t.Fatalf("failed switch changed active project: %+v, %v", got, err)
	}
	if !reflect.DeepEqual(before, folderTestDisk(t, s)) {
		t.Fatal("failed switch changed index or project data")
	}
}

func TestFoldersLargeProjectsRemainBoundedWithoutGlobalLimit(t *testing.T) {
	// More than the export row budget is still valid for storage/normalization.
	flat := Project{ID: "large-flat", Folders: make([]Folder, 100001)}
	if got := folderTestNormalize(t, flat); len(got.Folders) != len(flat.Folders) {
		t.Fatal("new global folder limit truncated historical data")
	}
	flat.Folders = flat.Folders[:100000]
	if exported, err := exportOpenAPI(flat, ExportOptions{}); err != nil || exported.RequestCount != 0 {
		t.Fatalf("100000 historical root folders no longer export: %v", err)
	}
	wide := make([]Folder, 100001)
	wide[0].ID = "root"
	for i := 1; i < len(wide); i++ {
		wide[i] = Folder{ID: fmt.Sprintf("child-%d", i), ParentID: "root"}
	}
	if err := validateFolderHierarchy(wide); err != nil {
		t.Fatalf("wide tree rejected: %v", err)
	}
	deep := folderTestChain(100000)
	slices.Reverse(deep)
	if err := validateFolderHierarchy(deep); err == nil || !strings.Contains(err.Error(), "32") {
		t.Fatalf("very deep tree not rejected: %v", err)
	}
	deep[len(deep)-1].ParentID = deep[0].ID // A large cycle must also terminate.
	if err := validateFolderHierarchy(deep); err == nil {
		t.Fatal("very large cycle accepted")
	}
}

func TestFolderChildOrderMoveSaveRestart(t *testing.T) {
	s := folderTestStore(t)
	p := folderTestNormalize(t, folderTestProject())
	// A renderer move keeps IDs and request content, but changes parent and order.
	p.Folders = append(p.Folders, Folder{ID: "destination", Name: "Destination"})
	p.Folders[1].ParentID = "destination"
	p.Folders[0].ChildOrder = []string{}
	moved := p.Folders[0].Requests[0]
	p.Folders[0].Requests = []Request{}
	p.Folders[3].Requests = []Request{moved}
	p.Folders[3].ChildOrder = []string{"request:" + moved.ID, "folder:child"}
	p.Folders[1].ChildOrder = []string{"request:child-request", "folder:grandchild"}
	before := folderTestJSON(t, p)
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, folderTestJSON(t, p)) {
		t.Fatal("Save mutated caller's moved project")
	}
	got, err := folderTestRestart(t).Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Folders[1].ParentID != "destination" || got.Folders[2].ParentID != "child" {
		t.Fatal("moved subtree lost parent relationships")
	}
	if !reflect.DeepEqual(got.Folders[3].ChildOrder, p.Folders[3].ChildOrder) ||
		!reflect.DeepEqual(got.Folders[1].ChildOrder, p.Folders[1].ChildOrder) {
		t.Fatalf("mixed child order was lost on restart: %+v", got.Folders)
	}
	if len(got.Folders[0].Requests) != 0 || !reflect.DeepEqual(got.Folders[3].Requests, []Request{moved}) {
		t.Fatal("moved interface was duplicated, dropped or changed")
	}
	if !reflect.DeepEqual(got.Scenarios, p.Scenarios) || !reflect.DeepEqual(got.Environments, p.Environments) {
		t.Fatal("move changed independent scenarios or environments")
	}
	if !bytes.Contains(folderTestRead(t, s.Path()), []byte(`"childOrder"`)) {
		t.Fatal("mixed child order not stored on disk")
	}
}

func TestFolderChildOrderLegacyAndStaleReferences(t *testing.T) {
	s := folderTestStore(t)
	p := folderTestNormalize(t, folderTestProject())
	if bytes.Contains(folderTestJSON(t, p), []byte(`"childOrder"`)) {
		t.Fatal("legacy project unexpectedly gained child order metadata")
	}
	// Stale references after removal are harmless view metadata, not new relationships.
	p.Folders[0].ChildOrder = []string{"request:root-request", "folder:missing", "request:root-request"}
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := folderTestRestart(t).Load()
	if err != nil || !reflect.DeepEqual(got, p) {
		t.Fatalf("child order changed request data or relationships: %+v, %v", got, err)
	}
	bad := got
	bad.Folders = append([]Folder(nil), got.Folders...)
	bad.Folders[1].ParentID = "missing"
	if err := s.Save(bad); err == nil {
		t.Fatal("child order must not bypass hierarchy validation")
	}
}
