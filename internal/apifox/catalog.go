package apifox

// This file is the folder tree's rules, moved from the React frontend's
// services/folders.ts when the workbench became native UI. Storage stays the
// flat Project.Folders slice; nesting, ordering and naming live here.

import (
	"crypto/rand"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxFolderDepth is the deepest a root folder may sit at depth 1.
const MaxFolderDepth = maxFolderDepth

// FolderNode is a folder with the subfolders it holds.
type FolderNode struct {
	Folder   Folder
	Children []*FolderNode
}

// FolderTree nests the flat folders, keeping their storage order. A folder
// whose parent is missing becomes a root, as it does in the view.
func FolderTree(folders []Folder) []*FolderNode {
	nodes := make([]*FolderNode, len(folders))
	byID := make(map[string]*FolderNode, len(folders))
	for i := range folders {
		nodes[i] = &FolderNode{Folder: folders[i]}
		byID[folders[i].ID] = nodes[i]
	}
	roots := make([]*FolderNode, 0, len(folders))
	for _, node := range nodes {
		parent := byID[node.Folder.ParentID]
		if node.Folder.ParentID != "" && parent != nil && parent != node {
			parent.Children = append(parent.Children, node)
			continue
		}
		roots = append(roots, node)
	}
	return roots
}

// FolderAncestors reports a folder and its parents, root first. It is bounded
// and cycle-safe, because a hand-edited project file is untrusted input.
func FolderAncestors(folders []Folder, id string) []Folder {
	if id == "" {
		return nil
	}
	byID := make(map[string]*Folder, len(folders))
	for _, f := range folders {
		byID[f.ID] = &f
	}
	chain := make([]Folder, 0, MaxFolderDepth)
	seen := make(map[string]bool, MaxFolderDepth)
	for current := byID[id]; current != nil; current = byID[current.ParentID] {
		if seen[current.ID] || len(chain) >= MaxFolderDepth {
			break
		}
		seen[current.ID] = true
		chain = append(chain, *current)
		if current.ParentID == "" {
			break
		}
	}
	// Reverse into root-first order.
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}

// FolderPath joins a folder's ancestors' names with " / ".
func FolderPath(folders []Folder, id string) string {
	ancestors := FolderAncestors(folders, id)
	names := make([]string, len(ancestors))
	for i, f := range ancestors {
		names[i] = f.Name
	}
	return strings.Join(names, " / ")
}

// FolderSubtreeIDs reports a folder and every folder below it.
func FolderSubtreeIDs(folders []Folder, id string) map[string]bool {
	children := make(map[string][]string, len(folders))
	for _, f := range folders {
		if f.ParentID != "" {
			children[f.ParentID] = append(children[f.ParentID], f.ID)
		}
	}
	result := map[string]bool{}
	pending := []string{id}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if result[current] {
			continue
		}
		result[current] = true
		pending = append(pending, children[current]...)
	}
	return result
}

// ValidateFolderName trims and checks a folder name in its parent. exceptID
// names the folder being renamed, so it may keep its own name.
func ValidateFolderName(folders []Folder, name, parentID, exceptID string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", fmt.Errorf("请输入目录名称")
	}
	if !utf8.ValidString(trimmed) || utf8.RuneCountInString(trimmed) > 80 {
		return "", fmt.Errorf("目录名称最多 80 个字符")
	}
	for _, r := range trimmed {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) || unicode.IsControl(r) {
			return "", fmt.Errorf("目录名称不能包含控制字符")
		}
	}
	if parentID != "" {
		var matches []Folder
		for _, f := range folders {
			if f.ID == parentID {
				matches = append(matches, f)
			}
		}
		if len(matches) == 0 {
			return "", fmt.Errorf("父目录已不存在，请重新选择")
		}
		if len(matches) != 1 {
			return "", fmt.Errorf("父目录标识重复，无法建立目录关系")
		}
		if exceptID == "" && len(FolderAncestors(folders, parentID)) >= MaxFolderDepth {
			return "", fmt.Errorf("目录层级最多 %d 层", MaxFolderDepth)
		}
	}
	lower := strings.ToLower(trimmed)
	for _, f := range folders {
		if f.ID == exceptID || f.ParentID != parentID {
			continue
		}
		if strings.ToLower(strings.TrimSpace(f.Name)) == lower {
			return "", fmt.Errorf("同一父目录下已存在同名目录")
		}
	}
	return trimmed, nil
}

