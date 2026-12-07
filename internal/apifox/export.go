package apifox

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// ExportOptions controls serialization, not request execution.
type ExportOptions struct {
	Format          string `json:"format"`
	IncludeExamples bool   `json:"includeExamples"`
}

type ExportResult struct {
	Content      string   `json:"content"`
	Filename     string   `json:"filename"`
	Format       string   `json:"format"`
	RequestCount int      `json:"requestCount"`
	Warnings     []string `json:"warnings"`
}

const (
	exportMaxRequests = 1000
	exportMaxBody     = 1 << 20
	exportMaxOutput   = 8 << 20
	exportMaxDepth    = 32 // Root value is at depth 1; includes scalar values.
	exportMaxNodes    = 10000
	exportMaxInput    = 32 << 20 // Exportable snapshot only; environments/scenarios are never read.
	exportMaxRows     = 100000   // Aggregate folders and all parameter collections.
	exportMaxURL      = 64 << 10 // Bound URL parsing allocations before net/url.
)

type exportObject = map[string]any

type exportContext struct {
	examples bool
	warnings []string
	seen     map[string]bool
	schemes  exportObject
}

func (c *exportContext) warn(message string) {
	if !c.seen[message] {
		c.seen[message] = true
		c.warnings = append(c.warnings, message)
	}
}

// ExportSpec is a pure snapshot conversion. In particular, even a nil receiver
// works: neither Store, the HTTP client, the filesystem nor environments are used.
//
// Security boundary: examples are opt-in, AuthRaw credentials are never serialized,
// and recognized sensitive parameter names and JSON field names are filtered.
// This is NOT a general secret detector. Free text, unrecognized JSON fields,
// names, descriptions, URL path segments and other metadata require human review.
// JSON sensitive leaves retain their types (string => [REDACTED], number => 0,
// boolean => false); keys/structure remain metadata. No sample implies a required
// property, response schema, file upload, or complete API contract.
func (s *Service) ExportSpec(project Project, options ExportOptions) (ExportResult, error) {
	return exportOpenAPI(project, options)
}

