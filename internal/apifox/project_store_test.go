package apifox

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func projectTestStore(t *testing.T) *Store {
	t.Helper()
	return &Store{path: filepath.Join(t.TempDir(), "project.json")}
}

func projectTestRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func projectTestWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func projectTestCreate(t *testing.T, s *Store, name string) Project {
	t.Helper()
	p, err := s.CreateProject(name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func projectTestCatalog(t *testing.T, s *Store) ProjectCatalog {
	t.Helper()
	catalog, err := s.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func projectTestPath(s *Store, id string) string {
	return filepath.Join(filepath.Dir(s.path), "projects", id, "project.json")
}

func TestProjectCatalogLegacyInitializationPreservesBytes(t *testing.T) {
	s := projectTestStore(t)
	// An arbitrary legacy ID must be retained but must never become a path.
	legacy := []byte("  {\n\"id\":\"../legacy/id\", \"name\":\"Legacy\",\"folders\":[{\"requests\":[{\"params\":[{\"key\":\"q\",\"value\":\"old\",\"enabled\":true}]}]}],\"environments\":[],\"unknown\":true}\n")
	projectTestWrite(t, s.path, legacy)
	mockPath := filepath.Join(filepath.Dir(s.path), "mock.json")
	mock := []byte(`{"workspace":"global"}`)
	projectTestWrite(t, mockPath, mock)
	before, _ := os.Stat(s.path)
	catalog := projectTestCatalog(t, s)
	if catalog.ActiveProjectID != "../legacy/id" || len(catalog.Projects) != 1 || !catalog.Projects[0].Active || catalog.Projects[0].RequestCount != 1 {
		t.Fatalf("catalog=%+v", catalog)
	}
	after, _ := os.Stat(s.path)
	if !bytes.Equal(projectTestRead(t, s.path), legacy) || !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("catalog initialization changed legacy project")
	}
	if _, err := os.Stat(s.path + ".v1.bak"); !os.IsNotExist(err) {
		t.Fatalf("initialization created migration backup: %v", err)
	}
	if _, err := time.Parse(time.RFC3339, catalog.Projects[0].UpdatedAt); err != nil {
		t.Fatal(err)
	}
	index := string(projectTestRead(t, filepath.Join(filepath.Dir(s.path), projectIndexFile)))
	if !strings.Contains(index, `"file": "project.json"`) || !strings.Contains(index, `"version": 1`) {
		t.Fatalf("index=%s", index)
	}
	p, err := s.Load()
	if err != nil || p.Folders[0].Requests[0].QueryParams[0].Value != "old" {
		t.Fatalf("normalized load=%+v err=%v", p, err)
	}
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(projectTestRead(t, s.path+".v1.bak"), legacy) {
		t.Fatal("ordinary save did not preserve v1 backup")
	}
	if !bytes.Equal(projectTestRead(t, mockPath), mock) {
		t.Fatal("changed global mock")
	}
}

func TestProjectCatalogLazyDefaultAndCompatibility(t *testing.T) {
	s := projectTestStore(t)
	p, err := s.Load()
	if err != nil || p.ID != defaultProject().ID {
		t.Fatalf("default=%+v %v", p, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(s.path), projectIndexFile)); !os.IsNotExist(err) {
		t.Fatal("Load initialized catalog")
	}
	p.ID = "arbitrary-test-id"
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	p.ID = "another-test-id"
	if err := s.Save(p); err != nil {
		t.Fatal("pre-catalog ID-changing save must remain compatible:", err)
	}
	if got := projectTestCatalog(t, s); got.ActiveProjectID != p.ID {
		t.Fatalf("catalog=%+v", got)
	}
	p.ID = "forged-id"
	if err := s.Save(p); err == nil {
		t.Fatal("catalog allowed ID-changing save")
	}

	fresh := projectTestStore(t)
	catalog := projectTestCatalog(t, fresh)
	if catalog.ActiveProjectID != "proj-default" || catalog.Projects[0].RequestCount != 3 || catalog.Projects[0].EnvironmentCount != 2 || catalog.Projects[0].ScenarioCount != 1 {
		t.Fatalf("fresh catalog=%+v", catalog)
	}
	for _, name := range []string{"project.json", projectIndexFile} {
		info, err := os.Stat(filepath.Join(filepath.Dir(fresh.path), name))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s permissions: %v %v", name, info, err)
		}
	}
}

func TestProjectCreateSwitchRestartIsolationAndReset(t *testing.T) {
	s := projectTestStore(t)
	svc := &Service{store: s}
	catalog, err := svc.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	legacyBytes := projectTestRead(t, s.path)
	root := filepath.Dir(s.path)
	mockPath := filepath.Join(root, "mock.json")
	projectTestWrite(t, mockPath, []byte("global mock config"))
	created, err := svc.CreateProject("  New empty  ")
	if err != nil {
		t.Fatal(err)
	}
	if !managedProjectID.MatchString(created.ID) || created.ID == catalog.ActiveProjectID || created.Name != "New empty" || len(created.Folders)+len(created.Environments)+len(created.Scenarios) != 0 || created.ActiveEnvID != "" || created.Folders == nil || created.Environments == nil || created.Scenarios == nil {
		t.Fatalf("not an empty project: %+v", created)
	}
	current, err := svc.GetProject()
	if err != nil || current.ID != catalog.ActiveProjectID {
		t.Fatalf("create switched project: %+v %v", current, err)
	}
	if err := svc.SaveProject(created); err == nil {
		t.Fatal("allowed saving inactive new project")
	}
	loaded, err := svc.SwitchProject(created.ID)
	if err != nil || !reflect.DeepEqual(loaded, created) {
		t.Fatalf("switch=%+v %v", loaded, err)
	}
	if svc.StoragePath() != s.path || s.Path() != s.path {
		t.Fatal("storage path changed")
	}
	if err := svc.SaveProject(current); err == nil {
		t.Fatal("stale save overwrote switched project")
	}
	loaded.Folders = []Folder{{ID: "mine", Requests: []Request{{ID: "only-here", Name: "My request", Method: "GET", URL: "https://example.invalid"}}}}
	loaded.Environments = []Environment{{ID: "private-env", Name: "Mine", Variables: []KV{{Key: "private", Value: "isolated"}}}}
	loaded.ActiveEnvID = "private-env"
	loaded.Scenarios = []TestScenario{{ID: "private-scenario", Name: "Mine"}}
	if err := svc.SaveProject(loaded); err != nil {
		t.Fatal(err)
	}
	restarted := &Store{path: s.path}
	got, err := restarted.Load()
	if err != nil || got.ID != created.ID || got.Folders[0].Requests[0].ID != "only-here" || got.Environments[0].Variables[0].Value != "isolated" || got.Scenarios[0].ID != "private-scenario" {
		t.Fatalf("restart=%+v %v", got, err)
	}
	if !bytes.Equal(projectTestRead(t, s.path), legacyBytes) {
		t.Fatal("saving another project touched legacy")
	}
	renamed, err := svc.RenameProject(created.ID, "Renamed")
	if err != nil || renamed.Projects[1].Name != "Renamed" {
		t.Fatalf("rename=%+v %v", renamed, err)
	}
	reset, err := svc.ResetProject()
	if err != nil || reset.ID != created.ID || reset.Name != "Renamed" || len(reset.Folders) != len(defaultProject().Folders) {
		t.Fatalf("reset=%+v %v", reset, err)
	}
	if !bytes.Equal(projectTestRead(t, s.path), legacyBytes) || string(projectTestRead(t, mockPath)) != "global mock config" {
		t.Fatal("reset/switch touched other project or global mock")
	}
	if _, err := svc.SwitchProject(current.ID); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(projectTestRead(t, s.path), legacyBytes) {
		t.Fatal("switch modified project bytes")
	}
	for _, path := range []string{root, filepath.Join(root, "projects"), filepath.Dir(projectTestPath(s, created.ID))} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("directory permissions: %s %v %v", path, info, err)
		}
	}
	info, err := os.Stat(projectTestPath(s, created.ID))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("managed file permissions: %v %v", info, err)
	}
}

