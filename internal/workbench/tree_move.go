package workbench

import (
	"strings"

	"godraw/internal/apifox"
)

// treeDrag is the value a tree row drags: a folder's or a request's key.
type treeDrag struct{ Key string }

// moveTreeNode moves the dragged folder or request onto the target row:
// onto a folder it goes inside, onto a request it goes into that request's
// folder just before it.
func (a *App) moveTreeNode(dragKey, targetKey string) {
	if dragKey == "" || dragKey == targetKey {
		return
	}
	targetFolder := strings.HasPrefix(targetKey, "folder:")
	if strings.HasPrefix(dragKey, "folder:") {
		a.moveFolderTo(strings.TrimPrefix(dragKey, "folder:"), targetKey, targetFolder)
		return
	}
	a.moveRequestTo(strings.TrimPrefix(dragKey, "request:"), targetKey, targetFolder)
}

func (a *App) moveFolderTo(id, targetKey string, targetFolder bool) {
	parent := ""
	if targetFolder {
		parent = strings.TrimPrefix(targetKey, "folder:")
	} else {
		parent = a.folderOfRequest(strings.TrimPrefix(targetKey, "request:"))
	}
	if parent == id {
		return
	}
	// A folder cannot move inside itself.
	if apifox.FolderSubtreeIDs(a.project.Folders, id)[parent] {
		a.showToast("不能移动到自己的子目录")
		return
	}
	folder, ok := a.folderByID(id)
	if !ok {
		return
	}
	if folder.ParentID == parent {
		return
	}
	folder.ParentID = parent
	if parent != "" {
		a.setFolderOpen("folder:"+parent, true)
	}
	a.requestSave()
}

func (a *App) moveRequestTo(requestID, targetKey string, targetFolder bool) {
	_, source, ok := a.requestLocation(requestID)
	if !ok {
		return
	}
	target, before := "", ""
	if targetFolder {
		target = strings.TrimPrefix(targetKey, "folder:")
		if target == "root" {
			target = ""
		}
	} else {
		before = strings.TrimPrefix(targetKey, "request:")
		_, target, ok = a.requestLocation(before)
		if !ok {
			return
		}
	}
	srcList, dstList := a.requestList(source), a.requestList(target)
	if srcList == nil || dstList == nil {
		return
	}
	index := -1
	for i := range *srcList {
		if (*srcList)[i].ID == requestID {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	moved := (*srcList)[index]
	// The open draft is what the user sees, so it is what moves.
	for _, t := range a.tabs {
		if t.folderID == source && t.request.ID == requestID {
			moved = t.request
			t.folderID = target
			break
		}
	}
	*srcList = append((*srcList)[:index], (*srcList)[index+1:]...)
	insert := len(*dstList)
	if before != "" {
		for i := range *dstList {
			if (*dstList)[i].ID == before {
				insert = i
				break
			}
		}
	}
	*dstList = append(*dstList, apifox.Request{})
	copy((*dstList)[insert+1:], (*dstList)[insert:])
	(*dstList)[insert] = moved
	if target != "" {
		a.setFolderOpen("folder:"+target, true)
	}
	if source != "" && source != target {
		a.setFolderOpen("folder:"+source, true)
	}
	a.requestSave()
}

// requestList is the slice holding a folder's requests, or the root's.
func (a *App) requestList(folderID string) *[]apifox.Request {
	if folderID == "" {
		return &a.project.Requests
	}
	if folder, ok := a.folderByID(folderID); ok {
		return &folder.Requests
	}
	return nil
}

// moveRequestToRoot moves a request into the root's folder.
func (a *App) moveRequestToRoot(requestID string) {
	// The root is a real home for requests: folderID "" is the top level.
	a.moveRequestTo(requestID, "", true)
}

// applyPendingMove carries out a drop after the tree has been built, as a move
// rewrites the rows being drawn.
func (a *App) applyPendingMove() {
	if a.moveDrag == "" {
		return
	}
	drag, target := a.moveDrag, a.moveTarget
	a.moveDrag, a.moveTarget = "", ""
	if target == "root" && strings.HasPrefix(drag, "request:") {
		// Requests live in a folder: the virtual root puts them in the first
		// root folder, creating 默认目录 when the project has none.
		a.moveRequestToRoot(strings.TrimPrefix(drag, "request:"))
		return
	}
	a.moveTreeNode(drag, target)
}
