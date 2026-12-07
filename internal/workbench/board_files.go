package workbench

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"godraw/internal/doc"
)

func listBoardFiles(dir string) ([]*boardDoc, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	dir, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var list []*boardDoc
	for _, entry := range entries {
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".tldr") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		list = append(list, &boardDoc{
			path: filepath.Join(dir, entry.Name()), name: boardFileName(entry.Name()),
			info: info, updated: info.ModTime(),
		})
	}
	return list, nil
}

func loadBoardFiles(paths []string) ([]boardFile, error) {
	var list []boardFile
	var errs []error
	for _, path := range paths {
		file, err := readBoardFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s：%w", filepath.Base(path), err))
			continue
		}
		list = append(list, file)
	}
	return list, errors.Join(errs...)
}

func boardSaveTarget(path string) (boardFile, error) {
	if !strings.EqualFold(filepath.Ext(path), ".tldr") {
		return boardFile{}, errors.New("请使用 .tldr 扩展名")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return boardFile{}, err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return boardFile{}, err
	}
	path = filepath.Join(dir, filepath.Base(abs))
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return boardFile{path: path}, nil
	}
	if err != nil {
		return boardFile{}, err
	}
	if !info.Mode().IsRegular() {
		return boardFile{}, errors.New("请选择普通文件")
	}
	return boardFile{path: path, info: info}, nil
}

// boardFile is the result of reading or writing a drawing. Only the UI thread
// installs it in a boardDoc.
type boardFile struct {
	path    string
	drawing *doc.Drawing
	info    os.FileInfo
}

func readBoardFile(path string) (boardFile, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return boardFile{}, err
	}
	// Edit the actual file when the user opened it through a symbolic link.
	path, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return boardFile{}, err
	}
	if stat, err := os.Stat(path); err != nil {
		return boardFile{}, err
	} else if !stat.Mode().IsRegular() {
		return boardFile{}, fmt.Errorf("不是普通文件：%s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return boardFile{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return boardFile{}, err
	}
	if !info.Mode().IsRegular() {
		return boardFile{}, fmt.Errorf("不是普通文件：%s", path)
	}
	d, err := doc.Read(f)
	if err != nil {
		return boardFile{}, err
	}
	after, err := f.Stat()
	if err != nil {
		return boardFile{}, err
	}
	if !sameBoardFile(info, after) {
		return boardFile{}, errors.New("读取时文件已变更，请重新打开")
	}
	return boardFile{path: path, drawing: d, info: after}, nil
}

func sameBoardFile(before, after os.FileInfo) bool {
	return before != nil && after != nil && os.SameFile(before, after) &&
		before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}

// writeBoardFile publishes a finished .tldr beside the original. A new draft
// takes an unused name; an existing drawing is replaced only if it still
// matches the file that was read. Save As supplies an explicitly chosen path.
func writeBoardFile(dir, name string, file boardFile) (boardFile, error) {
	if file.drawing == nil {
		return boardFile{}, errors.New("没有可保存的文档")
	}
	if file.path != "" {
		dir = filepath.Dir(file.path)
	} else {
		if dir == "" {
			return boardFile{}, errors.New("无法定位文档目录，请另存为")
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return boardFile{}, err
		}
	}
	tmp, err := os.CreateTemp(dir, ".godraw-*.tmp")
	if err != nil {
		return boardFile{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if file.info != nil {
		if err := tmp.Chmod(file.info.Mode().Perm()); err != nil {
			return boardFile{}, err
		}
	}
	if err := doc.Write(tmp, file.drawing); err != nil {
		return boardFile{}, err
	}
	if err := tmp.Sync(); err != nil {
		return boardFile{}, err
	}
	info, err := tmp.Stat()
	if err != nil {
		return boardFile{}, err
	}
	if err := tmp.Close(); err != nil {
		return boardFile{}, err
	}

	if file.path == "" {
		for n := 1; ; n++ {
			base := name
			if n > 1 {
				base = fmt.Sprintf("%s %d", name, n)
			}
			path := filepath.Join(dir, base+".tldr")
			err := os.Link(tmp.Name(), path)
			if os.IsExist(err) {
				continue
			}
			if err != nil {
				return boardFile{}, err
			}
			file.path = path
			break
		}
	} else if file.info == nil {
		// A Save As to a previously unused name must not clobber a new file.
		if err := os.Link(tmp.Name(), file.path); err != nil {
			return boardFile{}, err
		}
	} else {
		current, err := os.Lstat(file.path)
		if err != nil || !sameBoardFile(file.info, current) {
			return boardFile{}, errors.New("文件已在外部更改或移除，请另存为")
		}
		if err := os.Rename(tmp.Name(), file.path); err != nil {
			return boardFile{}, err
		}
	}
	file.info = info
	return file, nil
}

func boardFileName(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
