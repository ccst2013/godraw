package apifox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pathService(t *testing.T) *Service {
	t.Helper()
	return &Service{store: &Store{path: filepath.Join(t.TempDir(), "project.json")}}
}

func TestImportFormFileFromPathCopiesTheBytes(t *testing.T) {
	s := pathService(t)
	src := filepath.Join(t.TempDir(), "payload.json")
	if err := os.WriteFile(src, []byte(`{"hello":"world"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ref, err := s.ImportFormFileFromPath(src)
	if err != nil {
		t.Fatal(err)
	}
	if ref.Name != "payload.json" || ref.Size != 17 || ref.ContentType != "application/json" {
		t.Fatalf("ref = %+v", ref)
	}
	if !strings.HasPrefix(ref.ID, "file-") {
		t.Fatalf("id = %q", ref.ID)
	}
	dir := filepath.Join(filepath.Dir(s.store.Path()), "uploads", ref.ID)
	data, err := os.ReadFile(filepath.Join(dir, "content.bin"))
	if err != nil || string(data) != `{"hello":"world"}` {
		t.Fatalf("copy = %q, %v", data, err)
	}
	meta, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored FormFile
	if err := json.Unmarshal(meta, &stored); err != nil || stored.ID != ref.ID || stored.Name != ref.Name {
		t.Fatalf("meta = %s, %v", meta, err)
	}
	// Deleting the source leaves the copy usable.
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.resolveFormFile(t.Context(), ref.ID); err != nil {
		t.Fatalf("copy unusable after removing the source: %v", err)
	}
}

func TestImportFormFileFromPathRefuses(t *testing.T) {
	s := pathService(t)
	dir := t.TempDir()
	link := filepath.Join(dir, "link.bin")
	if err := os.Symlink(filepath.Join(dir, "missing.bin"), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	cases := []struct {
		name string
		path string
		want string
	}{
		{name: "directory", path: dir, want: "只能选择普通文件"},
		{name: "symlink", path: link, want: "只能选择普通文件"},
		{name: "missing", path: filepath.Join(dir, "nope.bin"), want: "无法读取所选文件"},
	}
	for _, tc := range cases {
		if _, err := s.ImportFormFileFromPath(tc.path); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	big := filepath.Join(dir, "big.bin")
	if err := os.WriteFile(big, make([]byte, maxFormFileBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportFormFileFromPath(big); err == nil || !strings.Contains(err.Error(), "16 MiB") {
		t.Fatalf("oversized: %v", err)
	}
}
