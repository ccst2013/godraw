package apifox

import (
	"strings"
	"testing"
)

func folderFixture() Project {
	return Project{
		ID:   "proj-1",
		Name: "fixture",
		Folders: []Folder{
			{ID: "f-a", Name: "A", Requests: []Request{{ID: "r-1", Name: "one", Method: "GET", URL: "https://x/1"}}},
			{ID: "f-b", Name: "B", ParentID: "f-a", ChildOrder: []string{"request:r-2", "folder:f-c"},
				Requests: []Request{{ID: "r-2", Name: "two", Method: "POST", URL: "https://x/2"}}},
			{ID: "f-c", Name: "C", ParentID: "f-b", Requests: []Request{{ID: "r-3", Name: "three"}}},
			{ID: "f-d", Name: "D"},
		},
	}
}

func TestFolderTreeNestsAndKeepsOrder(t *testing.T) {
	roots := FolderTree(folderFixture().Folders)
	if len(roots) != 2 || roots[0].Folder.ID != "f-a" || roots[1].Folder.ID != "f-d" {
		t.Fatalf("roots = %+v", roots)
	}
	if len(roots[0].Children) != 1 || roots[0].Children[0].Folder.ID != "f-b" {
		t.Fatalf("children = %+v", roots[0].Children)
	}
	if got := FolderPath(folderFixture().Folders, "f-c"); got != "A / B / C" {
		t.Fatalf("path = %q", got)
	}
	if got := FolderAncestors(folderFixture().Folders, "f-c"); len(got) != 3 || got[0].ID != "f-a" {
		t.Fatalf("ancestors = %+v", got)
	}
	subtree := FolderSubtreeIDs(folderFixture().Folders, "f-b")
	if len(subtree) != 2 || !subtree["f-c"] || subtree["f-a"] {
		t.Fatalf("subtree = %+v", subtree)
	}
}