func exportOpenAPI(project Project, options ExportOptions) (ExportResult, error) {
	format := strings.ToLower(strings.TrimSpace(options.Format))
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "yaml" {
		return ExportResult{}, errors.New("export format must be json or yaml")
	}
	count, err := exportCheckInput(project)
	if err != nil {
		return ExportResult{}, err
	}
	c := &exportContext{examples: options.IncludeExamples, warnings: []string{}, seen: map[string]bool{}, schemes: exportObject{}}
	if c.examples {
		c.warn("Examples may contain sensitive data; review before sharing. Name-based masking is not comprehensive redaction.")
	}
	title := strings.TrimSpace(project.Name)
	if title == "" {
		title = "API"
	}
	paths := exportObject{}
	doc := exportObject{
		"openapi": "3.0.3", "info": exportObject{"title": title, "version": "1.0.0"}, "paths": paths,
	}
	templates := map[string]string{}
	operationIDs := map[string]bool{}
	tagNames := map[string]bool{}
	tags := []any{}
	ordinal := 0
	for _, folder := range project.Folders {
		tag := strings.TrimSpace(folder.Name)
		if tag == "" {
			tag = "Requests"
		}
		for _, req := range folder.Requests {
			req = normalizeRequest(req)
			ordinal++
			method := strings.ToLower(strings.TrimSpace(req.Method))
			if method == "" {
				method = "get"
			}
			switch method {
			case "get", "put", "post", "delete", "options", "head", "patch", "trace":
			default:
				return ExportResult{}, fmt.Errorf("request %d: unsupported HTTP method", ordinal)
			}
			path, shape, origin, names, query, err := c.parseURL(req.URL)
			if err != nil {
				return ExportResult{}, fmt.Errorf("request %d: %w", ordinal, err)
			}
			if previous, ok := templates[shape]; ok && previous != path {
				return ExportResult{}, fmt.Errorf("request %d: conflicting path template with different parameter names", ordinal)
			}
			templates[shape] = path
			item, ok := paths[path].(exportObject)
			if !ok {
				item = exportObject{}
				paths[path] = item
			}
			if _, exists := item[method]; exists {
				return ExportResult{}, fmt.Errorf("request %d: conflicting path and method (including across origins)", ordinal)
			}
			// IDs depend only on the unique operation route, not order, names or credentials.
			id := method + "_" + exportHash(method+"\x00"+path)
			if operationIDs[id] {
				return ExportResult{}, errors.New("operationId collision")
			}
			operationIDs[id] = true
			op := exportObject{
				"operationId": id, "tags": []string{tag},
				"servers":   []any{exportObject{"url": origin}},
				"responses": exportObject{"default": exportObject{"description": "Default response (no response metadata available)."}},
			}
			if req.Name != "" {
				op["summary"] = req.Name
			}
			if err := c.operation(req, op, names, query); err != nil {
				return ExportResult{}, fmt.Errorf("request %d: %w", ordinal, err)
			}
			item[method] = op
			if !tagNames[tag] {
				tagNames[tag] = true
				tags = append(tags, exportObject{"name": tag})
			}
		}
	}
	if len(tags) > 0 {
		doc["tags"] = tags
	}
	if len(c.schemes) > 0 {
		doc["components"] = exportObject{"securitySchemes": c.schemes}
	}
	out := &exportBuffer{}
	if format == "json" {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(doc)
	} else {
		encoder := yaml.NewEncoder(out)
		encoder.SetIndent(2)
		err = encoder.Encode(exportYAMLNode(doc))
		closeErr := encoder.Close()
		if err == nil {
			err = closeErr
		}
	}
	if err != nil {
		// Do not include encoder diagnostics, which may contain input data.
		return ExportResult{}, errors.New("export serialization failed or output exceeds 8 MiB")
	}
	return ExportResult{Content: out.String(), Filename: exportFilename(title, format), Format: format, RequestCount: count, Warnings: c.warnings}, nil
}

func exportCheckInput(p Project) (int, error) {
	bytesLeft, rowsLeft, count := exportMaxInput, exportMaxRows, 0
	check := func(values ...string) bool {
		for _, value := range values {
			if len(value) > bytesLeft || !utf8.ValidString(value) {
				return false
			}
			bytesLeft -= len(value)
		}
		return true
	}
	if len(p.Folders) > rowsLeft || !check(p.Name) {
		return 0, errors.New("export input exceeds limits or contains invalid UTF-8")
	}
	rowsLeft -= len(p.Folders)
	for _, f := range p.Folders {
		if len(f.Requests) > exportMaxRequests-count {
			return 0, errors.New("export supports at most 1000 requests")
		}
		count += len(f.Requests)
		if !check(f.Name) {
			return 0, errors.New("export input exceeds 32 MiB or contains invalid UTF-8")
		}
		for _, r := range f.Requests {
			if len(r.Body) > exportMaxBody {
				return 0, errors.New("request body exceeds 1 MiB")
			}
			if !check(r.Name, r.Method, r.URL, r.BodyType, r.Body, r.AuthType, r.AuthRaw) {
				return 0, errors.New("export input exceeds 32 MiB or contains invalid UTF-8")
			}
			for _, rows := range [][]KV{r.Params, r.QueryParams, r.PathParams, r.FormFields, r.Headers, r.Cookies} {
				if len(rows) > rowsLeft {
					return 0, errors.New("export input exceeds 100000 rows")
				}
				rowsLeft -= len(rows)
				for _, row := range rows {
					if !check(row.Key, row.Value, row.Desc, row.Type) {
						return 0, errors.New("export input exceeds 32 MiB or contains invalid UTF-8")
					}
				}
			}
		}
	}
	return count, nil
}

var exportVariableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
var exportBaseVariable = regexp.MustCompile(`^\{\{\s*([A-Za-z_][A-Za-z0-9_.-]*)\s*\}\}`)

