package apifox

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const projectIndexFile = "projects.json"

// The index contains only identity and whitelisted relative file references.
// Names/counts/timestamps are always read from the actual project files.
// All helpers in this file run with Store.mu held (except constructor setup).
type projectIndex struct {
	Version         int                 `json:"version"`
	ActiveProjectID string              `json:"activeProjectId"`
	Projects        []projectIndexEntry `json:"projects"`
}

type projectIndexEntry struct {
	ID   string `json:"id"`
	File string `json:"file"`
}

var managedProjectID = regexp.MustCompile(`^proj-[0-9a-f]{32}$`)

func newProjectID() (string, error) {
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "", err
	}
	return "proj-" + hex.EncodeToString(entropy[:]), nil
}

func validateProjectName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 80 {
		return "", fmt.Errorf("项目名称必须为 1–80 个字符")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("项目名称不能包含控制字符")
		}
	}
	return name, nil
}

func checkProjectName(catalog ProjectCatalog, exceptID, name string) error {
	for _, p := range catalog.Projects {
		if p.ID != exceptID && strings.EqualFold(strings.TrimSpace(p.Name), name) {
			return fmt.Errorf("项目名称已存在")
		}
	}
	return nil
}

func (index *projectIndex) entry(id string) *projectIndexEntry {
	for i := range index.Projects {
		if index.Projects[i].ID == id {
			return &index.Projects[i]
		}
	}
	return nil
}

func (s *Store) readIndex() (*projectIndex, error) {
	path, err := s.safeFile(projectIndexFile)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil // Only absence permits the legacy single-project behavior.
	}
	if err != nil {
		return nil, err
	}
	var index projectIndex
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&index); err != nil {
		return nil, fmt.Errorf("项目索引损坏，已保留原文件: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("项目索引包含多余内容，已保留原文件")
	}
	if index.Version != 1 || index.ActiveProjectID == "" || len(index.Projects) == 0 {
		return nil, fmt.Errorf("项目索引版本或内容无效，已保留原文件")
	}
	ids, files := map[string]bool{}, map[string]bool{}
	for _, entry := range index.Projects {
		if entry.ID == "" || ids[entry.ID] || files[entry.File] {
			return nil, fmt.Errorf("项目索引包含空标识或重复条目")
		}
		// A legacy ID is opaque, even if it contains slashes. It is never a path.
		if entry.File != filepath.Base(s.path) &&
			(!managedProjectID.MatchString(entry.ID) || entry.File != "projects/"+entry.ID+"/project.json") {
			return nil, fmt.Errorf("项目索引包含不安全的文件引用")
		}
		if _, err := s.safeFile(entry.File); err != nil {
			return nil, err
		}
		ids[entry.ID], files[entry.File] = true, true
	}
	if index.entry(index.ActiveProjectID) == nil {
		return nil, fmt.Errorf("项目索引的当前项目不存在")
	}
	return &index, nil
}

func (s *Store) writeIndex(index *projectIndex) error {
	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return err
	}
	return s.atomicWrite(projectIndexFile, data)
}

func (s *Store) ensureIndex() (*projectIndex, error) {
	index, err := s.readIndex()
	if err != nil || index != nil {
		return index, err
	}
	file := filepath.Base(s.path)
	p, err := s.readProjectFile(file)
	if os.IsNotExist(err) {
		p, err = normalizeProject(defaultProject())
		if err == nil {
			err = s.saveProjectFile(file, p, true)
		}
	}
	if err != nil {
		return nil, err
	}
	// Existing legacy project bytes (including formatting/v1 params) are untouched.
	index = &projectIndex{Version: 1, ActiveProjectID: p.ID, Projects: []projectIndexEntry{{ID: p.ID, File: file}}}
	if err := s.writeIndex(index); err != nil {
		return nil, err
	}
	return index, nil
}

func (s *Store) readIndexedProject(index *projectIndex, id string) (Project, error) {
	entry := index.entry(id)
	if entry == nil {
		return Project{}, fmt.Errorf("项目不存在")
	}
	p, err := s.readProjectFile(entry.File)
	if err != nil {
		return Project{}, fmt.Errorf("读取项目 %q 失败: %w", id, err)
	}
	if p.ID != id {
		return Project{}, fmt.Errorf("项目文件与索引的 id 不一致，已保留原文件")
	}
	return p, nil
}