func TestProjectNamesAndMetadata(t *testing.T) {
	s := projectTestStore(t)
	p := projectTestCreate(t, s, "Alpha")
	for _, invalid := range []string{"", " \t\n ", strings.Repeat("界", 81), "\xff", "bad\x00name", "bad\nname"} {
		if _, err := s.CreateProject(invalid); err == nil {
			t.Errorf("created invalid name %q", invalid)
		}
		if _, err := s.RenameProject(p.ID, invalid); err == nil {
			t.Errorf("renamed invalid name %q", invalid)
		}
	}
	for _, duplicate := range []string{"Alpha", " alpha ", "ALPHA"} {
		if _, err := s.CreateProject(duplicate); err == nil {
			t.Errorf("created duplicate name %q", duplicate)
		}
		if _, err := s.RenameProject("proj-default", duplicate); err == nil {
			t.Errorf("renamed duplicate name %q", duplicate)
		}
	}
	longName := strings.Repeat("界", 80)
	if _, err := s.RenameProject(p.ID, "  "+longName+"  "); err != nil {
		t.Fatal("80 runes must be valid:", err)
	}
	if _, err := s.RenameProject(p.ID, " ALPHA "); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameProject(p.ID, "alpha"); err != nil {
		t.Fatal("self case-only rename:", err)
	}
	active, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	active.Name = " ALPHA "
	if err := s.Save(active); err == nil {
		t.Fatal("Save bypassed duplicate-name check")
	}
	active.Name = "  Saved name  "
	if err := s.Save(active); err != nil {
		t.Fatal(err)
	}
	if got := projectTestCatalog(t, s); got.Projects[0].Name != "Saved name" {
		t.Fatalf("metadata drift=%+v", got)
	}
	// List reflects on-disk file metadata, not a second copy in the index.
	stamp := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(s.path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if got := projectTestCatalog(t, s).Projects[0].UpdatedAt; got != stamp.Format(time.RFC3339) {
		t.Fatalf("timestamp=%q", got)
	}
}

func TestProjectDeleteNonactiveArchivesBytes(t *testing.T) {
	s := projectTestStore(t)
	svc := &Service{store: s}
	projectTestCatalog(t, s)
	if _, err := svc.DeleteProject("proj-default"); err == nil {
		t.Fatal("deleted last project")
	}
	legacy := projectTestRead(t, s.path)
	p := projectTestCreate(t, s, "Other")
	if _, err := svc.DeleteProject("proj-default"); err == nil {
		t.Fatal("deleted active project")
	}
	if _, err := svc.SwitchProject(p.ID); err != nil {
		t.Fatal(err)
	}
	catalog, err := svc.DeleteProject("proj-default")
	if err != nil || len(catalog.Projects) != 1 || catalog.ActiveProjectID != p.ID {
		t.Fatalf("delete=%+v %v", catalog, err)
	}
	if _, err := os.Stat(s.path); !os.IsNotExist(err) {
		t.Fatalf("legacy was not archived: %v", err)
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(s.path), ".trash", "*", "project.json"))
	if len(files) != 1 || !bytes.Equal(projectTestRead(t, files[0]), legacy) {
		t.Fatal("deleted legacy bytes were not preserved in trash")
	}
	if _, err := svc.SwitchProject("proj-default"); err == nil {
		t.Fatal("switched to deleted project")
	}
	p2 := projectTestCreate(t, s, "To archive")
	managed := projectTestRead(t, projectTestPath(s, p2.ID))
	if _, err := svc.DeleteProject(p2.ID); err != nil {
		t.Fatal(err)
	}
	files, _ = filepath.Glob(filepath.Join(filepath.Dir(s.path), ".trash", "*", "project.json"))
	found := false
	for _, file := range files {
		found = found || bytes.Equal(projectTestRead(t, file), managed)
	}
	if !found {
		t.Fatal("deleted managed bytes were not preserved")
	}
	if got := projectTestCatalog(t, &Store{path: s.path}); len(got.Projects) != 1 || got.ActiveProjectID != p.ID {
		t.Fatalf("restart after deleting legacy=%+v", got)
	}
}