func exportHasControl(s string) bool {
	return strings.IndexFunc(s, unicode.IsControl) >= 0
}

// parseURL deliberately never returns url.Parse errors (they echo credentials).
func (c *exportContext) parseURL(raw string) (path, shape, origin string, names []string, query url.Values, err error) {
	bad := func(message string) (string, string, string, []string, url.Values, error) {
		return "", "", "", nil, nil, errors.New(message)
	}
	if len(raw) > exportMaxURL {
		return bad("URL exceeds 64 KiB")
	}
	if raw == "" || exportHasControl(raw) || strings.Contains(raw, "\\") {
		return bad("empty or malformed URL")
	}
	if strings.Contains(raw, "#") {
		return bad("URL fragments are not supported")
	}
	if prefix := exportBaseVariable.FindString(raw); prefix != "" {
		rest := raw[len(prefix):]
		if rest != "" && !strings.HasPrefix(rest, "/") {
			return bad("ambiguous base URL variable suffix")
		}
		raw = "https://example.invalid" + rest
		c.warn("Base URL variables use https://example.invalid as a placeholder server; environment values are never read.")
	}
	if strings.HasPrefix(raw, "//") {
		return bad("network-relative URLs have an ambiguous origin")
	}
	u, parseErr := url.Parse(raw)
	if parseErr != nil || u.Opaque != "" {
		return bad("malformed URL or unsupported scheme")
	}
	if u.User != nil {
		return bad("URL userinfo is not permitted")
	}
	rawPath, _, _ := strings.Cut(raw, "?")
	if u.Scheme != "" {
		scheme := strings.ToLower(u.Scheme)
		if (scheme != "http" && scheme != "https") || u.Host == "" {
			return bad("only HTTP and HTTPS origins are supported")
		}
		host := strings.ToLower(u.Hostname())
		if host == "" || strings.ContainsAny(host, "{}%") {
			return bad("invalid or unresolved URL host")
		}
		if strings.Contains(host, ":") {
			if net.ParseIP(host) == nil || !strings.HasPrefix(u.Host, "[") {
				return bad("invalid URL host")
			}
			host = "[" + host + "]"
		} else {
			for _, ch := range host {
				if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '.' || ch == '-') {
					return bad("invalid URL host (use ASCII or punycode)")
				}
			}
		}
		port := u.Port()
		if strings.HasSuffix(u.Host, ":") {
			return bad("empty URL port")
		}
		if port != "" {
			n, e := strconv.Atoi(port)
			if e != nil || n < 1 || n > 65535 {
				return bad("invalid URL port")
			}
			if !(scheme == "http" && n == 80 || scheme == "https" && n == 443) {
				host += ":" + strconv.Itoa(n)
			}
		}
		origin = scheme + "://" + host
		_, remainder, found := strings.Cut(rawPath, "://")
		if !found {
			return bad("malformed absolute URL")
		}
		if i := strings.IndexByte(remainder, '/'); i >= 0 {
			rawPath = remainder[i:]
		} else {
			rawPath = "/"
			c.warn("An origin without an explicit path was normalized to the root path /.")
		}
	} else {
		if u.Host != "" || rawPath == "" {
			return bad("relative URL must contain an unambiguous path")
		}
		origin = "/"
		if !strings.HasPrefix(rawPath, "/") {
			rawPath = "/" + rawPath
			c.warn("Relative paths without a leading slash are treated as root-relative paths.")
		}
	}
	if strings.Count(u.RawQuery, "&") >= exportMaxNodes {
		return bad("URL query exceeds 10000 entries")
	}
	query, parseErr = url.ParseQuery(u.RawQuery)
	if parseErr != nil {
		return bad("malformed URL query")
	}
	for key, values := range query {
		if !exportParamName(key) {
			return bad("invalid URL query parameter name")
		}
		for _, value := range values {
			if !utf8.ValidString(value) {
				return bad("invalid UTF-8 in URL query")
			}
		}
	}
	path, shape, names, err = exportPath(rawPath)
	return
}

