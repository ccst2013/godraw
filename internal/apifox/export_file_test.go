package apifox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportFileAtomicAndPrivate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "openapi.json")
	result := ExportResult{Format: "json", Content: `{"openapi":"3.0.3"}`}
	if err := writeExportFile(path, result); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != result.Content {
		t.Fatalf("saved=%s err=%v", data, err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("private permissions: %v %v", st, err)
	}
	for _, bad := range []ExportResult{{Format: "xml", Content: "x"}, {Format: "json", Content: ""}, {Format: "yaml", Content: "openapi: 3.0.3"}, {Format: "json", Content: strings.Repeat("x", (8<<20)+1)}} {
		if err := writeExportFile(path, bad); err == nil {
			t.Fatalf("accepted invalid format/size")
		}
		after, _ := os.ReadFile(path)
		if string(after) != result.Content {
			t.Fatal("failed write changed original")
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, ".openapi-*.tmp"))
	if len(files) != 0 {
		t.Fatal("temporary files leaked")
	}
	link := filepath.Join(dir, "symlink.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := writeExportFile(link, result); err == nil {
		t.Fatal("followed symlink")
	}
	if err := writeExportFile(filepath.Join(dir, "missing", "a.json"), result); err == nil {
		t.Fatal("unexpected missing-dir success")
	}
	if err := writeExportFile(filepath.Join(dir, "openapi.yml"), ExportResult{Format: "yaml", Content: "openapi: 3.0.3\n"}); err != nil {
		t.Fatal(err)
	}
}

