package apifox

import "fmt"

const currentParameterVersion = 2

func isFormBody(kind string) bool { return kind == "form-data" || kind == "form-urlencoded" }

// normalizeRequest never mutates input. Legacy Params are never duplicated into
// query and body. An explicitly present v2 collection takes precedence.
func normalizeRequest(r Request) Request {
	if r.ParameterVersion < 2 {
		if isFormBody(r.BodyType) {
			if r.FormFields == nil {
				r.FormFields = r.Params
			}
		} else if r.QueryParams == nil {
			r.QueryParams = r.Params
		}
	}
	r.QueryParams = append([]KV{}, r.QueryParams...)
	r.PathParams = append([]KV{}, r.PathParams...)
	r.Cookies = append([]KV{}, r.Cookies...)
	r.FormFields = append([]KV{}, r.FormFields...)
	r.Headers = append([]KV{}, r.Headers...)
	r.Params = nil
	r.ParameterVersion = currentParameterVersion
	return r
}

func normalizeProject(p Project) (Project, error) {
	if err := validateFolderHierarchy(p.Folders); err != nil {
		return Project{}, err
	}
	p.Folders = append([]Folder{}, p.Folders...)
	for i := range p.Folders {
		p.Folders[i].Requests = append([]Request{}, p.Folders[i].Requests...)
		for j, r := range p.Folders[i].Requests {
			if r.ParameterVersion > 2 {
				return Project{}, fmt.Errorf("不支持未来版本的请求参数格式")
			}
			p.Folders[i].Requests[j] = normalizeRequest(r)
		}
	}
	p.Scenarios = append([]TestScenario{}, p.Scenarios...)
	for i := range p.Scenarios {
		p.Scenarios[i].Steps = append([]TestStep{}, p.Scenarios[i].Steps...)
		for j, step := range p.Scenarios[i].Steps {
			if step.Request.ParameterVersion > 2 {
				return Project{}, fmt.Errorf("不支持未来版本的步骤参数格式")
			}
			p.Scenarios[i].Steps[j].Request = normalizeRequest(step.Request)
		}
	}
	return p, nil
}
func hasLegacyParameters(p Project) bool {
	for _, f := range p.Folders {
		for _, r := range f.Requests {
			if r.ParameterVersion < 2 {
				return true
			}
		}
	}
	for _, s := range p.Scenarios {
		for _, step := range s.Steps {
			if step.Request.ParameterVersion < 2 {
				return true
			}
		}
	}
	return false
}