func (s *Store) summary(index *projectIndex, p Project) (ProjectSummary, error) {
	path, err := s.safeFile(index.entry(p.ID).File)
	if err != nil {
		return ProjectSummary{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return ProjectSummary{}, err
	}
	result := ProjectSummary{
		ID: p.ID, Name: p.Name, EnvironmentCount: len(p.Environments), ScenarioCount: len(p.Scenarios),
		UpdatedAt: info.ModTime().UTC().Format(time.RFC3339), Active: p.ID == index.ActiveProjectID,
	}
	for _, folder := range p.Folders {
		result.RequestCount += len(folder.Requests)
	}
	return result, nil
}

func (s *Store) catalog(index *projectIndex) (ProjectCatalog, error) {
	result := ProjectCatalog{ActiveProjectID: index.ActiveProjectID, Projects: make([]ProjectSummary, 0, len(index.Projects))}
	for _, entry := range index.Projects {
		p, err := s.readIndexedProject(index, entry.ID)
		if err != nil {
			return ProjectCatalog{}, err
		}
		summary, err := s.summary(index, p)
		if err != nil {
			return ProjectCatalog{}, err
		}
		result.Projects = append(result.Projects, summary)
	}
	return result, nil
}

func (s *Store) ListProjects() (ProjectCatalog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.ensureIndex()
	if err != nil {
		return ProjectCatalog{}, err
	}
	return s.catalog(index)
}

func (s *Store) CreateProject(name string) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, err := validateProjectName(name)
	if err != nil {
		return Project{}, err
	}
	index, err := s.ensureIndex()
	if err != nil {
		return Project{}, err
	}
	catalog, err := s.catalog(index)
	if err != nil {
		return Project{}, err
	}
	if err := checkProjectName(catalog, "", name); err != nil {
		return Project{}, err
	}
	id, err := newProjectID()
	if err != nil {
		return Project{}, err
	}
	if index.entry(id) != nil {
		return Project{}, fmt.Errorf("项目标识冲突，请重试")
	}
	if err := s.ensureDir("projects"); err != nil {
		return Project{}, err
	}
	dir, err := s.safePath("projects/"+id, true)
	if err != nil {
		return Project{}, err
	}
	// Exclusive directory creation prevents overwriting even an unindexed project.
	if err := os.Mkdir(dir, 0o700); err != nil {
		return Project{}, err
	}
	p := Project{ID: id, Name: name, Folders: []Folder{}, Environments: []Environment{}, Scenarios: []TestScenario{}}
	file := "projects/" + id + "/project.json"
	if err := s.saveProjectFile(file, p, true); err != nil {
		return Project{}, err
	}
	index.Projects = append(index.Projects, projectIndexEntry{ID: id, File: file})
	if err := s.writeIndex(index); err != nil {
		// Keep the unindexed file for recovery; never undo writes by deleting data.
		return Project{}, err
	}
	return p, nil
}

func (s *Store) SwitchProject(id string) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.ensureIndex()
	if err != nil {
		return Project{}, err
	}
	p, err := s.readIndexedProject(index, id)
	if err != nil {
		return Project{}, err
	}
	if index.ActiveProjectID != id {
		index.ActiveProjectID = id
		if err := s.writeIndex(index); err != nil {
			return Project{}, err
		}
	}
	// No memory cache is published: subsequent Load always consults the disk index.
	return p, nil
}

func (s *Store) RenameProject(id, name string) (ProjectCatalog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, err := validateProjectName(name)
	if err != nil {
		return ProjectCatalog{}, err
	}
	index, err := s.ensureIndex()
	if err != nil {
		return ProjectCatalog{}, err
	}
	p, err := s.readIndexedProject(index, id)
	if err != nil {
		return ProjectCatalog{}, err
	}
	catalog, err := s.catalog(index)
	if err != nil {
		return ProjectCatalog{}, err
	}
	if err := checkProjectName(catalog, id, name); err != nil {
		return ProjectCatalog{}, err
	}
	p.Name = name
	if err := s.saveProjectFile(index.entry(id).File, p, false); err != nil {
		return ProjectCatalog{}, err
	}
	return s.catalog(index)
}

