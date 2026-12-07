package apifox

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store serializes all project/catalog access. path always names the legacy
// workspace project file; the active project's path is resolved from the index.
type Store struct {
	mu   sync.Mutex
	path string
}

func NewStore() (*Store, error) {
	dir := os.Getenv("GODRAW_WORKBENCH_DATA_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(base, "godraw-workbench")
	}
	s := &Store{path: filepath.Join(dir, "project.json")}
	if err := s.ensureRoot(); err != nil {
		return nil, err
	}
	return s, nil
}

// Path stays stable across switches: main uses its directory for global mock.json.
func (s *Store) Path() string { return s.path }

func (s *Store) Load() (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *Store) loadLocked() (Project, error) {
	index, err := s.readIndex()
	if err != nil {
		return Project{}, err
	}
	if index != nil {
		return s.readIndexedProject(index, index.ActiveProjectID)
	}
	p, err := s.readProjectFile(filepath.Base(s.path))
	if os.IsNotExist(err) {
		return normalizeProject(defaultProject())
	}
	return p, err
}

func (s *Store) Save(p Project) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(p)
}

func (s *Store) saveLocked(p Project) error {
	index, err := s.readIndex()
	if err != nil {
		return err
	}
	file := filepath.Base(s.path)
	if index != nil {
		if p.ID != index.ActiveProjectID {
			return fmt.Errorf("项目已切换，拒绝保存非当前项目")
		}
		name, err := validateProjectName(p.Name)
		if err != nil {
			return err
		}
		catalog, err := s.catalog(index)
		if err != nil {
			return err
		}
		if err := checkProjectName(catalog, p.ID, name); err != nil {
			return err
		}
		p.Name = name
		file = index.entry(p.ID).File
	}
	return s.saveProjectFile(file, p, index == nil)
}

// Reset holds the same lock for load + save, so switching cannot redirect it.
func (s *Store) Reset() (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.loadLocked()
	if err != nil {
		return Project{}, err
	}
	p := defaultProject()
	p.ID, p.Name = current.ID, current.Name
	p, err = normalizeProject(p)
	if err != nil {
		return Project{}, err
	}
	// Reset is not a rename: retain even an untrimmed historical legacy name.
	index, err := s.readIndex()
	if err != nil {
		return Project{}, err
	}
	file := filepath.Base(s.path)
	if index != nil {
		if index.ActiveProjectID != current.ID {
			return Project{}, fmt.Errorf("项目已切换，拒绝重置非当前项目")
		}
		file = index.entry(current.ID).File
	}
	if err = s.saveProjectFile(file, p, index == nil); err != nil {
		return Project{}, err
	}
	return p, nil
}

func (s *Store) readProjectFile(file string) (Project, error) {
	path, err := s.safeFile(file)
	if err != nil {
		return Project{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Project{}, err
	}
	return decodeStoredProject(data)
}

func decodeStoredProject(data []byte) (Project, error) {
	var p Project
	if err := json.Unmarshal(data, &p); err != nil {
		return p, fmt.Errorf("项目文件损坏，已保留原文件: %w", err)
	}
	if p.ID == "" {
		return p, fmt.Errorf("项目文件缺少 id，已保留原文件")
	}
	return normalizeProject(p)
}

func (s *Store) saveProjectFile(file string, p Project, allowMissing bool) error {
	p, err := normalizeProject(p)
	if err != nil {
		return err
	}
	if p.ID == "" {
		return fmt.Errorf("项目缺少 id")
	}
	path, err := s.safeFile(file)
	if err != nil {
		return err
	}
	// Preserve exact v1 bytes before an ordinary save, never during catalog init.
	old, readErr := os.ReadFile(path)
	if readErr == nil {
		if _, err := decodeStoredProject(old); err != nil {
			return fmt.Errorf("原项目文件损坏，拒绝覆盖: %w", err)
		}
		var previous Project
		if err := json.Unmarshal(old, &previous); err != nil {
			return err
		}
		if hasLegacyParameters(previous) {
			backupPath, err := s.safeFile(file + ".v1.bak")
			if err != nil {
				return err
			}
			backup, err := os.OpenFile(backupPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil && !os.IsExist(err) {
				return err
			}
			if err == nil {
				_, writeErr := backup.Write(old)
				if writeErr == nil {
					writeErr = backup.Sync()
				}
				closeErr := backup.Close()
				if writeErr != nil || closeErr != nil {
					os.Remove(backupPath)
					return fmt.Errorf("迁移备份失败: %v %v", writeErr, closeErr)
				}
			}
		}
	} else if !allowMissing || !os.IsNotExist(readErr) {
		return readErr
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return s.atomicWrite(file, data)
}

func defaultProject() Project {
	return Project{
		ID:   "proj-default",
		Name: "示例项目",
		Environments: []Environment{
			{ID: "env-test", Name: "测试环境", Variables: []KV{
				{Enabled: true, Key: "baseUrl", Value: "https://httpbin.org"},
				{Enabled: true, Key: "token", Value: "demo-token"},
			}},
			{ID: "env-prod", Name: "生产环境", IsProd: true, Variables: []KV{
				{Enabled: true, Key: "baseUrl", Value: "https://postman-echo.com"},
				{Enabled: true, Key: "token", Value: ""},
			}},
		},
		ActiveEnvID: "env-test",
		Folders: []Folder{
			{ID: "f1", Name: "用户模块", Requests: []Request{
				{ID: "r1", Name: "获取当前用户", Method: "GET", URL: "{{baseUrl}}/get",
					Headers: []KV{{Enabled: true, Key: "Authorization", Value: "Bearer {{token}}"}},
					Params:  []KV{{Enabled: true, Key: "q", Value: "hello"}}, BodyType: "none", AuthType: "none"},
				{ID: "r2", Name: "创建用户", Method: "POST", URL: "{{baseUrl}}/post",
					BodyType: "json", AuthType: "none",
					Headers: []KV{{Enabled: true, Key: "Content-Type", Value: "application/json"}},
					Body:    "{\n  \"name\": \"张三\",\n  \"role\": \"admin\"\n}"},
			}},
			{ID: "f2", Name: "公共接口", Requests: []Request{
				{ID: "r3", Name: "延迟响应", Method: "GET", URL: "{{baseUrl}}/delay/2",
					BodyType: "none", AuthType: "none"},
			}},
		},
		Scenarios: []TestScenario{
			{ID: "sc1", Name: "基础连通性检查", Steps: []TestStep{
				{Name: "GET /get", Request: Request{ID: "s1", Name: "GET /get", Method: "GET", URL: "{{baseUrl}}/get", BodyType: "none", AuthType: "none"},
					Extractors: []Extractor{{Var: "gotUrl", Source: "json", Expr: "url"}},
					Assertions: []Assertion{
						{Type: "status", Op: "equals", Expected: "200"},
						{Type: "json", Expr: "url", Op: "contains", Expected: "/get"},
					}},
				{Name: "GET /headers", Request: Request{ID: "s2", Name: "GET /headers", Method: "GET", URL: "{{baseUrl}}/headers", BodyType: "none", AuthType: "none"},
					Assertions: []Assertion{
						{Type: "status", Op: "equals", Expected: "200"},
						{Type: "time", Op: "lt", Expected: "8000"},
					}},
			}},
		},
	}
}
