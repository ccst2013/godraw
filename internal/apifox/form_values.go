package apifox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const (
	maxFormTextBytes    = 1 << 20
	maxFormEncodedBytes = 2 << 20
	maxFormJSONDepth    = 32
	maxFormJSONNodes    = 10000
)

var formInteger = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
var formNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

// FormFieldText validates an already substituted form value. An absent type is
// string for legacy projects. Numbers are never converted through float64 (or
// machine integers), so arbitrarily precise JSON numbers retain their spelling.
// Boolean input is case-insensitive; the wire spelling is always true/false.
// JSON is compacted without reserializing numbers or discarding duplicate keys.
func FormFieldText(kind, value string) (string, error) {
	if len(value) > maxFormTextBytes {
		return "", fmt.Errorf("表单超过 1 MiB 限制")
	}
	if kind == "" || kind == "string" {
		return value, nil
	}
	v := strings.TrimSpace(value)
	switch kind {
	case "integer":
		if formInteger.MatchString(v) {
			return v, nil
		}
	case "number":
		if formNumber.MatchString(v) {
			return v, nil
		}
	case "boolean":
		if strings.EqualFold(v, "true") {
			return "true", nil
		}
		if strings.EqualFold(v, "false") {
			return "false", nil
		}
	case "object", "array":
		if err := validateFormJSON(kind, v); err != nil {
			return "", err
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, []byte(v)); err == nil {
			return compact.String(), nil
		}
	case "file":
		return "", fmt.Errorf("文件字段必须使用已导入的附件引用")
	default:
		return "", fmt.Errorf("不支持的表单字段类型")
	}
	return "", fmt.Errorf("表单 %s 值不合法或为空", kind)
}

func validateFormJSON(kind, value string) error {
	bad := func() error { return fmt.Errorf("表单 %s 必须为合法的对应 JSON 值", kind) }
	if len(value) == 0 || (kind == "object" && value[0] != '{') || (kind == "array" && value[0] != '[') {
		return bad()
	}
	d := json.NewDecoder(strings.NewReader(value))
	d.UseNumber()
	depth, nodes, roots := 0, 0, 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return bad()
		}
		if delim, ok := token.(json.Delim); ok && (delim == '}' || delim == ']') {
			depth--
			continue
		}
		if depth == 0 {
			roots++
		}
		nodes++ // object keys count too, including duplicate keys
		if delim, ok := token.(json.Delim); ok && (delim == '{' || delim == '[') {
			depth++
		}
		if depth > maxFormJSONDepth || nodes > maxFormJSONNodes {
			return fmt.Errorf("表单 JSON 超过 32 层或 10000 nodes 限制")
		}
	}
	if roots != 1 || depth != 0 {
		return bad()
	}
	return nil
}