func TestExportSaveCancelAndProtectedPaths(t *testing.T) {
	dir := t.TempDir()
	store := filepath.Join(dir, "project.json")
	result := ExportResult{Format: "json", Content: `{"openapi":"3.0.3"}`}
	if saved, err := saveExportSelection(result, store, func() (string, error) { return "", nil }); saved || err != nil {
		t.Fatalf("cancel=%v %v", saved, err)
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 0 {
		t.Fatal("cancel wrote files")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{store, filepath.Join(dir, "mock.json"), filepath.Join(alias, "project.json"), filepath.Join(dir, "PROJECT.JSON")} {
		if saved, err := saveExportSelection(result, store, func() (string, error) { return path, nil }); saved || err == nil {
			t.Fatalf("protected=%s %v %v", path, saved, err)
		}
	}
	path := filepath.Join(dir, "download")
	if saved, err := saveExportSelection(result, store, func() (string, error) { return path, nil }); !saved || err != nil {
		t.Fatalf("save=%v %v", saved, err)
	}
	if _, err := os.Stat(path + ".json"); err != nil {
		t.Fatal(err)
	}
}

func TestExportProtectsEntireProjectStorageAndAliases(t *testing.T) {
	root := t.TempDir()
	store := filepath.Join(root, "project.json")
	result := ExportResult{Format: "json", Content: `{"openapi":"3.0.3"}`}
	for _, dir := range []string{"projects/a/nested", ".trash/deleted", "projects-other"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	alias := filepath.Join(t.TempDir(), "workspace-alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	projectAlias := filepath.Join(t.TempDir(), "project-alias")
	if err := os.Symlink(filepath.Join(root, "projects", "a"), projectAlias); err != nil {
		t.Fatal(err)
	}
	trashAlias := filepath.Join(t.TempDir(), "trash-alias")
	if err := os.Symlink(filepath.Join(root, ".trash"), trashAlias); err != nil {
		t.Fatal(err)
	}
	protected := []string{
		filepath.Join(root, "projects.json"), filepath.Join(alias, "projects.json"),
		filepath.Join(root, "PROJECTS.JSON"), filepath.Join(alias, "mock.json"),
		filepath.Join(root, "projects", "any-new-file.json"),
		filepath.Join(root, "projects", "a", "project.json"),
		filepath.Join(root, "projects", "a", "nested", "new.json"),
		filepath.Join(alias, "projects", "a", "project.json"),
		filepath.Join(projectAlias, "new.json"),
		filepath.Join(root, ".trash", "deleted", "anything.json"),
		filepath.Join(trashAlias, "anything.json"),
	}
	for _, path := range protected {
		if saved, err := saveExportSelection(result, store, func() (string, error) { return path, nil }); saved || err == nil {
			t.Errorf("protected export accepted: %s saved=%v err=%v", path, saved, err)
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("protected destination was created: %s %v", path, err)
		}
	}
	path := filepath.Join(root, "projects-other", "allowed.json")
	if saved, err := saveExportSelection(result, store, func() (string, error) { return path, nil }); !saved || err != nil {
		t.Fatalf("prefix sibling should be allowed: %v %v", saved, err)
	}
	// Also protect a symlink pointing out from managed storage, lexically and
	// through its resolved target, even though Store itself rejects that setup.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "projects", "outward")); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(root, "projects", "outward", "new.json")
	if saved, err := saveExportSelection(result, store, func() (string, error) { return path, nil }); saved || err == nil {
		t.Fatal("export followed outward managed symlink")
	}
	files, _ := os.ReadDir(outside)
	if len(files) != 0 {
		t.Fatal("outward symlink target changed")
	}
}

func TestExportProtectsChainedWorkspaceAndOutwardAliases(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	store := filepath.Join(root, "project.json")
	if err := os.Mkdir(filepath.Join(root, "projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "projects", "outward")); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "workspace")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(alias, "projects", "outward", "new.json")
	result := ExportResult{Format: "json", Content: `{}`}
	if saved, err := saveExportSelection(result, store, func() (string, error) { return path, nil }); saved || err == nil {
		t.Fatal("export bypassed protection through chained aliases")
	}
}

func TestExportProtectsUploadsAndAllAliases(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	store := filepath.Join(root, "project.json")
	uploads := filepath.Join(root, "uploads")
	if err := os.MkdirAll(filepath.Join(uploads, "file-test", "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	meta := filepath.Join(uploads, "file-test", "meta.json")
	if err := os.WriteFile(meta, []byte("private metadata"), 0600); err != nil {
		t.Fatal(err)
	}
	workspaceAlias := filepath.Join(t.TempDir(), "workspace")
	uploadAlias := filepath.Join(t.TempDir(), "attachments")
	for link, target := range map[string]string{workspaceAlias: root, uploadAlias: uploads, filepath.Join(uploads, "outward"): outside} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	result := ExportResult{Format: "json", Content: `{}`}
	for _, path := range []string{
		meta, filepath.Join(uploads, "new.json"), filepath.Join(uploads, "file-test", "nested", "new.json"),
		filepath.Join(root, "UPLOADS", "new.json"), filepath.Join(workspaceAlias, "uploads", "file-test", "meta.json"),
		filepath.Join(uploadAlias, "new.json"), filepath.Join(uploads, "outward", "new.json"),
		filepath.Join(workspaceAlias, "uploads", "outward", "new.json"),
	} {
		if saved, err := saveExportSelection(result, store, func() (string, error) { return path, nil }); saved || err == nil {
			t.Errorf("upload export accepted: %s", path)
		}
	}
	data, err := os.ReadFile(meta)
	if err != nil || string(data) != "private metadata" {
		t.Fatal("metadata changed", err)
	}
	files, err := os.ReadDir(outside)
	if err != nil || len(files) != 0 {
		t.Fatal("outward alias wrote data", err)
	}
	if err := os.Mkdir(filepath.Join(root, "uploads-other"), 0700); err != nil {
		t.Fatal(err)
	}
	if saved, err := saveExportSelection(result, store, func() (string, error) { return filepath.Join(root, "uploads-other", "ok.json"), nil }); !saved || err != nil {
		t.Fatal("prefix sibling rejected", err)
	}
	// If the uploads root itself points outward, its resolved target is protected.
	second := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(second, "uploads")); err != nil {
		t.Fatal(err)
	}
	if saved, err := saveExportSelection(result, filepath.Join(second, "project.json"), func() (string, error) { return filepath.Join(outside, "direct.json"), nil }); saved || err == nil {
		t.Fatal("resolved uploads target accepted")
	}
}
