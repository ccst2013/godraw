package apifox

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// goUID generates a short unique id with a prefix.
func goUID(p string) string {
	return p + "-" + rand.Text()
}

// ImportSpec parses an OpenAPI/Swagger doc and merges its folders into the project.
func (s *Service) ImportSpec(content string) (Project, error) {
	folders, err := ImportOpenAPI(content)
	if err != nil {
		return Project{}, err
	}
	proj, err := s.store.Load()
	if err != nil {
		return Project{}, fmt.Errorf("加载项目失败: %w", err)
	}
	proj.Folders = append(proj.Folders, folders...)
	if err := s.store.Save(proj); err != nil {
		return Project{}, fmt.Errorf("保存失败: %w", err)
	}
	return proj, nil
}

// infoBlock is the OpenAPI info object.
type infoBlock struct {
	Title   string `yaml:"title" json:"title"`
	Version string `yaml:"version" json:"version"`
}

// serverBlock is an OpenAPI 3 server entry.
type serverBlock struct {
	URL string `yaml:"url" json:"url"`
}

// componentsBlock holds OpenAPI 3 component schemas.
type componentsBlock struct {
	Schemas importYAMLMap `yaml:"schemas" json:"schemas"`
}

// openapiDoc is a minimal OpenAPI 3 / Swagger 2 model for import.
type openapiDoc struct {
	OpenAPI     string                   `yaml:"openapi" json:"openapi"`
	Swagger     string                   `yaml:"swagger" json:"swagger"`
	Info        infoBlock                `yaml:"info" json:"info"`
	Servers     []serverBlock            `yaml:"servers" json:"servers"`
	Host        string                   `yaml:"host" json:"host"`
	BasePath    string                   `yaml:"basePath" json:"basePath"`
	Schemes     []string                 `yaml:"schemes" json:"schemes"`
	Consumes    []string                 `yaml:"consumes" json:"consumes"`
	Paths       map[string]importYAMLMap `yaml:"paths" json:"paths"`
	Components  componentsBlock          `yaml:"components" json:"components"`
	Definitions importYAMLMap            `yaml:"definitions" json:"definitions"`
}

var httpMethods = map[string]bool{
	"get": true, "post": true, "put": true, "delete": true,
	"patch": true, "head": true, "options": true,
}

// ImportOpenAPI parses a spec (JSON or YAML) and returns top-level folders (one per tag).
func ImportOpenAPI(content string) ([]Folder, error) {
	var doc openapiDoc
	var err error
	if json.Valid([]byte(content)) {
		decoder := json.NewDecoder(strings.NewReader(content))
		decoder.UseNumber()
		err = decoder.Decode(&doc)
	} else {
		err = yaml.Unmarshal([]byte(content), &doc)
	}
	if err != nil {
		return nil, fmt.Errorf("解析 OpenAPI 失败: %w", err)
	}
	if doc.Paths == nil {
		return nil, fmt.Errorf("未找到 paths 字段，可能不是 OpenAPI/Swagger 文档")
	}

	base := ""
	if len(doc.Servers) > 0 {
		base = strings.TrimRight(doc.Servers[0].URL, "/")
	} else if doc.Host != "" {
		scheme := "https"
		if len(doc.Schemes) > 0 {
			scheme = doc.Schemes[0]
		}
		base = scheme + "://" + doc.Host + strings.TrimRight(doc.BasePath, "/")
	}

	schemas := doc.Components.Schemas
	if schemas == nil {
		schemas = doc.Definitions
	}

	byTag := map[string][]Request{}
	tagOrder := []string{}
	addTag := func(tag string) {
		if _, ok := byTag[tag]; !ok {
			byTag[tag] = nil
			tagOrder = append(tagOrder, tag)
		}
	}

	pathKeys := make([]string, 0, len(doc.Paths))
	for p := range doc.Paths {
		pathKeys = append(pathKeys, p)
	}
	sort.Strings(pathKeys)

	for _, path := range pathKeys {
		ops := doc.Paths[path]
		mKeys := make([]string, 0, len(ops))
		for m := range ops {
			if httpMethods[strings.ToLower(m)] {
				mKeys = append(mKeys, m)
			}
		}
		sort.Strings(mKeys)
		for _, m := range mKeys {
			op, ok := asMap(ops[m])
			if !ok {
				continue
			}
			method := strings.ToUpper(m)
			name := orStr(strOf(op["summary"]), orStr(strOf(op["operationId"]), method+" "+path))
			tag := orStr(firstOf(op["tags"]), "默认分组")

			req := Request{
				ID: goUID("r"), Name: name, Method: method,
				URL: base + path, BodyType: "none", AuthType: "none", ParameterVersion: currentParameterVersion,
				// Operation/path servers are resolved below without network access.
			}
			for _, source := range []any{op["servers"], ops["servers"]} {
				if server := importServerBase(source); server != "" {
					req.URL = server + path
					break
				}
			}
			for _, pr := range asSlice(op["parameters"]) {
				p, ok := asMap(pr)
				if !ok {
					continue
				}
				kv := KV{Enabled: true, Key: strOf(p["name"]), Desc: strOf(p["description"])}
				if example, ok := p["example"]; ok {
					kv.Value = importExampleString(example)
				} else if schema, ok := asMap(p["schema"]); ok {
					if example, ok := schema["example"]; ok {
						kv.Value = importExampleString(example)
					} else if required, _ := p["required"].(bool); required && strOf(p["in"]) != "cookie" {
						kv.Value = scalarExample(schema, schemas, 0)
					}
				}
				switch strOf(p["in"]) {
				case "query":
					req.QueryParams = append(req.QueryParams, kv)
				case "path":
					req.PathParams = append(req.PathParams, kv)
				case "header":
					req.Headers = append(req.Headers, kv)
				case "cookie":
					// Only OpenAPI 3 inline operation parameters support cookies.
					if strings.HasPrefix(doc.OpenAPI, "3.") && doc.Swagger != "2.0" && strOf(p["$ref"]) == "" {
						req.Cookies = append(req.Cookies, kv)
					}
				}
			}
			if rb := requestBody(op); rb != nil {
				importRequestBody(&req, rb, schemas)
			} else if doc.Swagger == "2.0" {
				importSwaggerForm(&req, op, doc.Consumes, schemas)
			}
			addTag(tag)
			byTag[tag] = append(byTag[tag], req)
		}
	}

	folders := make([]Folder, 0, len(tagOrder))
	for _, tag := range tagOrder {
		folders = append(folders, Folder{ID: goUID("f"), Name: tag, Requests: byTag[tag]})
	}
	return folders, nil
}

