package apifox

import "fmt"

const maxFolderDepth = 32 // A root folder is at depth 1.

// validateFolderHierarchy checks only relationships, never rewrites folders or
// validates historical names. Unreferenced roots may retain empty/duplicate IDs;
// every ID participating in a relationship must identify exactly one folder.
func validateFolderHierarchy(folders []Folder) error {
	hasParents := false
	for _, folder := range folders {
		if folder.ParentID != "" {
			hasParents = true
			break
		}
	}
	if !hasParents {
		return nil // Preserve legacy flat projects without imposing new limits.
	}

	byID := make(map[string]int, len(folders))
	for i, folder := range folders {
		if folder.ID == "" {
			continue
		}
		if _, exists := byID[folder.ID]; exists {
			byID[folder.ID] = -1 // Never arbitrarily choose among duplicate IDs.
		} else {
			byID[folder.ID] = i
		}
	}

	depths := make([]int, len(folders))
	for i, folder := range folders {
		if folder.ParentID == "" {
			depths[i] = 1
			continue
		}
		if folder.ID == "" {
			return fmt.Errorf("第 %d 个目录设置了父目录但缺少 id", i+1)
		}
		if byID[folder.ID] < 0 {
			return fmt.Errorf("目录 id %q 重复，无法设置父子关系", folder.ID)
		}
		if folder.ParentID == folder.ID {
			return fmt.Errorf("目录 %q 不能以自身为父目录", folder.ID)
		}
		parent, exists := byID[folder.ParentID]
		if !exists {
			return fmt.Errorf("目录 %q 的父目录 %q 不存在", folder.ID, folder.ParentID)
		}
		if parent < 0 {
			return fmt.Errorf("目录 %q 的父目录 id %q 不唯一", folder.ID, folder.ParentID)
		}
	}

	// Iteratively follow parent links, memoizing completed depths. -1 marks the
	// current path for cycle detection. Each node is visited at most once, and
	// even malformed deep chains use a fixed-size path rather than recursion.
	var path [maxFolderDepth]int
	for start := range folders {
		node, size := start, 0
		for depths[node] == 0 {
			if size == len(path) {
				return fmt.Errorf("目录层级不能超过 %d 层（根目录为第 1 层）", maxFolderDepth)
			}
			depths[node] = -1
			path[size] = node
			size++
			node = byID[folders[node].ParentID]
		}
		if depths[node] < 0 {
			return fmt.Errorf("目录 %q 的父子关系存在循环", folders[node].ID)
		}
		depth := depths[node]
		for size > 0 {
			size--
			depth++
			if depth > maxFolderDepth {
				return fmt.Errorf("目录层级不能超过 %d 层（根目录为第 1 层）", maxFolderDepth)
			}
			depths[path[size]] = depth
		}
	}
	return nil
}