func exportPath(raw string) (string, string, []string, error) {
	bad := func() (string, string, []string, error) {
		return "", "", nil, errors.New("malformed or ambiguous path template")
	}
	if !strings.HasPrefix(raw, "/") || strings.Contains(raw, "//") || strings.ContainsAny(raw, `<>"`+"`|^[]") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return bad()
	}
	// Reject encoded structural characters rather than letting distinct routes
	// collapse after decoding. Ordinary percent-encoded literals remain escaped.
	for i := 0; i < len(raw); i++ {
		if raw[i] == '%' {
			if i+2 >= len(raw) {
				return bad()
			}
			decoded, e := url.PathUnescape(raw[i : i+3])
			if e != nil || strings.ContainsAny(decoded, "/\\{}?#") || exportHasControl(decoded) {
				return bad()
			}
			i += 2
		}
	}
	for _, segment := range strings.Split(raw, "/") {
		decoded, e := url.PathUnescape(segment)
		if e != nil || !utf8.ValidString(decoded) || decoded == "." || decoded == ".." || exportHasControl(decoded) {
			return bad()
		}
	}
	var path, shape strings.Builder
	names, seen := []string{}, map[string]bool{}
	for i := 0; i < len(raw); {
		if raw[i] == '}' {
			return bad()
		}
		if raw[i] != '{' {
			path.WriteByte(raw[i])
			shape.WriteByte(raw[i])
			i++
			continue
		}
		width, close := 1, "}"
		if strings.HasPrefix(raw[i:], "{{") {
			width, close = 2, "}}"
		}
		end := strings.Index(raw[i+width:], close)
		if end < 0 {
			return bad()
		}
		name := raw[i+width : i+width+end]
		if !exportVariableName.MatchString(name) || seen[name] || len(names) >= exportMaxNodes {
			return bad()
		}
		seen[name] = true
		names = append(names, name)
		path.WriteString("{" + name + "}")
		shape.WriteString("{}")
		i += width + end + len(close)
	}
	return path.String(), shape.String(), names, nil
}

func exportParamName(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.ValidString(s) && !exportHasControl(s)
}

func exportHeaderName(s string) bool {
	if s == "" {
		return false
	}
	for _, ch := range s {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", ch)) {
			return false
		}
	}
	return true
}

func exportSensitive(name string) bool {
	n := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
	for _, word := range []string{"secret", "token", "apikey", "password", "passwd", "authorization", "cookie", "credential", "privatekey", "accesskey", "session"} {
		if strings.Contains(n, word) {
			return true
		}
	}
	return n == "pwd"
}

func exportBlockedHeader(name string) bool {
	switch strings.ToLower(name) {
	case "authorization", "cookie", "proxy-authorization", "set-cookie":
		return true
	}
	return false
}

func (c *exportContext) security(r Request, op exportObject) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(r.AuthType))
	var id, apiKeyName string
	switch kind {
	case "", "none":
		return "", nil
	case "bearer", "basic":
		id = kind + "Auth"
		c.schemes[id] = exportObject{"type": "http", "scheme": kind}
	case "apikey", "api-key":
		key, _, ok := strings.Cut(r.AuthRaw, "=")
		if !ok || strings.TrimSpace(key) == "" {
			apiKeyName = "X-API-Key"
			c.warn("An API-key header name was unavailable; X-API-Key is a placeholder. Credential values are never exported.")
		} else {
			apiKeyName = strings.TrimSpace(key)
			if !exportHeaderName(apiKeyName) || exportBlockedHeader(apiKeyName) || strings.EqualFold(apiKeyName, "Content-Type") || strings.EqualFold(apiKeyName, "Accept") {
				return "", errors.New("invalid API-key header name")
			}
		}
		id = "apiKey_" + exportHash(strings.ToLower(apiKeyName))
		c.schemes[id] = exportObject{"type": "apiKey", "in": "header", "name": apiKeyName}
	default:
		return "", errors.New("unsupported authentication type")
	}
	c.warn("Authentication is represented by security schemes; AuthRaw credential values are not exported.")
	op["security"] = []any{exportObject{id: []string{}}}
	return apiKeyName, nil
}