func TestProjectDeleteArchiveFailureKeepsOriginal(t *testing.T) {
	s := projectTestStore(t)
	p := projectTestCreate(t, s, "Other")
	original := projectTestRead(t, projectTestPath(s, p.ID))
	// A malicious .trash symlink must not be followed, even for optional archival.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(filepath.Dir(s.path), ".trash")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(projectTestRead(t, projectTestPath(s, p.ID)), original) {
		t.Fatal("archival failure lost data")
	}
	files, _ := os.ReadDir(outside)
	if len(files) != 0 {
		t.Fatal("archival followed .trash symlink")
	}
	if got := projectTestCatalog(t, s); len(got.Projects) != 1 {
		t.Fatal("deletion was not committed")
	}
}

func TestProjectCorruptIndexNeverRecreated(t *testing.T) {
	for _, malformed := range []string{
		"broken", "null", `{}`, `{"version":2,"activeProjectId":"x","projects":[]}`,
		`{"version":1,"activeProjectId":"x","projects":[{"id":"y","file":"project.json"}]}`,
		`{"version":1,"activeProjectId":"x","projects":[{"id":"x","file":"project.json"},{"id":"x","file":"project.json"}]}`,
		`{"version":1,"activeProjectId":"x","projects":[{"id":"x","file":"project.json"}],"unexpected":1}`,
		`{"version":1,"activeProjectId":"x","projects":[{"id":"x","file":"project.json"}]} {}`,
	} {
		t.Run(malformed, func(t *testing.T) {
			s := projectTestStore(t)
			projectTestCatalog(t, s)
			legacy := projectTestRead(t, s.path)
			path := filepath.Join(filepath.Dir(s.path), projectIndexFile)
			projectTestWrite(t, path, []byte(malformed))
			if _, err := s.Load(); err == nil {
				t.Error("Load accepted corrupt index")
			}
			if err := s.Save(defaultProject()); err == nil {
				t.Error("Save accepted corrupt index")
			}
			if _, err := s.ListProjects(); err == nil {
				t.Error("List accepted corrupt index")
			}
			if _, err := s.CreateProject("New"); err == nil {
				t.Error("Create accepted corrupt index")
			}
			if _, err := s.SwitchProject("proj-default"); err == nil {
				t.Error("Switch accepted corrupt index")
			}
			if _, err := s.RenameProject("proj-default", "Name"); err == nil {
				t.Error("Rename accepted corrupt index")
			}
			if _, err := s.DeleteProject("proj-default"); err == nil {
				t.Error("Delete accepted corrupt index")
			}
			if _, err := s.Reset(); err == nil {
				t.Error("Reset accepted corrupt index")
			}
			if string(projectTestRead(t, path)) != malformed || !bytes.Equal(projectTestRead(t, s.path), legacy) {
				t.Fatal("corrupt index/project was overwritten")
			}
		})
	}
}

