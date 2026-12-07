package apifox

// ProjectSummary describes a persisted project, not an unsaved frontend draft.
type ProjectSummary struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	RequestCount     int    `json:"requestCount"`
	EnvironmentCount int    `json:"environmentCount"`
	ScenarioCount    int    `json:"scenarioCount"`
	UpdatedAt        string `json:"updatedAt"`
	Active           bool   `json:"active"`
}

type ProjectCatalog struct {
	ActiveProjectID string           `json:"activeProjectId"`
	Projects        []ProjectSummary `json:"projects"`
}

func (s *Service) ListProjects() (ProjectCatalog, error) {
	return s.store.ListProjects()
}

// CreateProject creates an empty project without changing the active project.
func (s *Service) CreateProject(name string) (Project, error) {
	return s.store.CreateProject(name)
}

func (s *Service) SwitchProject(id string) (Project, error) {
	return s.store.SwitchProject(id)
}

func (s *Service) RenameProject(id, name string) (ProjectCatalog, error) {
	return s.store.RenameProject(id, name)
}

func (s *Service) DeleteProject(id string) (ProjectCatalog, error) {
	return s.store.DeleteProject(id)
}
