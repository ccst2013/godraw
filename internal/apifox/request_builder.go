package apifox

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// substituteStrict resolves one level only. Missing variables cannot silently
// send literal templates to a real endpoint. Values are not included in errors.
func substituteStrict(in string, vars map[string]string) (string, error) {
	missing := false
	out := varRe.ReplaceAllStringFunc(in, func(m string) string {
		k := varRe.FindStringSubmatch(m)[1]
		v, ok := vars[k]
		if !ok {
			missing = true
		}
		return v
	})
	// Closing braces alone are ordinary data (notably nested JSON objects).
	// Any remaining template opening is still rejected after one-level expansion.
	if missing || strings.Contains(out, "{{") {
		return "", fmt.Errorf("存在未定义或未解析的变量，请检查当前环境和提取结果")
	}
	return out, nil
}

var pathPlaceholder = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_.-]*)\}`)

func prepareRequest(ctx context.Context, req Request, vars map[string]string) (*http.Request, string, error) {
	return prepareRequestWithFiles(ctx, req, vars, nil)
}

// The returned body is a SAFE PREVIEW, never the multipart file payload.
func prepareRequestWithFiles(ctx context.Context, req Request, vars map[string]string, resolver formFileResolver) (*http.Request, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	fail := func(s string) (*http.Request, string, error) { return nil, "", fmt.Errorf("%s", s) }
	if req.ParameterVersion > 2 {
		return fail("不支持未来版本的参数格式")
	}
	req = normalizeRequest(req)
	if len(req.Body) > 1<<20 || len(req.URL) > 65536 || len(req.QueryParams)+len(req.FormFields)+len(req.PathParams)+len(req.Headers)+len(req.Cookies) > 10000 {
		return fail("请求超过大小或参数数量限制")
	}
	raw, err := substituteStrict(strings.TrimSpace(req.URL), vars)
	if err != nil {
		return nil, "", err
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return fail("请输入不含用户名密码的完整 http:// 或 https:// URL")
	}
	// Work on the escaped path. Explicit path values cannot add path/query segments.
	path, err := url.PathUnescape(u.EscapedPath())
	if err != nil {
		return fail("路径编码不合法")
	}
	values := map[string]string{}
	for _, kv := range req.PathParams {
		if !kv.Enabled || kv.Key == "" {
			continue
		}
		if _, ok := values[kv.Key]; ok {
			return fail("Path 参数名称重复")
		}
		v, e := substituteStrict(kv.Value, vars)
		if e != nil {
			return nil, "", e
		}
		if v == "" || v == "." || v == ".." {
			return fail("Path 参数不能为空或点路径")
		}
		values[kv.Key] = v
	}
	// Escape literal chunks separately to retain slashes and encode supplied values.
	matches := pathPlaceholder.FindAllStringSubmatchIndex(path, -1)
	var escaped strings.Builder
	pos := 0
	for _, m := range matches {
		escaped.WriteString(escapeLiteralPath(path[pos:m[0]]))
		v, ok := values[path[m[2]:m[3]]]
		if !ok {
			return fail("路径包含未填写或禁用的 Path 参数")
		}
		escaped.WriteString(url.PathEscape(v))
		pos = m[1]
	}
	escaped.WriteString(escapeLiteralPath(path[pos:]))
	// Reject malformed braces instead of sending ambiguous templates.
	if rest := pathPlaceholder.ReplaceAllString(path, ""); strings.ContainsAny(rest, "{}") {
		return fail("路径占位符格式不合法")
	}
	u.RawPath = escaped.String()
	u.Path, err = url.PathUnescape(u.RawPath)
	if err != nil {
		return fail("路径编码失败")
	}
	u.Fragment = ""
	u.RawFragment = ""
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return fail("URL Query 编码不合法")
	}
	for _, kv := range req.QueryParams {
		if !kv.Enabled || kv.Key == "" {
			continue
		}
		k, e := substituteStrict(kv.Key, vars)
		if e != nil {
			return nil, "", e
		}
		v, e := substituteStrict(kv.Value, vars)
		if e != nil {
			return nil, "", e
		}
		query.Add(k, v)
	}
	u.RawQuery = query.Encode()
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = "GET"
	}
	switch method {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
	default:
		return fail("不支持的 HTTP 方法")
	}
	var reader io.Reader
	var body, ct string
	switch req.BodyType {
	case "", "none":
	case "json", "text":
		body, err = substituteStrict(req.Body, vars)
		if err != nil {
			return nil, "", err
		}
		ct = "text/plain"
		if req.BodyType == "json" {
			ct = "application/json"
			if strings.TrimSpace(body) != "" && !json.Valid([]byte(body)) {
				return fail("JSON Body 不合法")
			}
		}
		reader = strings.NewReader(body)
	case "form-urlencoded", "form-data":
		var payload []byte
		payload, body, ct, err = prepareFormBody(ctx, req, vars, resolver)
		if err != nil {
			return nil, "", err
		}
		reader = bytes.NewReader(payload)
	default:
		return fail("不支持的 Body 类型")
	}
	if len(body) > 2<<20 {
		return fail("编码后的 Body 超过 2 MiB 限制")
	}
	r, err := http.NewRequestWithContext(ctx, method, u.String(), reader)
	if err != nil {
		return fail("构建 HTTP 请求失败")
	}
	if ct != "" {
		r.Header.Set("Content-Type", ct)
	}
	for _, h := range req.Headers {
		if !h.Enabled || h.Key == "" {
			continue
		}
		k, e := substituteStrict(h.Key, vars)
		if e != nil {
			return nil, "", e
		}
		v, e := substituteStrict(h.Value, vars)
		if e != nil {
			return nil, "", e
		}
		if !mockToken(k) || !mockHeaderValue(v) {
			return fail("请求头名称或值不合法")
		}
		if strings.EqualFold(k, "Content-Type") && isFormBody(req.BodyType) {
			mt, _, e := mime.ParseMediaType(v)
			want := "application/x-www-form-urlencoded"
			if req.BodyType == "form-data" {
				want = "multipart/form-data"
			}
			if e != nil || mt != want {
				return fail("表单 Content-Type 不匹配")
			}
			continue // actual multipart boundary wins
		}
		if strings.EqualFold(k, "Host") {
			r.Host = v
		} else {
			r.Header.Set(k, v)
		}
	}
	if req.AuthType != "" && req.AuthType != "none" {
		auth, e := substituteStrict(req.AuthRaw, vars)
		if e != nil {
			return nil, "", e
		}
		switch req.AuthType {
		case "bearer":
			if auth != "" {
				if !mockHeaderValue(auth) {
					return fail("鉴权值不合法")
				}
				r.Header.Set("Authorization", "Bearer "+auth)
			}
		case "basic":
			r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(auth)))
		case "apikey":
			k, v, ok := strings.Cut(auth, "=")
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(v)
			if !ok || !mockToken(k) || !mockHeaderValue(v) {
				return fail("API Key 需使用合法 Header=Value 格式")
			}
			r.Header.Set(k, v)
		default:
			return fail("不支持的鉴权类型")
		}
	}
	if isFormBody(req.BodyType) {
		r.Header.Set("Content-Type", ct)
	} // boundary cannot be overridden by auth headers either
	if err := prepareCookies(r.Header, req.Cookies, vars); err != nil {
		return nil, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	return r, body, nil
}

func escapeLiteralPath(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

type formLimitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *formLimitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, fmt.Errorf("编码后的表单超过 2 MiB 或附件请求超过 18 MiB 限制")
	}
	return b.Buffer.Write(p)
}

func prepareFormBody(ctx context.Context, req Request, vars map[string]string, resolver formFileResolver) ([]byte, string, string, error) {
	fail := func(err error) ([]byte, string, string, error) { return nil, "", "", err }
	actual := &formLimitedBuffer{limit: maxFormEncodedBytes}
	preview := &formLimitedBuffer{limit: maxFormEncodedBytes}
	var writer, previewWriter *multipart.Writer
	ct := "application/x-www-form-urlencoded"
	if req.BodyType == "form-data" {
		writer = multipart.NewWriter(actual)
		previewWriter = multipart.NewWriter(preview)
		if err := previewWriter.SetBoundary(writer.Boundary()); err != nil {
			return fail(err)
		}
		ct = writer.FormDataContentType()
	}
	textTotal, fileTotal, fields := 0, 0, 0
	for _, kv := range req.FormFields {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		if !kv.Enabled || kv.Key == "" {
			continue
		}
		k, err := substituteStrict(kv.Key, vars)
		if err != nil {
			return fail(err)
		}
		if !utf8.ValidString(k) {
			return fail(fmt.Errorf("表单字段名称不合法"))
		}
		for _, c := range k {
			if unicode.IsControl(c) {
				return fail(fmt.Errorf("表单字段名称不能包含控制字符"))
			}
		}
		textTotal += len(k)
		if textTotal > maxFormTextBytes {
			return fail(fmt.Errorf("表单超过 1 MiB 限制"))
		}
		if kv.Type == "file" {
			if writer == nil {
				return fail(fmt.Errorf("URL-encoded 表单不支持文件字段"))
			}
			if kv.File == nil || !formFileID.MatchString(kv.File.ID) || resolver == nil {
				return fail(fmt.Errorf("文件字段缺少有效附件，请重新选择文件"))
			}
			meta, data, err := resolver(ctx, kv.File.ID)
			if err != nil {
				return fail(err)
			}
			if err := ctx.Err(); err != nil {
				return fail(err)
			}
			// Validate resolver output as well; no renderer-supplied metadata is used.
			fileCT, ctErr := formFileContentType(meta.ContentType)
			if meta.ID != kv.File.ID || meta.Size < 0 || meta.Size > maxFormFileBytes || int64(len(data)) != meta.Size || validateFormFileName(meta.Name) != nil || ctErr != nil {
				return fail(fmt.Errorf("附件信息不合法"))
			}
			if len(data) > maxFormAggregateFileBytes-fileTotal {
				return fail(fmt.Errorf("请求附件总大小超过 16 MiB 限制"))
			}
			fileTotal += len(data)
			actual.limit = maxFormEncodedBytes + fileTotal
			header := textproto.MIMEHeader{}
			// RFC 7578 uses quoted filename, not RFC 5987 filename*. Keep UTF-8
			// bytes intact and escape quotes/backslashes as multipart.Writer does.
			header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, formMultipartQuote.Replace(k), formMultipartQuote.Replace(meta.Name)))
			header.Set("Content-Type", fileCT)
			part, err := writer.CreatePart(header)
			if err != nil {
				return fail(err)
			}
			if _, err = io.Copy(part, formContextReader{ctx, bytes.NewReader(data)}); err != nil {
				return fail(err)
			}
			safePart, err := previewWriter.CreatePart(header)
			if err != nil {
				return fail(err)
			}
			if _, err = fmt.Fprintf(safePart, "[file %q, %d bytes; binary omitted]", meta.Name, meta.Size); err != nil {
				return fail(err)
			}
		} else {
			v, err := substituteStrict(kv.Value, vars)
			if err != nil {
				return fail(err)
			}
			textTotal += len(v)
			if textTotal > maxFormTextBytes {
				return fail(fmt.Errorf("表单超过 1 MiB 限制"))
			}
			v, err = FormFieldText(kv.Type, v)
			if err != nil {
				return fail(err)
			}
			if writer != nil {
				if err = writer.WriteField(k, v); err != nil {
					return fail(err)
				}
				if err = previewWriter.WriteField(k, v); err != nil {
					return fail(err)
				}
			} else {
				// Unlike url.Values.Encode, this preserves interleaved duplicate keys.
				prefix := ""
				if fields > 0 {
					prefix = "&"
				}
				if _, err = actual.Write([]byte(prefix + url.QueryEscape(k) + "=" + url.QueryEscape(v))); err != nil {
					return fail(err)
				}
			}
		}
		fields++
	}
	if writer != nil {
		if err := writer.Close(); err != nil {
			return fail(err)
		}
		if err := previewWriter.Close(); err != nil {
			return fail(err)
		}
		return actual.Bytes(), preview.String(), ct, nil
	}
	return actual.Bytes(), actual.String(), ct, nil
}

var formMultipartQuote = strings.NewReplacer(`\`, `\\`, `"`, `\"`)