func TestProjectCorruptOrMissingFileNeverRecreated(t *testing.T) {
	for _, bad := range []string{"missing", "corrupt", `{}`, `{"id":"wrong-id"}`, `{"id":"ID","folders":[{"requests":[{"parameterVersion":99}]}]}`} {
		t.Run(bad, func(t *testing.T) {
			s := projectTestStore(t)
			p := projectTestCreate(t, s, "Other")
			path := projectTestPath(s, p.ID)
			indexPath := filepath.Join(filepath.Dir(s.path), projectIndexFile)
			index := projectTestRead(t, indexPath)
			if bad == "missing" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			} else {
				projectTestWrite(t, path, []byte(strings.ReplaceAll(bad, "ID", p.ID)))
			}
			if _, err := s.SwitchProject(p.ID); err == nil {
				t.Fatal("switched to invalid file")
			}
			if !bytes.Equal(projectTestRead(t, indexPath), index) {
				t.Fatal("failed switch changed index")
			}
			current, err := s.Load()
			if err != nil || current.ID != "proj-default" {
				t.Fatalf("active changed: %+v %v", current, err)
			}
			if _, err := s.ListProjects(); err == nil {
				t.Fatal("List ignored invalid file")
			}
			if _, err := s.RenameProject(p.ID, "Rename"); err == nil {
				t.Fatal("Rename replaced invalid file")
			}
		})
	}
	for _, bad := range []string{"corrupt", "{}"} {
		s := projectTestStore(t)
		projectTestWrite(t, s.path, []byte(bad))
		if _, err := s.ListProjects(); err == nil {
			t.Fatal("initialized corrupt legacy")
		}
		if err := s.Save(defaultProject()); err == nil {
			t.Fatal("replaced corrupt legacy")
		}
		if string(projectTestRead(t, s.path)) != bad {
			t.Fatal("lost corrupt legacy bytes")
		}
	}
	// Missing active file with an existing index must not fall back to the sample.
	s := projectTestStore(t)
	projectTestCatalog(t, s)
	if err := os.Remove(s.path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); err == nil {
		t.Fatal("missing active file returned default")
	}
	if err := s.Save(defaultProject()); err == nil {
		t.Fatal("Save recreated missing indexed file")
	}
}