func TestValidateFolderName(t *testing.T) {
	folders := folderFixture().Folders
	cases := []struct {
		name    string
		folder  string
		parent  string
		except  string
		want    string
		wantErr string
	}{
		{name: "trim", folder: "  New  ", want: "New"},
		{name: "empty", folder: "   ", wantErr: "请输入目录名称"},
		{name: "too long", folder: strings.Repeat("x", 81), wantErr: "最多 80"},
		{name: "control", folder: "a\x07b", wantErr: "控制字符"},
		{name: "missing parent", folder: "X", parent: "nope", wantErr: "父目录已不存在"},
		{name: "sibling clash", folder: " b ", parent: "f-a", wantErr: "同名目录"},
		{name: "rename self", folder: "B", parent: "f-a", except: "f-b", want: "B"},
		{name: "different parent", folder: "B", parent: "f-d", want: "B"},
	}
	for _, tc := range cases {
		got, err := ValidateFolderName(folders, tc.folder, tc.parent, tc.except)
		switch {
		case tc.wantErr != "":
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("%s: err = %v, want %q", tc.name, err, tc.wantErr)
			}
		case err != nil:
			t.Fatalf("%s: unexpected err = %v", tc.name, err)
		case got != tc.want:
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFolderChildKeysIgnoresStaleOrder(t *testing.T) {
	folders := folderFixture().Folders
	keys := FolderChildKeys(folders, "f-b")
	want := []string{"request:r-2", "folder:f-c"}
	if len(keys) != len(want) || keys[0] != want[0] || keys[1] != want[1] {
		t.Fatalf("keys = %v", keys)
	}
	stale := []Folder{{ID: "p", Name: "p", ChildOrder: []string{"folder:gone", "folder:x", "folder:x"}, Requests: []Request{{ID: "q"}}}, {ID: "x", Name: "x", ParentID: "p"}}
	got := FolderChildKeys(stale, "p")
	if len(got) != 2 || got[0] != "folder:x" || got[1] != "request:q" {
		t.Fatalf("stale keys = %v", got)
	}
}

func TestCopyFolderSubtreeKeepsTreeAndRenames(t *testing.T) {
	p := folderFixture()
	drafts := map[string]Request{RequestDraftKey("f-c", "r-3"): {ID: "r-3", Name: "edited", Method: "DELETE", URL: "https://x/3"}}
	next, result, err := CopyFolderSubtree(p, "f-b", drafts)
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "B Copy" {
		t.Fatalf("name = %q", result.Name)
	}
	if len(result.CopiedIDs) != 2 {
		t.Fatalf("copied = %v", result.CopiedIDs)
	}
	var root, child *Folder
	for i := range next.Folders {
		switch next.Folders[i].ID {
		case result.FolderID:
			root = &next.Folders[i]
		case result.CopiedIDs[1]:
			child = &next.Folders[i]
		}
	}
	if root == nil || child == nil || root.ParentID != "f-a" || root.Name != "B Copy" {
		t.Fatalf("copy root = %+v child = %+v", root, child)
	}
	if child.ParentID != root.ID || len(child.Requests) != 1 {
		t.Fatalf("copy child = %+v", child)
	}
	if child.Requests[0].Name != "edited" || child.Requests[0].ID == "r-3" {
		t.Fatalf("draft not used: %+v", child.Requests[0])
	}
	if len(root.Requests) != 1 || root.Requests[0].ID == "r-2" {
		t.Fatalf("request not copied: %+v", root.Requests)
	}
	// The copy is a sibling right after the original in flat storage.
	index := -1
	for i, f := range next.Folders {
		if f.ID == result.FolderID {
			index = i
		}
	}
	if index < 1 || next.Folders[index-1].ID != "f-b" {
		t.Fatalf("copy at %d", index)
	}
	// A second copy takes the next name.
	if _, second, err := CopyFolderSubtree(next, "f-b", nil); err != nil || second.Name != "B Copy 2" {
		t.Fatalf("second = %q, %v", second.Name, err)
	}
}

func TestMoveNodeReordersAndReparents(t *testing.T) {
	folders := folderFixture().Folders
	next, parent, move, err := MoveNode(folders, "request:r-1", "folder:f-c", MoveInside)
	if err != nil {
		t.Fatal(err)
	}
	if parent != "f-c" || move == nil || move.FolderID != "f-c" {
		t.Fatalf("parent = %q move = %+v", parent, move)
	}
	for _, f := range next {
		if f.ID == "f-a" && len(f.Requests) != 0 {
			t.Fatalf("source kept request: %+v", f.Requests)
		}
		if f.ID == "f-c" && (len(f.Requests) != 2 || f.Requests[1].ID != "r-1") {
			t.Fatalf("target requests: %+v", f.Requests)
		}
	}
	// Same-parent reorder by before/after.
	next, _, _, err = MoveNode(folders, "folder:f-c", "request:r-2", MoveBefore)
	if err != nil {
		t.Fatal(err)
	}
	keys := FolderChildKeys(next, "f-b")
	if len(keys) != 2 || keys[0] != "folder:f-c" || keys[1] != "request:r-2" {
		t.Fatalf("keys = %v", keys)
	}
}

func TestMoveNodeRefusals(t *testing.T) {
	folders := folderFixture().Folders
	cases := []struct {
		name           string
		source, target string
		position       MovePosition
		wantErr        string
	}{
		{name: "into self", source: "folder:f-b", target: "folder:f-b", position: MoveInside, wantErr: "自身"},
		{name: "into child", source: "folder:f-b", target: "folder:f-c", position: MoveInside, wantErr: "自身或子目录"},
		{name: "request to root", source: "request:r-1", target: "root", position: MoveInside, wantErr: "接口必须放在目录内"},
		{name: "request inside request", source: "request:r-1", target: "request:r-2", position: MoveInside, wantErr: "接口只能放入目录"},
		{name: "bad position", source: "folder:f-b", target: "folder:f-d", position: "sideways", wantErr: "无效的移动位置"},
		{name: "same name in target", source: "folder:f-b", target: "folder:f-d", position: MoveInside, wantErr: ""},
		{name: "missing target", source: "folder:f-a", target: "folder:nope", position: MoveInside, wantErr: "目录已不存在"},
	}
	for _, tc := range cases {
		_, _, _, err := MoveNode(folders, tc.source, tc.target, tc.position)
		switch {
		case tc.wantErr == "":
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
		case err == nil || !strings.Contains(err.Error(), tc.wantErr):
			t.Fatalf("%s: err = %v, want %q", tc.name, err, tc.wantErr)
		}
		if CanMoveNode(folders, tc.source, tc.target, tc.position) != (tc.wantErr == "") {
			t.Fatalf("%s: CanMoveNode disagrees", tc.name)
		}
	}
}

func TestMoveNodeRejectsDuplicateSiblingName(t *testing.T) {
	folders := []Folder{
		{ID: "a", Name: "A"},
		{ID: "b", Name: "B"},
		{ID: "dup", Name: "a", ParentID: "b"},
	}
	if _, _, _, err := MoveNode(folders, "folder:dup", "root", MoveInside); err == nil || !strings.Contains(err.Error(), "同名目录") {
		t.Fatalf("err = %v", err)
	}
}

func TestMoveNodeRespectsDepthLimit(t *testing.T) {
	var folders []Folder
	for i := 0; i < MaxFolderDepth; i++ {
		parent := ""
		if i > 0 {
			parent = string(rune('a' + i - 1))
		}
		folders = append(folders, Folder{ID: string(rune('a' + i)), Name: string(rune('a' + i)), ParentID: parent})
	}
	// Adding a child under the deepest folder would make 33 levels.
	folders = append(folders, Folder{ID: "loose", Name: "loose"})
	if _, _, _, err := MoveNode(folders, "folder:loose", "folder:"+string(rune('a'+MaxFolderDepth-1)), MoveInside); err == nil {
		t.Fatal("expected depth refusal")
	}
}