func (c *exportContext) parameter(row KV, location string) exportObject {
	p := exportObject{"name": row.Key, "in": location, "schema": exportObject{"type": "string"}}
	if row.Desc != "" {
		p["description"] = row.Desc
	}
	if location == "cookie" {
		c.warn("Cookie parameters are schema-only; values and examples are never exported.")
	} else if exportSensitive(row.Key) {
		c.warn("Examples for recognized sensitive query, header and form fields are omitted.")
	} else if c.examples {
		p["example"] = row.Value
	}
	return p
}

func (c *exportContext) operation(r Request, op exportObject, names []string, query url.Values) error {
	apiKeyName, err := c.security(r, op)
	if err != nil {
		return err
	}
	bodyType := strings.ToLower(strings.TrimSpace(r.BodyType))
	parameters := []any{}
	for _, name := range names {
		parameters = append(parameters, exportObject{"name": name, "in": "path", "required": true, "schema": exportObject{"type": "string"}})
	}
	rows := map[string]KV{}
	for key, values := range query {
		rows[key] = KV{Key: key, Value: values[0]}
		if len(values) > 1 {
			c.warn("Repeated URL query keys are represented once, using the first value when examples are enabled.")
		}
	}
	for _, row := range r.QueryParams {
		if !row.Enabled {
			continue
		}
		if !exportParamName(row.Key) {
			return errors.New("invalid query parameter name")
		}
		if _, exists := rows[row.Key]; exists {
			c.warn("Duplicate query parameters are represented once; the last enabled Params row takes precedence over the URL example.")
		}
		rows[row.Key] = row
	}
	for _, key := range exportKeys(rows) {
		parameters = append(parameters, c.parameter(rows[key], "query"))
	}
	cookies := map[string]KV{}
	for i, row := range r.Cookies {
		if !row.Enabled || row.Key == "" {
			continue
		}
		// Never expand environment templates, including cookie names.
		if !mockToken(row.Key) {
			return fmt.Errorf("cookie row %d: invalid parameter name", i+1)
		}
		if _, exists := cookies[row.Key]; exists {
			c.warn("Duplicate cookie parameters are represented once, using the last enabled row.")
		}
		cookies[row.Key] = row
	}
	for _, key := range exportKeys(cookies) {
		parameters = append(parameters, c.parameter(cookies[key], "cookie"))
	}
	headers := map[string]KV{}
	for _, row := range r.Headers {
		if !row.Enabled {
			continue
		}
		if !exportHeaderName(row.Key) {
			return errors.New("invalid header name")
		}
		lower := strings.ToLower(row.Key)
		if _, exists := headers[lower]; exists {
			c.warn("Duplicate headers are represented once, using the last enabled row.")
		}
		headers[lower] = row
	}
	contentType := ""
	for _, lower := range exportKeys(headers) {
		row := headers[lower]
		switch {
		case exportBlockedHeader(lower):
			c.warn("Authorization, Cookie, Proxy-Authorization and Set-Cookie headers are excluded from parameters; configure authentication separately.")
		case apiKeyName != "" && strings.EqualFold(apiKeyName, lower):
			c.warn("The API-key header is represented only by its security scheme, without credential examples.")
		case lower == "accept":
			c.warn("Accept is omitted: OpenAPI ignores Accept header parameters and no response media metadata is available.")
		case lower == "content-type":
			media, params, e := mime.ParseMediaType(row.Value)
			if e != nil || !strings.Contains(media, "/") || strings.ContainsAny(media, "*{}") {
				return errors.New("invalid Content-Type header")
			}
			contentType = strings.ToLower(media)
			if len(params) > 0 {
				c.warn("Content-Type parameters (including multipart boundaries) are omitted from media type keys.")
			}
		default:
			parameters = append(parameters, c.parameter(row, "header"))
		}
	}
	if len(parameters) > 0 {
		op["parameters"] = parameters
	}
	body, err := c.body(r, bodyType, contentType)
	if err != nil {
		return err
	}
	if body != nil {
		op["requestBody"] = body
		if strings.EqualFold(r.Method, "GET") || strings.EqualFold(r.Method, "HEAD") {
			c.warn("Some OpenAPI consumers ignore request bodies on GET or HEAD operations.")
		}
	}
	return nil
}