func (s *Store) DeleteProject(id string) (ProjectCatalog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.ensureIndex()
	if err != nil {
		return ProjectCatalog{}, err
	}
	entry := index.entry(id)
	if entry == nil {
		return ProjectCatalog{}, fmt.Errorf("项目不存在")
	}
	if len(index.Projects) == 1 {
		return ProjectCatalog{}, fmt.Errorf("不能删除最后一个项目")
	}
	if id == index.ActiveProjectID {
		return ProjectCatalog{}, fmt.Errorf("不能删除当前项目，请先切换项目")
	}
	file := entry.File
	for i, entry := range index.Projects {
		if entry.ID == id {
			index.Projects = append(index.Projects[:i], index.Projects[i+1:]...)
			break
		}
	}
	// Validate the remaining catalog before committing. A corrupt inactive file
	// can be removed from the catalog without ever parsing or destroying its bytes.
	catalog, err := s.catalog(index)
	if err != nil {
		return ProjectCatalog{}, err
	}
	if err := s.writeIndex(index); err != nil {
		return ProjectCatalog{}, err
	}
	// The index removal is the commit. Archival is best effort AFTER commit:
	// failure leaves an unindexed original, never a dangling catalog or data loss.
	s.archiveProject(file)
	return catalog, nil
}

func (s *Store) archiveProject(file string) {
	if err := s.ensureDir(".trash"); err != nil {
		return
	}
	source, err := s.safeFile(file)
	if err != nil {
		return
	}
	id, err := newProjectID()
	if err != nil {
		return
	}
	dir, err := s.safePath(".trash/"+id, true)
	if err != nil || os.Mkdir(dir, 0o700) != nil {
		return
	}
	// Rename only the known regular file, never a tree or a user-supplied ID path.
	// Legacy migration backups and all other files remain at their original paths.
	_ = os.Rename(source, filepath.Join(dir, "project.json"))
}

// Root itself must not be a symlink. OS-owned ancestors may be aliases (e.g.
// macOS /var -> /private/var); all components within the workspace are checked.
func (s *Store) ensureRoot() error {
	root := filepath.Dir(s.path)
	if info, err := os.Lstat(root); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("项目存储目录不能是符号链接或非目录")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	// Restrict broad permissions, but never undo an intentionally read-only root.
	return os.Chmod(root, info.Mode().Perm()&0o700)
}

func (s *Store) safeFile(file string) (string, error) { return s.safePath(file, false) }

func (s *Store) safePath(relative string, directory bool) (string, error) {
	if !filepath.IsLocal(relative) || strings.Contains(relative, "\\") || filepath.ToSlash(filepath.Clean(relative)) != relative || relative == "." {
		return "", fmt.Errorf("不安全的项目文件路径")
	}
	root := filepath.Dir(s.path)
	path := filepath.Join(root, filepath.FromSlash(relative))
	if info, err := os.Lstat(root); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("项目存储目录不能是符号链接或非目录")
		}
	} else if os.IsNotExist(err) {
		return path, nil
	} else {
		return "", err
	}
	parts := strings.Split(relative, "/")
	for i, part := range parts {
		root = filepath.Join(root, part)
		info, err := os.Lstat(root)
		if os.IsNotExist(err) {
			return path, nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("项目存储不能包含符号链接: %s", relative)
		}
		if i < len(parts)-1 || directory {
			if !info.IsDir() {
				return "", fmt.Errorf("项目存储路径不是目录: %s", relative)
			}
		} else if !info.Mode().IsRegular() {
			return "", fmt.Errorf("项目存储路径不是普通文件: %s", relative)
		}
	}
	return path, nil
}

func (s *Store) ensureDir(relative string) error {
	if err := s.ensureRoot(); err != nil {
		return err
	}
	path, err := s.safePath(relative, true)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	return os.Chmod(path, 0o700)
}

func (s *Store) atomicWrite(file string, data []byte) error {
	if err := s.ensureRoot(); err != nil {
		return err
	}
	path, err := s.safeFile(file)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".project-*.tmp") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := s.safeFile(file); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	// Rename is the commit point. Best-effort directory fsync improves crash
	// durability; a post-commit sync error must not pretend the rename rolled back.
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}