// FolderChildKeys is the order folders and requests of one parent show in.
// Stale or repeated references in ChildOrder are ignored, and children it does
// not name are appended in their legacy order.
func FolderChildKeys(folders []Folder, parentID string) []string {
	fallback := make([]string, 0, len(folders))
	for _, f := range folders {
		if f.ParentID == parentID {
			fallback = append(fallback, "folder:"+f.ID)
		}
	}
	var parent *Folder
	if parentID != "" {
		for i := range folders {
			if folders[i].ID == parentID {
				parent = &folders[i]
				break
			}
		}
	}
	if parent != nil {
		for _, r := range parent.Requests {
			fallback = append(fallback, "request:"+r.ID)
		}
	}
	remaining := make(map[string]bool, len(fallback))
	for _, key := range fallback {
		remaining[key] = true
	}
	result := make([]string, 0, len(fallback))
	if parent != nil {
		for _, key := range parent.ChildOrder {
			if remaining[key] {
				delete(remaining, key)
				result = append(result, key)
			}
		}
	}
	for _, key := range fallback {
		if remaining[key] {
			delete(remaining, key)
			result = append(result, key)
		}
	}
	return result
}

// InsertChildAfter keeps a parent's mixed order when a child is copied beside
// its source. A parent without ChildOrder keeps its legacy order.
func InsertChildAfter(folders []Folder, parentID, sourceKey, copyKey string) []Folder {
	index := -1
	for i := range folders {
		if folders[i].ID == parentID {
			index = i
			break
		}
	}
	if index < 0 || len(folders[index].ChildOrder) == 0 {
		return folders
	}
	keys := make([]string, 0, len(folders[index].ChildOrder)+1)
	for _, key := range FolderChildKeys(folders, parentID) {
		if key != copyKey {
			keys = append(keys, key)
		}
	}
	at := 0
	for i, key := range keys {
		if key == sourceKey {
			at = i + 1
			break
		}
	}
	keys = append(keys, "")
	copy(keys[at+1:], keys[at:])
	keys[at] = copyKey
	next := append([]Folder(nil), folders...)
	next[index].ChildOrder = keys
	return next
}

// CopyResult reports what CopyFolderSubtree made.
type CopyResult struct {
	FolderID  string
	CopiedIDs []string
	Name      string
}