func exportJSONMedia(media string) bool {
	return media == "application/json" || strings.HasSuffix(media, "+json")
}

func (c *exportContext) body(r Request, kind, media string) (exportObject, error) {
	var schema exportObject
	var example any
	hasExample := false
	switch kind {
	case "", "none":
		if r.Body != "" || media != "" {
			c.warn("Body and Content-Type are omitted for bodyType none.")
		}
		return nil, nil
	case "json", "text":
		if media == "" {
			if kind == "json" {
				media = "application/json"
			} else {
				media = "text/plain"
			}
		}
		if kind == "json" && !exportJSONMedia(media) {
			return nil, errors.New("JSON body requires a JSON Content-Type")
		}
		if exportJSONMedia(media) {
			if strings.TrimSpace(r.Body) == "" {
				c.warn("An empty JSON body was omitted.")
				return nil, nil
			}
			value, err := exportDecodeJSON(r.Body)
			if err != nil {
				return nil, err
			}
			schema = exportSchema(value)
			if c.examples {
				example = c.maskJSON(value, false)
				hasExample = true
			}
		} else {
			schema = exportObject{"type": "string"}
			if c.examples {
				example, hasExample = r.Body, true
			}
		}
	case "form-urlencoded", "form-data":
		c.warn("Form bodies use enabled form fields only; these rows are not also exported as query parameters. URL query parameters remain query parameters; explicit field types and multipart file fields are supported.")
		if r.Body != "" {
			c.warn("The raw Body field is ignored for form bodies because the model stores form fields separately.")
		}
		expected := "application/x-www-form-urlencoded"
		if kind == "form-data" {
			expected = "multipart/form-data"
		}
		if media != "" && media != expected {
			return nil, errors.New("form body has an incompatible Content-Type")
		}
		media = expected
		properties, values := exportObject{}, exportObject{}
		bodyBytes, nodes := 0, 1
		for _, row := range r.FormFields {
			if !row.Enabled {
				continue
			}
			nodes++
			if nodes > exportMaxNodes {
				return nil, errors.New("form structure exceeds 10000 nodes")
			}
			if !exportParamName(row.Key) {
				return nil, errors.New("invalid form field name")
			}
			bodyBytes += len(row.Key) + len(row.Value)
			if bodyBytes > exportMaxBody {
				return nil, errors.New("form body exceeds 1 MiB")
			}
			if _, exists := properties[row.Key]; exists {
				c.warn("Repeated form fields are represented once, using the last enabled row.")
			}
			property, err := exportFormSchema(row.Type, kind)
			if err != nil {
				return nil, err
			}
			if row.Desc != "" {
				property["description"] = row.Desc
			}
			properties[row.Key] = property
			// A later file/template row must also discard an earlier text example.
			delete(values, row.Key)
			if row.Type == "file" {
				// Neither Value nor File is an exportable example. No staged file
				// is required to describe a multipart binary field.
				continue
			}
			if exportSensitive(row.Key) {
				c.warn("Examples for recognized sensitive query, header and form fields are omitted.")
			} else if c.examples {
				if row.Type == "" || row.Type == "string" {
					values[row.Key] = row.Value
					continue
				}
				if strings.Contains(row.Value, "{{") && strings.Contains(row.Value, "}}") {
					c.warn("Typed form examples containing unresolved template variables are omitted; declared field types are still exported.")
					continue
				}
				text, err := FormFieldText(row.Type, row.Value)
				if err != nil {
					// Validator diagnostics must not disclose field values.
					return nil, errors.New("invalid typed form example (expected the declared JSON type within depth 32 and 10000 nodes)")
				}
				// Count the complete form example, not just each field separately.
				nodes-- // The decoder counts the field's root value.
				value, err := exportDecodeJSONBudget(text, &nodes, 2)
				if err != nil {
					return nil, err
				}
				values[row.Key] = c.maskJSON(value, false)
			}
		}
		schema = exportObject{"type": "object", "properties": properties}
		if c.examples {
			example, hasExample = values, true
		}
	default:
		return nil, errors.New("unsupported body type")
	}
	entry := exportObject{"schema": schema}
	if hasExample {
		entry["example"] = example
	}
	return exportObject{"content": exportObject{media: entry}}, nil
}

