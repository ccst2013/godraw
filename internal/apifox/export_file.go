package apifox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// writeExportFile is called only after the user accepts the native save dialog.
// The original file is preserved on write failure; never follow destination symlinks.
func writeExportFile(path string, result ExportResult) error {
	if result.Format != "json" && result.Format != "yaml" {
		return errors.New("导出格式必须为 JSON 或 YAML")
	}
	if len(result.Content) == 0 || len(result.Content) > 8<<20 {
		return errors.New("导出内容为空或超过 8 MiB")
	}
	ext := strings.ToLower(filepath.Ext(path))
	if (result.Format == "json" && ext != ".json") || (result.Format == "yaml" && ext != ".yaml" && ext != ".yml") {
		return errors.New("文件扩展名与导出格式不一致")
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("不能覆盖符号链接或非普通文件")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".openapi-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.WriteString(result.Content); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// saveExportSelection separates native UI choice from file writing for tests.
func saveExportSelection(result ExportResult, storePath string, choose func() (string, error)) (bool, error) {
	if result.Format != "json" && result.Format != "yaml" {
		return false, errors.New("未知导出格式")
	}
	if len(result.Content) == 0 || len(result.Content) > 8<<20 {
		return false, errors.New("导出内容为空或超过 8 MiB")
	}
	path, err := choose()
	if err != nil || path == "" {
		return false, err
	}
	if filepath.Ext(path) == "" {
		path += "." + result.Format
	}
	// Resolve parent symlinks so config-dir aliases cannot bypass protection.
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return false, err
	}
	clean, err := filepath.Abs(filepath.Join(dir, filepath.Base(path)))
	if err != nil {
		return false, err
	}
	protectedDir, err := filepath.EvalSymlinks(filepath.Dir(storePath))
	if err != nil {
		return false, err
	}
	// Check both lexical and resolved paths: aliases into managed storage and
	// symlinks from managed storage outwards must not bypass this boundary.
	for _, candidate := range []string{path, clean} {
		for _, root := range []string{filepath.Dir(storePath), protectedDir} {
			if protectedExportPath(candidate, root, filepath.Base(storePath)) {
				return false, errors.New("不能覆盖应用配置或项目存储文件")
			}
		}
	}
	// Check intermediate resolved parents too. A workspace alias followed by
	// an outward symlink would otherwise hide the managed directory at both ends.
	for parent := filepath.Dir(path); ; parent = filepath.Dir(parent) {
		resolved, err := filepath.EvalSymlinks(parent)
		if err != nil {
			return false, err
		}
		if protectedExportPath(resolved, protectedDir, filepath.Base(storePath)) {
			return false, errors.New("不能覆盖应用项目存储文件")
		}
		if filepath.Dir(parent) == parent {
			break
		}
	}
	for _, name := range []string{"projects", ".trash", "uploads"} {
		if resolved, err := filepath.EvalSymlinks(filepath.Join(protectedDir, name)); err == nil && exportPathWithin(clean, resolved) {
			return false, errors.New("不能覆盖应用项目存储文件")
		}
	}
	if err := writeExportFile(clean, result); err != nil {
		return false, err
	}
	return true, nil
}

func protectedExportPath(path, root, legacyName string) bool {
	path, err := filepath.Abs(path)
	if err != nil {
		return true
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return true
	}
	for _, name := range []string{legacyName, legacyName + ".v1.bak", "mock.json", "projects.json"} {
		if strings.EqualFold(path, filepath.Join(root, name)) {
			return true
		}
	}
	return exportPathWithin(path, filepath.Join(root, "projects")) || exportPathWithin(path, filepath.Join(root, ".trash")) || exportPathWithin(path, filepath.Join(root, "uploads"))
}

func exportPathWithin(path, dir string) bool {
	path, pathErr := filepath.Abs(path)
	dir, dirErr := filepath.Abs(dir)
	if pathErr != nil || dirErr != nil {
		return true
	}
	return strings.EqualFold(path, dir) || (len(path) > len(dir) && strings.EqualFold(path[:len(dir)], dir) && path[len(dir)] == byte(filepath.Separator))
}