// CopyFolderSubtree copies a folder, its subfolders and their requests beside
// the original, as a sibling. drafts holds the open requests' current edits,
// keyed by RequestDraftKey, so a copy keeps what the user sees.
func CopyFolderSubtree(p Project, sourceID string, drafts map[string]Request) (Project, CopyResult, error) {
	folders := p.Folders
	counts := make(map[string]int, len(folders))
	for _, f := range folders {
		counts[f.ID]++
	}
	source := -1
	for i, f := range folders {
		if f.ID == sourceID {
			source = i
			break
		}
	}
	if source < 0 {
		return p, CopyResult{}, fmt.Errorf("目录已不存在，请刷新目录")
	}
	subtree := FolderSubtreeIDs(folders, sourceID)
	originals := make([]Folder, 0, len(subtree))
	for _, f := range folders {
		if subtree[f.ID] {
			originals = append(originals, f)
		}
	}
	byID := make(map[string]Folder, len(folders))
	for _, f := range folders {
		byID[f.ID] = f
	}
	for _, folder := range originals {
		seen := map[string]bool{}
		current, ok := byID[folder.ID]
		for ok {
			if current.ID == "" || counts[current.ID] != 1 {
				return p, CopyResult{}, fmt.Errorf("目录标识缺失或重复，无法复制")
			}
			if seen[current.ID] {
				return p, CopyResult{}, fmt.Errorf("目录层级存在循环，无法复制")
			}
			seen[current.ID] = true
			if len(seen) > MaxFolderDepth {
				return p, CopyResult{}, fmt.Errorf("目录层级最多 %d 层", MaxFolderDepth)
			}
			if current.ParentID == "" {
				break
			}
			current, ok = byID[current.ParentID]
			if !ok {
				return p, CopyResult{}, fmt.Errorf("父目录已不存在，无法复制")
			}
		}
	}
	siblingNames := map[string]bool{}
	for _, f := range folders {
		if f.ParentID == folders[source].ParentID {
			siblingNames[strings.ToLower(strings.TrimSpace(f.Name))] = true
		}
	}
	base := strings.TrimSpace(folders[source].Name)
	if base == "" {
		base = "未命名目录"
	}
	name := ""
	for n := 1; ; n++ {
		suffix := " Copy"
		if n > 1 {
			suffix = fmt.Sprintf(" Copy %d", n)
		}
		runes := []rune(base)
		limit := 80 - utf8.RuneCountInString(suffix)
		if limit < 0 {
			limit = 0
		}
		if len(runes) > limit {
			runes = runes[:limit]
		}
		name = string(runes) + suffix
		if !siblingNames[strings.ToLower(name)] {
			break
		}
	}
	if _, err := ValidateFolderName(folders, name, folders[source].ParentID, ""); err != nil {
		return p, CopyResult{}, err
	}
	newIDs := make(map[string]string, len(originals))
	for _, f := range originals {
		id, err := newUUID()
		if err != nil {
			return p, CopyResult{}, fmt.Errorf("无法生成目录标识")
		}
		newIDs[f.ID] = id
	}
	copies := make([]Folder, 0, len(originals))
	for _, folder := range originals {
		requests := make([]Request, 0, len(folder.Requests))
		for _, request := range folder.Requests {
			copied := request
			if draft, ok := drafts[RequestDraftKey(folder.ID, request.ID)]; ok {
				copied = draft
			}
			id, err := newUUID()
			if err != nil {
				return p, CopyResult{}, fmt.Errorf("无法生成接口标识")
			}
			copied.ID = id
			requests = append(requests, copied)
		}
		remapped := map[string]string{}
		for _, child := range originals {
			if child.ParentID == folder.ID {
				remapped["folder:"+child.ID] = "folder:" + newIDs[child.ID]
			}
		}
		for i, request := range folder.Requests {
			remapped["request:"+request.ID] = "request:" + requests[i].ID
		}
		copied := folder
		copied.ID = newIDs[folder.ID]
		if folder.ID == sourceID {
			copied.Name = name
		} else {
			copied.ParentID = newIDs[folder.ParentID]
		}
		if len(folder.ChildOrder) > 0 {
			order := make([]string, 0, len(folder.ChildOrder))
			for _, key := range FolderChildKeys(folders, folder.ID) {
				if mapped, ok := remapped[key]; ok {
					order = append(order, mapped)
				}
			}
			copied.ChildOrder = order
		}
		copied.Requests = requests
		copies = append(copies, copied)
	}
	next := make([]Folder, 0, len(folders)+len(copies))
	next = append(next, folders[:source+1]...)
	next = append(next, copies...)
	next = append(next, folders[source+1:]...)
	next = InsertChildAfter(next, folders[source].ParentID, "folder:"+sourceID, "folder:"+newIDs[sourceID])
	result := CopyResult{FolderID: newIDs[sourceID], Name: name}
	for _, f := range copies {
		result.CopiedIDs = append(result.CopiedIDs, f.ID)
	}
	p.Folders = next
	return p, result, nil
}

// RequestDraftKey names the draft of one open request, for CopyFolderSubtree.
func RequestDraftKey(folderID, requestID string) string {
	return folderID + "\x00" + requestID
}

// MovePosition says where a dragged node lands relative to its target.
type MovePosition string

// Where a node may land.
const (
	MoveInside MovePosition = "inside"
	MoveBefore MovePosition = "before"
	MoveAfter  MovePosition = "after"
)

// RequestMove reports an interface that changed folder.
type RequestMove struct {
	ID       string
	FolderID string
}

type apiNode struct {
	kind   string // "folder" or "request"
	id     string
	folder Folder
}

func apiNodeAt(folders []Folder, key string) (apiNode, error) {
	switch {
	case strings.HasPrefix(key, "folder:"):
		id := strings.TrimPrefix(key, "folder:")
		var matches []Folder
		for _, f := range folders {
			if f.ID == id {
				matches = append(matches, f)
			}
		}
		if len(matches) == 0 {
			return apiNode{}, fmt.Errorf("目录已不存在，请刷新目录")
		}
		if id == "" || len(matches) != 1 {
			return apiNode{}, fmt.Errorf("目录标识缺失或重复，无法移动")
		}
		return apiNode{kind: "folder", id: id, folder: matches[0]}, nil
	case strings.HasPrefix(key, "request:"):
		id := strings.TrimPrefix(key, "request:")
		var matches []Folder
		for _, f := range folders {
			for _, r := range f.Requests {
				if r.ID == id {
					matches = append(matches, f)
					break
				}
			}
		}
		if len(matches) == 0 {
			return apiNode{}, fmt.Errorf("接口已不存在，请刷新目录")
		}
		if id == "" || len(matches) != 1 {
			return apiNode{}, fmt.Errorf("接口标识缺失或重复，无法移动")
		}
		parent := matches[0]
		repeats := 0
		for _, f := range folders {
			if f.ID == parent.ID {
				repeats++
			}
		}
		if parent.ID == "" || repeats != 1 {
			return apiNode{}, fmt.Errorf("目录标识缺失或重复，无法移动")
		}
		return apiNode{kind: "request", id: id, folder: parent}, nil
	}
	return apiNode{}, fmt.Errorf("请选择接口或目录进行移动")
}

