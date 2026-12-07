package apifox

// KV is a single header / query / cookie / form param row.
type KV struct {
	Enabled bool      `json:"enabled"`
	Key     string    `json:"key"`
	Value   string    `json:"value"`
	Desc    string    `json:"desc,omitempty"`
	Type    string    `json:"type,omitempty"` // form only: string, integer, number, boolean, object, array, file
	File    *FormFile `json:"file,omitempty"`
}

// FormFile is an opaque reference to a user-selected private file copy, never a path.
type FormFile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType"`
}

// Request is the API definition stored inside a folder tree node.
type Request struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Method           string `json:"method"`
	URL              string `json:"url"`
	Params           []KV   `json:"params,omitempty"` // legacy v1 only
	ParameterVersion int    `json:"parameterVersion"`
	QueryParams      []KV   `json:"queryParams"`
	PathParams       []KV   `json:"pathParams"`
	Cookies          []KV   `json:"cookies"`
	FormFields       []KV   `json:"formFields"`
	TimeoutMs        int    `json:"timeoutMs"` // 0=60s, maximum 120s
	Headers          []KV   `json:"headers"`
	BodyType         string `json:"bodyType"` // none | json | text | form-urlencoded | form-data
	Body             string `json:"body"`
	AuthType         string `json:"authType"` // none | bearer | basic | apikey
	AuthRaw          string `json:"authRaw"`
}

// Folder is a node in the left API tree.
type Folder struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	ParentID   string    `json:"parentId,omitempty"`   // empty means root; Project.Folders stays flat
	ChildOrder []string  `json:"childOrder,omitempty"` // optional mixed folder:/request: child order
	Requests   []Request `json:"requests,omitempty"`
}

// Environment holds variables that can be referenced in requests.
type Environment struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsProd    bool   `json:"isProd,omitempty"`
	Variables []KV   `json:"variables"`
}

// Project is the top-level container persisted to disk.
type Project struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Folders []Folder `json:"folders"`
	// Requests sit at the root, outside any folder, when dragged there.
	Requests     []Request      `json:"requests,omitempty"`
	Environments []Environment  `json:"environments"`
	Scenarios    []TestScenario `json:"scenarios,omitempty"`
	ActiveEnvID  string         `json:"activeEnvId"`
}

// Extractor pulls a value from a step response into a runtime variable.
type Extractor struct {
	Var    string `json:"var"`
	Source string `json:"source"` // status | body | header | json
	Expr   string `json:"expr"`   // header name or dotted json path
}

// Assertion checks one condition on a step response.
type Assertion struct {
	Type     string `json:"type"`           // status | body_contains | json | header | time
	Expr     string `json:"expr,omitempty"` // json path / header name
	Op       string `json:"op"`             // equals | contains | not_contains | gt | lt | exists
	Expected string `json:"expected"`
}

// TestStep is one request in a scenario with its extract/assert config.
type TestStep struct {
	Name       string      `json:"name"`
	Request    Request     `json:"request"`
	Extractors []Extractor `json:"extractors,omitempty"`
	Assertions []Assertion `json:"assertions,omitempty"`
}

// TestScenario is an ordered sequence of steps run together.
type TestScenario struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Steps         []TestStep `json:"steps"`
	StopOnFailure bool       `json:"stopOnFailure"`
}

// StepResult is the outcome of one executed step.
type StepResult struct {
	Name       string            `json:"name"`
	State      string            `json:"state"` // passed | failed | skipped | cancelled
	StatusCode int               `json:"statusCode"`
	DurationMs int64             `json:"durationMs"`
	Error      string            `json:"error,omitempty"`
	Assertions []AssertResult    `json:"assertions"`
	Extracted  map[string]string `json:"extracted,omitempty"`
	Passed     bool              `json:"passed"`
}

// AssertResult is one assertion's verdict.
type AssertResult struct {
	Text   string `json:"text"`
	Passed bool   `json:"passed"`
	Actual string `json:"actual"`
}

// ScenarioReport is the result of running a whole scenario.
type ScenarioReport struct {
	ScenarioName string       `json:"scenarioName"`
	Error        string       `json:"error,omitempty"`
	Cancelled    bool         `json:"cancelled"`
	SkippedCount int          `json:"skippedCount"`
	Steps        []StepResult `json:"steps"`
	TotalMs      int64        `json:"totalMs"`
	Passed       bool         `json:"passed"`
	PassCount    int          `json:"passCount"`
	FailCount    int          `json:"failCount"`
}

// Methods are the HTTP methods a request may use.
var Methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

// IsMethod reports whether a method is one the workbench sends.
func IsMethod(method string) bool {
	for _, candidate := range Methods {
		if candidate == method {
			return true
		}
	}
	return false
}