// Form contracts come only from declared types, never from example contents.
func exportFormSchema(kind, bodyType string) (exportObject, error) {
	switch kind {
	case "", "string":
		return exportObject{"type": "string"}, nil
	case "integer", "number", "boolean", "object":
		return exportObject{"type": kind}, nil
	case "array":
		return exportObject{"type": "array", "items": exportObject{}}, nil
	case "file":
		if bodyType != "form-data" {
			return nil, errors.New("file form fields require multipart/form-data")
		}
		return exportObject{"type": "string", "format": "binary"}, nil
	default:
		return nil, errors.New("unsupported form field type")
	}
}

// Read tokens with budgets BEFORE descending/allocating another JSON value.
// UseNumber is essential: neither schema inference nor YAML may round numbers.
func exportDecodeJSON(body string) (any, error) {
	nodes := 0
	return exportDecodeJSONBudget(body, &nodes, 1)
}

func exportDecodeJSONBudget(body string, nodes *int, startDepth int) (any, error) {
	d := json.NewDecoder(strings.NewReader(body))
	d.UseNumber()
	var read func(int) (any, error)
	read = func(depth int) (any, error) {
		if depth > exportMaxDepth {
			return nil, errors.New("JSON structure exceeds depth 32")
		}
		*nodes++
		if *nodes > exportMaxNodes {
			return nil, errors.New("JSON structure exceeds 10000 nodes")
		}
		token, err := d.Token()
		if err != nil {
			return nil, errors.New("invalid JSON body")
		}
		switch token {
		case json.Delim('{'):
			object := exportObject{}
			for d.More() {
				keyToken, err := d.Token()
				key, ok := keyToken.(string)
				if err != nil || !ok {
					return nil, errors.New("invalid JSON object")
				}
				if _, exists := object[key]; exists {
					return nil, errors.New("duplicate JSON object field")
				}
				value, err := read(depth + 1)
				if err != nil {
					return nil, err
				}
				object[key] = value
			}
			if end, err := d.Token(); err != nil || end != json.Delim('}') {
				return nil, errors.New("invalid JSON object")
			}
			return object, nil
		case json.Delim('['):
			array := []any{}
			for d.More() {
				value, err := read(depth + 1)
				if err != nil {
					return nil, err
				}
				array = append(array, value)
			}
			if end, err := d.Token(); err != nil || end != json.Delim(']') {
				return nil, errors.New("invalid JSON array")
			}
			return array, nil
		case json.Delim('}'), json.Delim(']'):
			return nil, errors.New("invalid JSON body")
		default:
			return token, nil
		}
	}
	value, err := read(startDepth)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("JSON body must contain exactly one value")
	}
	return value, nil
}