// movePlan validates a move without changing anything, and reports the parent
// the node leaves and the one it lands in.
func movePlan(folders []Folder, sourceKey, targetKey string, position MovePosition) (apiNode, string, string, error) {
	if sourceKey == targetKey {
		return apiNode{}, "", "", fmt.Errorf("不能移动到自身")
	}
	source, err := apiNodeAt(folders, sourceKey)
	if err != nil {
		return apiNode{}, "", "", err
	}
	var target *apiNode
	if targetKey != "root" {
		t, err := apiNodeAt(folders, targetKey)
		if err != nil {
			return apiNode{}, "", "", err
		}
		target = &t
	}
	if position != MoveInside && position != MoveBefore && position != MoveAfter {
		return apiNode{}, "", "", fmt.Errorf("无效的移动位置")
	}
	if position == MoveInside && target != nil && target.kind == "request" {
		return apiNode{}, "", "", fmt.Errorf("接口只能放入目录")
	}
	if target == nil && position != MoveInside {
		return apiNode{}, "", "", fmt.Errorf("无效的根目录移动位置")
	}
	parentID := ""
	switch {
	case target == nil:
		parentID = ""
	case position == MoveInside:
		parentID = target.id
	case target.kind == "folder":
		parentID = target.folder.ParentID
	default:
		parentID = target.folder.ID
	}
	sourceParentID := source.folder.ParentID
	if source.kind == "request" {
		sourceParentID = source.folder.ID
		if parentID == "" {
			return apiNode{}, "", "", fmt.Errorf("接口必须放在目录内")
		}
	}
	byID := make(map[string]Folder, len(folders))
	counts := make(map[string]int, len(folders))
	for _, f := range folders {
		byID[f.ID] = f
		counts[f.ID]++
	}
	depth := func(id string) (int, error) {
		seen := 0
		visited := map[string]bool{}
		for id != "" {
			if visited[id] {
				return 0, fmt.Errorf("目录层级存在循环，无法移动")
			}
			if counts[id] != 1 {
				return 0, fmt.Errorf("父目录已不存在或标识重复，无法移动")
			}
			visited[id] = true
			seen++
			if seen > MaxFolderDepth {
				return 0, fmt.Errorf("目录层级不能超过 %d 层（根目录为第 1 层）", MaxFolderDepth)
			}
			id = byID[id].ParentID
		}
		return seen, nil
	}
	parentDepth, err := depth(parentID)
	if err != nil {
		return apiNode{}, "", "", err
	}
	if _, err := depth(source.folder.ID); err != nil {
		return apiNode{}, "", "", err
	}
	if target != nil {
		if _, err := depth(target.folder.ID); err != nil {
			return apiNode{}, "", "", err
		}
	}
	parents := []string{sourceParentID}
	if parentID != sourceParentID {
		parents = append(parents, parentID)
	}
	for _, parent := range parents {
		for _, f := range folders {
			if f.ParentID != parent {
				continue
			}
			if f.ID == "" || counts[f.ID] != 1 {
				return apiNode{}, "", "", fmt.Errorf("目录标识缺失或重复，无法移动")
			}
		}
		ids := map[string]bool{}
		if parent != "" {
			for _, r := range byID[parent].Requests {
				if r.ID == "" || ids[r.ID] {
					return apiNode{}, "", "", fmt.Errorf("接口标识缺失或重复，无法移动")
				}
				ids[r.ID] = true
			}
		}
	}
	if source.kind == "folder" {
		subtree := FolderSubtreeIDs(folders, source.id)
		if subtree[parentID] || (target != nil && target.kind == "folder" && subtree[target.id]) {
			return apiNode{}, "", "", fmt.Errorf("不能将目录移入自身或子目录")
		}
		oldDepth, err := depth(source.id)
		if err != nil {
			return apiNode{}, "", "", err
		}
		for _, f := range folders {
			if !subtree[f.ID] {
				continue
			}
			d, err := depth(f.ID)
			if err != nil {
				return apiNode{}, "", "", err
			}
			if parentDepth+d-oldDepth+1 > MaxFolderDepth {
				return apiNode{}, "", "", fmt.Errorf("目录层级最多 %d 层", MaxFolderDepth)
			}
		}
		if sourceParentID != parentID {
			lower := strings.ToLower(strings.TrimSpace(source.folder.Name))
			for _, f := range folders {
				if f.ID != source.id && f.ParentID == parentID && strings.ToLower(strings.TrimSpace(f.Name)) == lower {
					return apiNode{}, "", "", fmt.Errorf("同一父目录下已存在同名目录，请先重命名")
				}
			}
		}
	}
	return source, sourceParentID, parentID, nil
}