func TestProjectUnknownIDsAndUnsafeIndexPaths(t *testing.T) {
	s := projectTestStore(t)
	projectTestCatalog(t, s)
	for _, id := range []string{"", "../project.json", "../../escape", "/tmp/escape", "projects/proj-default", `..\escape`, "unknown"} {
		if _, err := s.SwitchProject(id); err == nil {
			t.Errorf("switched unknown id %q", id)
		}
		if _, err := s.RenameProject(id, "Valid"); err == nil {
			t.Errorf("renamed unknown id %q", id)
		}
		if _, err := s.DeleteProject(id); err == nil {
			t.Errorf("deleted unknown id %q", id)
		}
	}
	for _, file := range []string{"../project.json", "/tmp/project.json", "projects/../project.json", "mock.json", "projects/x/project.json", ".trash/x/project.json", `projects\x\project.json`} {
		t.Run(file, func(t *testing.T) {
			s := projectTestStore(t)
			index := fmt.Sprintf(`{"version":1,"activeProjectId":"x","projects":[{"id":"x","file":%q}]}`, file)
			projectTestWrite(t, filepath.Join(filepath.Dir(s.path), projectIndexFile), []byte(index))
			if _, err := s.Load(); err == nil {
				t.Fatal("read unsafe file reference")
			}
			if _, err := s.ListProjects(); err == nil {
				t.Fatal("listed unsafe file reference")
			}
			if err := s.Save(Project{ID: "x", Name: "x"}); err == nil {
				t.Fatal("saved unsafe file reference")
			}
		})
	}
}