// Called only with budget-checked JSON values. No scalar value enters a schema.
func exportSchema(value any) exportObject {
	switch v := value.(type) {
	case exportObject:
		properties := exportObject{}
		for _, key := range exportKeys(v) {
			properties[key] = exportSchema(v[key])
		}
		return exportObject{"type": "object", "properties": properties}
	case []any:
		variants, seen := []any{}, map[string]bool{}
		for _, item := range v {
			schema := exportSchema(item)
			encoded, _ := json.Marshal(schema)
			key := string(encoded)
			if !seen[key] {
				seen[key] = true
				variants = append(variants, schema)
			}
		}
		items := exportObject{}
		if len(variants) == 1 {
			items = variants[0].(exportObject)
		} else if len(variants) > 1 {
			items["anyOf"] = variants
		}
		return exportObject{"type": "array", "items": items}
	case json.Number:
		if !strings.ContainsAny(string(v), ".eE") {
			return exportObject{"type": "integer"}
		}
		return exportObject{"type": "number"}
	case bool:
		return exportObject{"type": "boolean"}
	case nil:
		// OAS 3.0 does not allow type:null; nullable requires an explicit type.
		return exportObject{"type": "string", "nullable": true}
	default:
		return exportObject{"type": "string"}
	}
}

func (c *exportContext) maskJSON(value any, sensitive bool) any {
	switch v := value.(type) {
	case exportObject:
		for _, key := range exportKeys(v) {
			mask := sensitive || exportSensitive(key)
			if mask {
				c.warn("Recognized sensitive JSON field values are masked; names and structure remain visible.")
			}
			v[key] = c.maskJSON(v[key], mask)
		}
	case []any:
		for i := range v {
			v[i] = c.maskJSON(v[i], sensitive)
		}
	case string:
		if sensitive {
			return "[REDACTED]"
		}
	case json.Number:
		if sensitive {
			return json.Number("0")
		}
	case bool:
		if sensitive {
			return false
		}
	}
	return value
}

func exportKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func exportHash(s string) string {
	hash := sha256.Sum256([]byte(s))
	return hex.EncodeToString(hash[:])
}

func exportFilename(title, format string) string {
	var b strings.Builder
	n := 0
	for _, r := range title {
		if n >= 80 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			b.WriteRune(r)
			n++
		}
	}
	if b.Len() == 0 {
		b.WriteString("openapi")
	}
	return b.String() + ".openapi." + format
}

type exportBuffer struct{ bytes.Buffer }

func (b *exportBuffer) Write(p []byte) (int, error) {
	if len(p) > exportMaxOutput-b.Len() {
		return 0, errors.New("output exceeds 8 MiB")
	}
	return b.Buffer.Write(p)
}

// Explicit YAML scalar tags preserve json.Number lexemes, including integers
// beyond int64 and exponent/decimal values; converting via float64 loses data.
func exportYAMLNode(value any) *yaml.Node {
	n := &yaml.Node{}
	switch v := value.(type) {
	case exportObject:
		n.Kind, n.Tag = yaml.MappingNode, "!!map"
		for _, key := range exportKeys(v) {
			n.Content = append(n.Content, exportYAMLNode(key), exportYAMLNode(v[key]))
		}
	case []any:
		n.Kind, n.Tag = yaml.SequenceNode, "!!seq"
		for _, item := range v {
			n.Content = append(n.Content, exportYAMLNode(item))
		}
	case []string:
		n.Kind, n.Tag = yaml.SequenceNode, "!!seq"
		for _, item := range v {
			n.Content = append(n.Content, exportYAMLNode(item))
		}
	case json.Number:
		n.Kind, n.Tag, n.Value = yaml.ScalarNode, "!!int", string(v)
		if strings.ContainsAny(string(v), ".eE") {
			n.Tag = "!!float"
		}
	case bool:
		n.Kind, n.Tag, n.Value = yaml.ScalarNode, "!!bool", strconv.FormatBool(v)
	case nil:
		n.Kind, n.Tag, n.Value = yaml.ScalarNode, "!!null", "null"
	case string:
		n.Kind, n.Tag, n.Value = yaml.ScalarNode, "!!str", v
	default:
		panic("unexpected internal OpenAPI value type")
	}
	return n
}