// CanMoveNode reports whether a move would be accepted, for menus and drops.
func CanMoveNode(folders []Folder, sourceKey, targetKey string, position MovePosition) bool {
	_, _, _, err := movePlan(folders, sourceKey, targetKey, position)
	return err == nil
}

// MoveNode moves a folder or request, keeping IDs and mixed order. It changes
// no request data and copies nothing.
func MoveNode(folders []Folder, sourceKey, targetKey string, position MovePosition) ([]Folder, string, *RequestMove, error) {
	source, sourceParentID, parentID, err := movePlan(folders, sourceKey, targetKey, position)
	if err != nil {
		return folders, "", nil, err
	}
	sourceOrder := make([]string, 0)
	for _, key := range FolderChildKeys(folders, sourceParentID) {
		if key != sourceKey {
			sourceOrder = append(sourceOrder, key)
		}
	}
	beforeOrder := FolderChildKeys(folders, parentID)
	destination := make([]string, 0, len(beforeOrder)+1)
	for _, key := range beforeOrder {
		if key != sourceKey {
			destination = append(destination, key)
		}
	}
	at := len(destination)
	if position != MoveInside {
		found := -1
		for i, key := range destination {
			if key == targetKey {
				found = i
				break
			}
		}
		if found < 0 {
			return folders, "", nil, fmt.Errorf("目标已不存在，请刷新目录")
		}
		at = found
		if position == MoveAfter {
			at++
		}
	}
	destination = append(destination, "")
	copy(destination[at+1:], destination[at:])
	destination[at] = sourceKey
	unchanged := sourceParentID == parentID && len(destination) == len(beforeOrder)
	if unchanged {
		for i, key := range destination {
			if beforeOrder[i] != key {
				unchanged = false
				break
			}
		}
	}
	var move *RequestMove
	if source.kind == "request" {
		move = &RequestMove{ID: source.id, FolderID: parentID}
	}
	if unchanged {
		return folders, parentID, move, nil
	}
	next := append([]Folder(nil), folders...)
	requestIndex := -1
	for i := range next {
		if next[i].ID == source.folder.ID {
			for j, r := range next[i].Requests {
				if r.ID == source.id {
					requestIndex = j
					break
				}
			}
			break
		}
	}
	if source.kind == "folder" {
		for i := range next {
			if next[i].ID == source.id {
				next[i].ParentID = parentID
				break
			}
		}
	} else if sourceParentID != parentID && requestIndex >= 0 {
		var request Request
		for i := range next {
			if next[i].ID == sourceParentID {
				request = next[i].Requests[requestIndex]
				next[i].Requests = append(append([]Request(nil), next[i].Requests[:requestIndex]...), next[i].Requests[requestIndex+1:]...)
				break
			}
		}
		for i := range next {
			if next[i].ID == parentID {
				next[i].Requests = append(append([]Request(nil), next[i].Requests...), request)
				break
			}
		}
	}
	orders := map[string][]string{sourceParentID: sourceOrder}
	orders[parentID] = destination
	for i := range next {
		keys, ok := orders[next[i].ID]
		if !ok {
			continue
		}
		requests := make(map[string]Request, len(next[i].Requests))
		for _, r := range next[i].Requests {
			requests["request:"+r.ID] = r
		}
		ordered := make([]Request, 0, len(keys))
		for _, key := range keys {
			if r, ok := requests[key]; ok {
				ordered = append(ordered, r)
			}
		}
		next[i].ChildOrder = keys
		next[i].Requests = ordered
	}
	for parent, keys := range orders {
		var indexes []int
		byKey := map[string]Folder{}
		for i, f := range next {
			if f.ParentID == parent {
				indexes = append(indexes, i)
				byKey["folder:"+f.ID] = f
			}
		}
		ordered := make([]Folder, 0, len(indexes))
		for _, key := range keys {
			if f, ok := byKey[key]; ok {
				ordered = append(ordered, f)
			}
		}
		if len(ordered) != len(indexes) {
			continue
		}
		for j, i := range indexes {
			next[i] = ordered[j]
		}
	}
	return next, parentID, move, nil
}

// NewID makes an identifier for a new folder or request, as the React
// workbench's crypto.randomUUID did.
func NewID() (string, error) { return newUUID() }

// newUUID makes the identifier a copied folder or request gets.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