func TestProjectSymlinksRejected(t *testing.T) {
	for _, target := range []string{"root", "index", "legacy", "projects", "project-dir", "project-file", "backup"} {
		t.Run(target, func(t *testing.T) {
			s := projectTestStore(t)
			p := projectTestCreate(t, s, "Other")
			root := filepath.Dir(s.path)
			var link string
			switch target {
			case "root":
				link = root
			case "index":
				link = filepath.Join(root, projectIndexFile)
			case "legacy":
				link = s.path
			case "projects":
				link = filepath.Join(root, "projects")
			case "project-dir":
				link = filepath.Dir(projectTestPath(s, p.ID))
			case "project-file":
				link = projectTestPath(s, p.ID)
			case "backup":
				projectTestWrite(t, s.path, []byte(`{"id":"proj-default","name":"Legacy","folders":[{"requests":[{}]}]}`))
				link = s.path + ".v1.bak"
			}
			outside := filepath.Join(t.TempDir(), "outside")
			if target == "backup" {
				projectTestWrite(t, outside, []byte("backup sentinel"))
			} else if err := os.Rename(link, outside); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, link); err != nil {
				t.Fatal(err)
			}
			if target != "backup" {
				if _, err := s.ListProjects(); err == nil {
					t.Fatal("List followed symlink")
				}
				if _, err := s.SwitchProject(p.ID); err == nil {
					t.Fatal("Switch followed symlink")
				}
				if _, err := s.CreateProject("Unsafe"); err == nil {
					t.Fatal("Create followed symlink")
				}
			}
			if err := s.Save(defaultProject()); err == nil {
				t.Fatal("Save followed symlink")
			}
		})
	}
	// Reject a dangling legacy symlink rather than treating it as a missing file.
	s := projectTestStore(t)
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), s.path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); err == nil {
		t.Fatal("dangling legacy symlink returned default")
	}
	if _, err := s.ListProjects(); err == nil {
		t.Fatal("dangling legacy symlink initialized")
	}
}

func TestProjectIndexWriteFailureDoesNotCommit(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission failure requires non-root")
	}
	s := projectTestStore(t)
	p := projectTestCreate(t, s, "Other")
	root := filepath.Dir(s.path)
	indexPath := filepath.Join(root, projectIndexFile)
	before := projectTestRead(t, indexPath)
	projectBefore := projectTestRead(t, projectTestPath(s, p.ID))
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(root, 0o700)
	if _, err := s.SwitchProject(p.ID); err == nil {
		t.Fatal("switch succeeded despite unwritable index parent")
	}
	if _, err := s.DeleteProject(p.ID); err == nil {
		t.Fatal("delete succeeded despite unwritable index parent")
	}
	if _, err := s.CreateProject("Uncommitted"); err == nil {
		t.Fatal("create succeeded despite unwritable index parent")
	}
	if !bytes.Equal(projectTestRead(t, indexPath), before) || !bytes.Equal(projectTestRead(t, projectTestPath(s, p.ID)), projectBefore) {
		t.Fatal("index failure changed committed data")
	}
	loaded, err := s.Load()
	if err != nil || loaded.ID != "proj-default" {
		t.Fatalf("failed switch published active: %+v %v", loaded, err)
	}
	if len(projectTestCatalog(t, s).Projects) != 2 {
		t.Fatal("failed create was published")
	}
	if loaded, err := (&Store{path: s.path}).Load(); err != nil || loaded.ID != "proj-default" {
		t.Fatalf("restart active=%+v %v", loaded, err)
	}
}

func TestProjectConcurrentCatalogLoadSave(t *testing.T) {
	s := projectTestStore(t)
	p := projectTestCreate(t, s, "Other")
	var wg sync.WaitGroup
	for worker := 0; worker < 6; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 12; i++ {
				switch worker {
				case 0, 1:
					p, err := s.Load()
					if err != nil {
						t.Error(err)
						return
					}
					if err := s.Save(p); err != nil && !strings.Contains(err.Error(), "项目已切换") {
						t.Error(err)
					}
				case 2:
					id := p.ID
					if i%2 == 0 {
						id = "proj-default"
					}
					if _, err := s.SwitchProject(id); err != nil {
						t.Error(err)
					}
				case 3:
					if _, err := s.ListProjects(); err != nil {
						t.Error(err)
					}
				case 4:
					if _, err := s.RenameProject(p.ID, fmt.Sprintf("Other %d", i)); err != nil {
						t.Error(err)
					}
				case 5:
					created, err := s.CreateProject(fmt.Sprintf("Temporary %d", i))
					if err != nil {
						t.Error(err)
						return
					}
					if _, err := s.DeleteProject(created.ID); err != nil {
						t.Error(err)
					}
				}
			}
		}(worker)
	}
	wg.Wait()
	catalog := projectTestCatalog(t, s)
	if len(catalog.Projects) != 2 {
		t.Fatalf("catalog=%+v", catalog)
	}
	for _, summary := range catalog.Projects {
		if summary.ID == p.ID && summary.RequestCount != 0 {
			t.Fatal("concurrent save leaked project contents")
		}
		if summary.ID == "proj-default" && summary.RequestCount != 3 {
			t.Fatal("concurrent save lost default contents")
		}
	}
}