func requestBody(op map[string]any) map[string]any {
	if rb, ok := asMap(op["requestBody"]); ok {
		return rb
	}
	for _, pr := range asSlice(op["parameters"]) {
		if p, ok := asMap(pr); ok && strOf(p["in"]) == "body" {
			return map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": p["schema"]}}}
		}
	}
	return nil
}

func pickSchema(rb map[string]any) (any, string) {
	content, ok := asMap(rb["content"])
	if ok {
		keys := make([]string, 0, len(content))
		for k := range content {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, ct := range keys {
			if m, ok := asMap(content[ct]); ok {
				if s := m["schema"]; s != nil {
					return s, ct
				}
			}
		}
		return nil, ""
	}
	if s := rb["schema"]; s != nil {
		return s, "application/json"
	}
	return nil, ""
}

// jsonExample builds an example JSON string from a schema, resolving $ref against defs.
func jsonExample(schema any, defs map[string]any, depth int) string {
	m, ok := asMap(schema)
	if !ok || depth > 6 {
		return "{}"
	}
	if ref := strOf(m["$ref"]); ref != "" {
		if target := resolveRef(ref, defs); target != nil {
			return jsonExample(target, defs, depth+1)
		}
		return "{}"
	}
	if ex, ok := m["example"]; ok {
		if b, err := json.Marshal(ex); err == nil {
			return string(b)
		}
	}
	if props, ok := asMap(m["properties"]); ok && len(props) > 0 {
		out := map[string]any{}
		keys := make([]string, 0, len(props))
		for k := range props {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out[k] = jsonValue(props[k], defs, depth+1)
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		return string(b)
	}
	switch strOf(m["type"]) {
	case "object":
		return "{}"
	case "array":
		arr := []any{jsonValue(m["items"], defs, depth+1)}
		b, _ := json.MarshalIndent(arr, "", "  ")
		return string(b)
	case "integer", "number":
		return "0"
	case "boolean":
		return "true"
	case "string":
		if strOf(m["format"]) == "date-time" {
			return `"2024-01-01T00:00:00Z"`
		}
		return `""`
	}
	return "{}"
}

func jsonValue(schema any, defs map[string]any, depth int) any {
	m, ok := asMap(schema)
	if !ok || depth > 6 {
		return nil
	}
	if ref := strOf(m["$ref"]); ref != "" {
		if t := resolveRef(ref, defs); t != nil {
			return jsonValue(t, defs, depth+1)
		}
	}
	if props, ok := asMap(m["properties"]); ok {
		out := map[string]any{}
		for k, v := range props {
			out[k] = jsonValue(v, defs, depth+1)
		}
		return out
	}
	switch strOf(m["type"]) {
	case "object":
		return map[string]any{}
	case "array":
		return []any{jsonValue(m["items"], defs, depth+1)}
	case "integer", "number":
		return 0
	case "boolean":
		return true
	case "string":
		return ""
	}
	return nil
}

// scalarExample returns a short inline example for a parameter schema.
func scalarExample(schema any, defs map[string]any, depth int) string {
	m, ok := asMap(schema)
	if !ok || depth > 3 {
		return ""
	}
	if ref := strOf(m["$ref"]); ref != "" {
		if t := resolveRef(ref, defs); t != nil {
			return scalarExample(t, defs, depth+1)
		}
	}
	if ex, ok := m["example"]; ok {
		if s, ok := ex.(string); ok {
			return s
		}
		if b, err := json.Marshal(ex); err == nil {
			return string(b)
		}
	}
	switch strOf(m["type"]) {
	case "integer", "number":
		return "1"
	case "boolean":
		return "true"
	}
	return ""
}

func resolveRef(ref string, defs map[string]any) any {
	parts := strings.Split(strings.TrimPrefix(ref, "#/"), "/")
	for len(parts) > 0 && (parts[0] == "components" || parts[0] == "definitions" || parts[0] == "schemas") {
		parts = parts[1:]
	}
	var cur any = defs
	for _, p := range parts {
		m, ok := asMap(cur)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}

// ---- generic helpers ----

func asMap(v any) (map[string]any, bool) {
	if m, ok := v.(map[string]any); ok {
		return m, true
	}
	return nil, false
}
func asSlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}
func strOf(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func firstOf(v any) string {
	if s := asSlice(v); len(s) > 0 {
		return strOf(s[0])
	}
	return ""
}
func orStr(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// Only literal defaults from the document are substituted; no user environment is read.
func importServerBase(servers any) string {
	entries := asSlice(servers)
	if len(entries) == 0 {
		return ""
	}
	server, ok := asMap(entries[0])
	if !ok {
		return ""
	}
	base := strOf(server["url"])
	variables, _ := asMap(server["variables"])
	for name, raw := range variables {
		variable, _ := asMap(raw)
		if value, ok := variable["default"].(string); ok {
			base = strings.ReplaceAll(base, "{"+name+"}", value)
		}
	}
	return strings.TrimRight(base, "/")
}

func importExampleString(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	b, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(b)
}

// importRequestBody preserves media examples on the subset this editor supports.
func importRequestBody(req *Request, rb map[string]any, schemas map[string]any) {
	schema, ct := pickSchema(rb)
	if ct == "" {
		return
	}
	media := strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	req.Headers = append(req.Headers, KV{Enabled: true, Key: "Content-Type", Value: ct})
	content, _ := asMap(rb["content"])
	entry, _ := asMap(content[ct])
	example, hasExample := entry["example"]
	if !hasExample {
		if sc, ok := asMap(schema); ok {
			example, hasExample = sc["example"]
		}
	}
	switch {
	case media == "application/json" || strings.HasSuffix(media, "+json"):
		req.BodyType = "json"
		if hasExample {
			b, err := json.MarshalIndent(example, "", "  ")
			if err == nil {
				req.Body = string(b)
				return
			}
		}
		req.Body = jsonExample(schema, schemas, 0)
	case media == "application/x-www-form-urlencoded" || media == "multipart/form-data":
		req.BodyType = "form-urlencoded"
		if media == "multipart/form-data" {
			req.BodyType = "form-data"
		}
		sc := importFormSchema(schema, schemas, 0)
		if !hasExample {
			example, hasExample = sc["example"]
		}
		props, _ := asMap(sc["properties"])
		values, _ := asMap(example)
		keys := make([]string, 0, len(props))
		for k := range props {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			property := importFormSchema(props[key], schemas, 0)
			value, present := values[key]
			req.FormFields = append(req.FormFields, importFormField(key, property, media == "multipart/form-data", value, present))
		}
	default:
		req.BodyType = "text"
		if hasExample {
			req.Body = importExampleString(example)
		}
	}
}

// Resolve form roots and property refs with the existing example resolver's
// depth bound. Cycles and missing refs become an unspecified text schema.
func importFormSchema(schema any, schemas map[string]any, depth int) map[string]any {
	m, ok := asMap(schema)
	if !ok || depth > 6 {
		return nil
	}
	if ref := strOf(m["$ref"]); ref != "" {
		return importFormSchema(resolveRef(ref, schemas), schemas, depth+1)
	}
	return m
}

func importFormField(key string, schema map[string]any, multipart bool, example any, hasExample bool) KV {
	row := KV{Enabled: true, Key: key, Desc: strOf(schema["description"]), Type: "string"}
	kind := strOf(schema["type"])
	if kind == "file" || kind == "string" && strOf(schema["format"]) == "binary" {
		if multipart {
			row.Type = "file"
		}
		// Never turn a binary example/default into a local file reference or
		// path. Unsupported urlencoded binary fields remain empty text rows.
		return row
	}
	switch kind {
	case "integer", "number", "boolean", "object", "array":
		row.Type = kind
	}
	if !hasExample {
		example, hasExample = schema["example"]
	}
	if hasExample {
		row.Value = importExampleString(example)
	} else {
		switch row.Type {
		case "integer", "number":
			row.Value = "1"
		case "boolean":
			row.Value = "true"
		case "object":
			row.Value = "{}"
		case "array":
			row.Value = "[]"
		}
	}
	return row
}

// Swagger 2 formData uses the same row model. It has no requestBody object;
// consumes selects the form media type, and a file implies multipart if absent.
func importSwaggerForm(req *Request, op map[string]any, consumes []string, schemas map[string]any) {
	parameters := []map[string]any{}
	hasFile := false
	for _, raw := range asSlice(op["parameters"]) {
		p, ok := asMap(raw)
		if ok && strOf(p["in"]) == "formData" {
			parameters = append(parameters, p)
			hasFile = hasFile || strOf(p["type"]) == "file"
		}
	}
	if len(parameters) == 0 {
		return
	}
	if raw, ok := op["consumes"]; ok {
		consumes = nil
		for _, ct := range asSlice(raw) {
			consumes = append(consumes, strOf(ct))
		}
	}
	media := ""
	for _, ct := range consumes {
		if ct == "multipart/form-data" {
			media = ct
			break
		}
		if ct == "application/x-www-form-urlencoded" {
			media = ct
		}
	}
	if media == "" {
		media = "application/x-www-form-urlencoded"
		if hasFile {
			media = "multipart/form-data"
		}
	}
	req.BodyType = "form-urlencoded"
	if media == "multipart/form-data" {
		req.BodyType = "form-data"
	}
	req.Headers = append(req.Headers, KV{Enabled: true, Key: "Content-Type", Value: media})
	for _, p := range parameters {
		property := importFormSchema(p, schemas, 0)
		req.FormFields = append(req.FormFields, importFormField(strOf(p["name"]), property, media == "multipart/form-data", nil, false))
	}
}

// yaml.v3 decodes interface numbers through machine integers/float64 by default.
// Keep JSON number lexemes in schema/example trees just as the JSON importer
// does with UseNumber. Typed document metadata still uses normal YAML decoding.
type importYAMLMap map[string]any

func (m *importYAMLMap) UnmarshalYAML(node *yaml.Node) error {
	nodes := 0
	value, err := importYAMLValue(node, 0, &nodes)
	if err != nil {
		return err
	}
	if value == nil {
		*m = nil
		return nil
	}
	object, ok := asMap(value)
	if !ok {
		return fmt.Errorf("expected an OpenAPI object")
	}
	*m = object
	return nil
}

func importYAMLValue(node *yaml.Node, depth int, nodes *int) (any, error) {
	*nodes++
	// Bound custom traversal too, including recursive/repeated YAML aliases.
	// Allow room for OpenAPI wrappers around depth-32 example values.
	if depth > 64 || *nodes > 100000 {
		return nil, fmt.Errorf("OpenAPI YAML structure exceeds limits")
	}
	switch node.Kind {
	case yaml.AliasNode:
		return importYAMLValue(node.Alias, depth+1, nodes)
	case yaml.MappingNode:
		// Decode only the mapping shell: yaml.v3 retains duplicate-key checks
		// and merge-key behavior without coercing the child number nodes.
		var children map[string]yaml.Node
		if err := node.Decode(&children); err != nil {
			return nil, err
		}
		out := map[string]any{}
		for key, child := range children {
			value, err := importYAMLValue(&child, depth+1, nodes)
			if err != nil {
				return nil, err
			}
			out[key] = value
		}
		return out, nil
	case yaml.SequenceNode:
		out := make([]any, 0, len(node.Content))
		for _, child := range node.Content {
			value, err := importYAMLValue(child, depth+1, nodes)
			if err != nil {
				return nil, err
			}
			out = append(out, value)
		}
		return out, nil
	case yaml.ScalarNode:
		if node.ShortTag() == "!!int" || node.ShortTag() == "!!float" {
			decoder := json.NewDecoder(strings.NewReader(node.Value))
			decoder.UseNumber()
			var value any
			if json.Valid([]byte(node.Value)) && decoder.Decode(&value) == nil {
				if number, ok := value.(json.Number); ok {
					return number, nil
				}
			}
		}
	}
	var value any
	err := node.Decode(&value)
	return value, err
}