func TestProjectResetPreservesLegacyIdentityAndNameExactly(t *testing.T) {
	for _, catalog := range []bool{false, true} {
		s := projectTestStore(t)
		original := Project{ID: "historical/id", Name: "  Historical name  "}
		if err := s.Save(original); err != nil {
			t.Fatal(err)
		}
		if catalog {
			projectTestCatalog(t, s)
		}
		p, err := (&Service{store: s}).ResetProject()
		if err != nil || p.ID != original.ID || p.Name != original.Name {
			t.Fatalf("reset identity=%+v err=%v", p, err)
		}
		persisted, err := s.Load()
		if err != nil || !reflect.DeepEqual(persisted, p) {
			t.Fatalf("reset response differs from persisted project: %+v %v", persisted, err)
		}
	}
}

func TestProjectServiceImportRequestsScenariosAndExportIsolation(t *testing.T) {
	s := projectTestStore(t)
	svc := &Service{store: s, client: &http.Client{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.URL.Query().Get("project"))
	}))
	defer server.Close()
	first, err := svc.GetProject()
	if err != nil {
		t.Fatal(err)
	}
	configure := func(p Project, marker string) Project {
		p.Environments = []Environment{{ID: "local", Variables: []KV{
			{Enabled: true, Key: "baseUrl", Value: server.URL}, {Enabled: true, Key: "project", Value: marker},
		}}}
		p.ActiveEnvID = "local"
		return p
	}
	first = configure(first, "first")
	if err := svc.SaveProject(first); err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateProject("Second")
	if err != nil {
		t.Fatal(err)
	}
	firstBytes := projectTestRead(t, s.path)
	if _, err := svc.SwitchProject(second.ID); err != nil {
		t.Fatal(err)
	}
	second = configure(second, "second")
	if err := svc.SaveProject(second); err != nil {
		t.Fatal(err)
	}
	imported, err := svc.ImportSpec(`{"openapi":"3.0.3","info":{"title":"Imported","version":"1"},"paths":{"/imported":{"get":{"summary":"Imported request","responses":{}}}}}`)
	if err != nil || imported.ID != second.ID || len(imported.Folders) != 1 {
		t.Fatalf("import=%+v %v", imported, err)
	}
	request := Request{Method: "GET", URL: "{{baseUrl}}/?project={{project}}"}
	for _, choice := range []struct{ id, marker string }{{second.ID, "second"}, {first.ID, "first"}} {
		if _, err := svc.SwitchProject(choice.id); err != nil {
			t.Fatal(err)
		}
		if result := svc.SendRequest(request); !result.OK || result.Body != choice.marker {
			t.Fatalf("request used wrong project: %+v", result)
		}
		report := svc.RunScenario(TestScenario{Name: "Active env", Steps: []TestStep{{Name: "Check", Request: request, Assertions: []Assertion{{Type: "body_contains", Op: "contains", Expected: choice.marker}}}}})
		if !report.Passed {
			t.Fatalf("scenario used wrong project: %+v", report)
		}
	}
	if !bytes.Equal(projectTestRead(t, s.path), firstBytes) {
		t.Fatal("import modified inactive first project")
	}
	// Export remains a pure conversion of the supplied snapshot, even when inactive.
	export, err := svc.ExportSpec(imported, ExportOptions{Format: "json"})
	if err != nil || export.RequestCount != 1 || !strings.Contains(export.Content, "/imported") {
		t.Fatalf("snapshot export=%+v %v", export, err)
	}
	catalog := projectTestCatalog(t, s)
	if catalog.Projects[0].RequestCount != 3 || catalog.Projects[1].RequestCount != 1 {
		t.Fatalf("isolated counts=%+v", catalog)
	}
}
