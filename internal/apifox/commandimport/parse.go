package commandimport

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"godraw/internal/apifox"
)

// Parsed is one command's request definition.
type Parsed struct {
	Command  string // "curl" or "wget"
	Request  apifox.Request
	Warnings []string
}

type valueOption struct {
	value    string
	option   string
	position int
}

type dataOption struct {
	valueOption
	kind string
}

// Parse reads one curl or wget command. It never runs a shell, reads a file or
// a variable, expands a glob, or sends anything.
func Parse(text string) (Parsed, error) {
	tokens, err := tokenize(text)
	if err != nil {
		return Parsed{}, err
	}
	executable := regexp.MustCompile(`^(?:/(?:[A-Za-z0-9._-]+/)*)?(curl|wget)$`).FindStringSubmatch(tokens[0])
	if executable == nil {
		return Parsed{}, fail("仅支持一条明确的 curl 或 wget 命令，不支持 shell 或其他包装命令")
	}
	command := executable[1]
	warnings := make([]string, 0, 4)
	warn := func(message string) {
		for _, existing := range warnings {
			if existing == message {
				return
			}
		}
		warnings = append(warnings, message)
	}
	request := apifox.Request{
		Method: "GET", ParameterVersion: 2,
		QueryParams: []apifox.KV{}, PathParams: []apifox.KV{},
		FormFields: []apifox.KV{}, Headers: []apifox.KV{}, Cookies: []apifox.KV{},
		BodyType: "none", AuthType: "none",
	}
	var (
		rawURL       string
		urlSeen      bool
		method       string
		head, get    bool
		basic        bool
		spider       bool
		cookie       *valueOption
		user         *valueOption
		httpUser     *valueOption
		httpPassword *valueOption
		wgetBody     *dataOption
		data         []dataOption
		forms        []apifox.KV
		headers      = map[string]apifox.KV{}
		headerOrder  []string
		shortcuts    = map[string]apifox.KV{}
		timeoutSeen  bool
	)
	setURL := func(value string) error {
		if urlSeen {
			return fail("一次只能导入一个 URL，不支持重复 --url 或多个地址")
		}
		if value == "" {
			return fail("URL 参数不能为空")
		}
		rawURL, urlSeen = value, true
		return nil
	}
	apply := func(spec option, name, value string, position int) error {
		item := valueOption{value: value, option: name, position: position}
		switch spec.action {
		case actURL:
			return setURL(value)
		case actMethod:
			upper := strings.ToUpper(value)
			if !regexp.MustCompile(`^[A-Za-z]+$`).MatchString(value) || !contains(apifox.Methods, upper) {
				return optionError(name, position, "HTTP 方法不在工作台支持范围内")
			}
			if value != upper {
				warn("显式 HTTP 方法已转换为大写，工作台不支持保留大小写不同的自定义方法。")
			}
			if method != "" && method != upper {
				warn("重复的方法选项按最后一项导入。")
			}
			method = upper
		case actHead:
			head = true
		case actGet:
			get = true
		case actBasic:
			basic = true
		case actSpider:
			spider = true
			warn("wget --spider 映射为单次 HEAD，不仿真网页探测、HEAD 失败后的 GET 或抓取行为。")
		case actHeader:
			field, err := headerRow(value, command, name, position)
			if err != nil {
				return err
			}
			key := strings.ToLower(field.Key)
			if _, exists := headers[key]; exists {
				return optionError(name, position, "重复请求头无法由 Go Header.Set 无损表达")
			}
			headers[key] = field
			headerOrder = append(headerOrder, key)
		case actAgent, actReferer:
			if hasBadHeaderControl(value) {
				return optionError(name, position, "请求头值不合法，不允许 CR/LF")
			}
			if spec.action == actAgent && strings.TrimSpace(value) == "" {
				return optionError(name, position, "空 User-Agent 在 Go HTTP 中会被替换或省略，不能等价导入")
			}
			if err := noTemplate(value, "请求头"); err != nil {
				return err
			}
			if spec.action == actReferer && command == "curl" && strings.HasSuffix(value, ";auto") {
				return optionError(name, position, "不支持 curl 自动 Referer 行为")
			}
			key := "User-Agent"
			if spec.action == actReferer {
				key = "Referer"
			}
			lower := strings.ToLower(key)
			if _, exists := shortcuts[lower]; exists {
				warn("重复的 User-Agent/Referer 选项按最后一项导入。")
			}
			shortcuts[lower] = row(key, value)
		case actCookie:
			if cookie != nil {
				return optionError(name, position, "不支持重复 Cookie 选项，请提供一份明确的字面 Cookie")
			}
			if !strings.Contains(value, "=") {
				return optionError(name, position, "仅支持字面 Cookie，不读取 cookie 文件或启用隐式 Cookie 引擎")
			}
			if hasBadHeaderControl(value) {
				return optionError(name, position, "Cookie 包含非法控制字符")
			}
			if err := noTemplate(value, "Cookie"); err != nil {
				return err
			}
			copied := item
			cookie = &copied
		case actUser:
			if user != nil {
				return optionError(name, position, "不支持重复或冲突的鉴权配置")
			}
			if err := credentials(value, name, position); err != nil {
				return err
			}
			copied := item
			user = &copied
		case actHTTPUser:
			if httpUser != nil {
				return optionError(name, position, "不支持重复 HTTP 用户名选项")
			}
			if strings.Contains(value, ":") || hasAnyControl(value) {
				return optionError(name, position, "HTTP 用户名不能含冒号或控制字符")
			}
			if err := noTemplate(value, "鉴权凭据"); err != nil {
				return err
			}
			copied := item
			httpUser = &copied
		case actHTTPPassword:
			if httpPassword != nil {
				return optionError(name, position, "不支持重复 HTTP 密码选项")
			}
			if hasAnyControl(value) {
				return optionError(name, position, "HTTP 密码不能含控制字符")
			}
			if err := noTemplate(value, "鉴权凭据"); err != nil {
				return err
			}
			copied := item
			httpPassword = &copied
		case actData, actDataRaw, actDataBinary, actDataURLEncode, actJSON:
			if spec.action != actDataRaw && spec.action != actDataURLEncode && strings.HasPrefix(value, "@") {
				return optionError(name, position, "不支持从文件或 stdin 读取正文")
			}
			data = append(data, dataOption{valueOption: item, kind: spec.action})
		case actForm, actFormString:
			field, err := formField(value, spec.action == actFormString, name, position)
			if err != nil {
				return err
			}
			forms = append(forms, field)
		case actWgetPost, actWgetBody:
			if wgetBody != nil {
				return optionError(name, position, "不支持重复或混合的 wget 正文选项")
			}
			wgetBody = &dataOption{valueOption: item, kind: spec.action}
		case actTimeout:
			ms, err := parseTimeout(value, name, position)
			if err != nil {
				return err
			}
			request.TimeoutMs = ms
			if timeoutSeen {
				warn("重复的超时选项按最后一项导入。")
			}
			timeoutSeen = true
			if command == "wget" {
				warn("wget 的网络阶段超时已映射为工作台整次请求超时，二者并不完全等价。")
			}
		case actIgnore:
			warn("已忽略 " + command + " 的输出/诊断选项 " + name + "；不会读写其指定的文件。")
		case actLocation:
			warn("curl 重定向选项未作为独立配置导入；工作台使用 Go HTTP 的默认重定向规则，方法和跨主机鉴权行为不完全等价。")
		case actCompressed:
			warn("curl --compressed 未仿真其编码协商；工作台使用 Go HTTP 的压缩/解压行为，并不支持完全相同的编码集合。")
		}
		return nil
	}

	long, short := curlLong, curlShort
	if command == "wget" {
		long, short = wgetLong, wgetShort
	}
	positional := false
	for i := 1; i < len(tokens); i++ {
		token := tokens[i]
		position := i
		if !positional && token == "--" {
			positional = true
			continue
		}
		if !positional && command == "wget" && token == "-nv" {
			if err := apply(flag(actIgnore), "--no-verbose", "", position); err != nil {
				return Parsed{}, err
			}
			continue
		}
		switch {
		case !positional && strings.HasPrefix(token, "--"):
			equals := strings.IndexByte(token, '=')
			name := token
			if equals >= 0 {
				name = token[:equals]
			}
			spec, ok := long[name]
			if !ok {
				return Parsed{}, optionError(name, position, "不支持此选项，不导入文件、代理、TLS、配置、重试或未知请求行为")
			}
			if !spec.value && equals >= 0 {
				return Parsed{}, optionError(name, position, "此选项不接受参数值")
			}
			value := ""
			if spec.value {
				if equals >= 0 {
					value = token[equals+1:]
				} else {
					if i+1 >= len(tokens) {
						return Parsed{}, optionError(name, position, "选项缺少参数值")
					}
					i++
					value = tokens[i]
				}
			}
			if err := apply(spec, name, value, position); err != nil {
				return Parsed{}, err
			}
		case !positional && strings.HasPrefix(token, "-") && token != "-":
			for j := 1; j < len(token); j++ {
				letter := string(token[j])
				name := "-" + letter
				spec, ok := short[letter]
				if !ok {
					return Parsed{}, optionError(name, position, "不支持此短选项或请求行为")
				}
				value := ""
				if spec.value {
					if j+1 < len(token) {
						value = token[j+1:]
					} else {
						if i+1 >= len(tokens) {
							return Parsed{}, optionError(name, position, "选项缺少参数值")
						}
						i++
						value = tokens[i]
					}
					if err := apply(spec, name, value, position); err != nil {
						return Parsed{}, err
					}
					break
				}
				if err := apply(spec, name, value, position); err != nil {
					return Parsed{}, err
				}
			}
		default:
			if err := setURL(token); err != nil {
				return Parsed{}, err
			}
		}
	}
	if !urlSeen {
		return Parsed{}, fail("命令缺少 HTTP(S) URL")
	}
	imported, err := parseURL(rawURL, command, warn)
	if err != nil {
		return Parsed{}, err
	}
	hasData := len(data) > 0 || wgetBody != nil
	hasJSON := false
	for _, item := range data {
		if item.kind == actJSON {
			hasJSON = true
		}
	}
	if hasJSON {
		for _, item := range data {
			if item.kind != actJSON {
				return Parsed{}, fail("不支持混合 --json 与其他 data 选项的拼接语义")
			}
		}
	}
	if len(forms) > 0 && hasData {
		return Parsed{}, fail("文本 multipart 不能与其他正文选项混合使用")
	}
	if len(forms) > 0 && get {
		return Parsed{}, fail("--get 不能与 multipart 表单混合使用")
	}
	if (head || spider || method == "HEAD") && (len(forms) > 0 || (hasData && !get)) {
		return Parsed{}, fail("HEAD/探测选项与正文冲突，不能可靠表达")
	}
	if (head || spider) && method != "" && method != "HEAD" {
		return Parsed{}, fail("HEAD/探测选项与显式 HTTP 方法冲突")
	}
	if get && hasJSON {
		return Parsed{}, fail("不支持 --get 与 --json 的组合，请提供明确的 Query")
	}
	if wgetBody != nil && wgetBody.kind == actWgetBody && method == "" {
		return Parsed{}, fail("wget --body-data 必须配合显式 --method")
	}
	if wgetBody != nil && wgetBody.kind == actWgetPost && method != "" && method != "POST" {
		return Parsed{}, fail("wget --post-data 与非 POST 的显式方法冲突，请使用 --body-data")
	}
	switch {
	case method != "":
		request.Method = method
	case head || spider:
		request.Method = "HEAD"
	case get:
		request.Method = "GET"
	case hasData || len(forms) > 0:
		request.Method = "POST"
	default:
		request.Method = "GET"
	}
	for key, field := range shortcuts {
		if _, exists := headers[key]; !exists {
			headers[key] = field
			headerOrder = append(headerOrder, key)
		} else {
			warn("显式请求头覆盖了对应的 User-Agent/Referer 选项。")
		}
	}
	if cookie != nil {
		if _, exists := headers["cookie"]; exists {
			return Parsed{}, fail("Cookie 选项不能与 Cookie 请求头同时使用")
		}
		headers["cookie"] = row("Cookie", cookie.value)
		headerOrder = append(headerOrder, "cookie")
	}
	authOptions := make([]string, 0, 3)
	if imported.auth != "" {
		authOptions = append(authOptions, imported.auth)
	}
	if user != nil {
		authOptions = append(authOptions, user.value)
	}
	if httpUser != nil {
		password := ""
		if httpPassword != nil {
			password = httpPassword.value
		}
		authOptions = append(authOptions, httpUser.value+":"+password)
	}
	if basic {
		if field, ok := headers["authorization"]; ok && !regexp.MustCompile(`(?i)^Basic `).MatchString(field.Value) {
			return Parsed{}, fail("--basic 与非 Basic 的 Authorization 请求头冲突")
		}
	}
	if (httpUser == nil) != (httpPassword == nil) {
		return Parsed{}, fail("wget HTTP 鉴权必须显式同时提供 --http-user 和 --http-password，不读取配置或交互输入")
	}
	_, hasAuthorization := headers["authorization"]
	if len(authOptions) > 1 || (len(authOptions) > 0 && hasAuthorization) {
		return Parsed{}, fail("URL 凭据、鉴权选项和 Authorization 请求头不能重复或冲突配置")
	}
	if len(authOptions) > 0 {
		request.AuthType = "basic"
		request.AuthRaw = authOptions[0]
		if command == "wget" {
			warn("wget 显式凭据映射为预先发送的 Basic Auth，不仿真 wget 的鉴权挑战握手。")
		}
	} else if basic {
		warn("--basic 未包含显式用户名和密码，未生成鉴权配置。")
	}

	rawBody := ""
	hasRawBody := false
	if len(data) > 0 {
		parts := make([]string, 0, len(data))
		for _, item := range data {
			if item.kind == actDataURLEncode {
				encoded, err := dataURLEncode(item.value, item.option, item.position)
				if err != nil {
					return Parsed{}, err
				}
				parts = append(parts, encoded)
				continue
			}
			parts = append(parts, item.value)
		}
		separator := "&"
		if hasJSON {
			separator = ""
		}
		rawBody = strings.Join(parts, separator)
		hasRawBody = true
	} else if wgetBody != nil {
		rawBody = wgetBody.value
		hasRawBody = true
	}
	if get && hasRawBody {
		if strings.ContainsAny(rawBody, " \t\n#\\") {
			return Parsed{}, fail("--get 的 data 含未编码空白、片段符或反斜杠，不能作为安全 URL Query 导入")
		}
		if imported.query == "" {
			imported.query = rawBody
		} else {
			imported.query = imported.query + "&" + rawBody
		}
		if len(imported.base)+1+len(imported.query) > maxURLBytes {
			return Parsed{}, fail("--get 生成的 URL 超过 65536 字节限制")
		}
		imported.hasQuery = true
		if err := noTemplate(imported.query, "Query"); err != nil {
			return Parsed{}, err
		}
		if command == "curl" && strings.ContainsAny(imported.query, "[]{}") {
			return Parsed{}, fail("--get 生成的 Query 包含无法安全表达的 curl URL 展开语法")
		}
		hasRawBody = false
	}
	if hasJSON {
		if _, ok := headers["content-type"]; !ok {
			headers["content-type"] = row("Content-Type", "application/json")
			headerOrder = append(headerOrder, "content-type")
		}
		if _, ok := headers["accept"]; !ok {
			headers["accept"] = row("Accept", "application/json")
			headerOrder = append(headerOrder, "accept")
		}
	}
	if hasRawBody {
		if _, ok := headers["content-type"]; !ok {
			headers["content-type"] = row("Content-Type", "application/x-www-form-urlencoded")
			headerOrder = append(headerOrder, "content-type")
		}
	}
	if len(forms) > 0 {
		if field, ok := headers["content-type"]; ok && strings.ToLower(field.Value) != "multipart/form-data" {
			return Parsed{}, fail("文本 multipart 仅支持默认 Content-Type，不支持自定义 boundary、额外参数或冲突媒体类型")
		}
		request.BodyType = "form-data"
		request.FormFields = forms
		warn("multipart 边界将在发送时重新生成；仅导入文本字段，不读取文件。")
	}
	request.Headers = make([]apifox.KV, 0, len(headerOrder))
	for _, key := range headerOrder {
		request.Headers = append(request.Headers, headers[key])
	}
	if err := mapQuery(&request, imported, warn); err != nil {
		return Parsed{}, err
	}
	if hasRawBody {
		if err := mapBody(&request, rawBody, warn); err != nil {
			return Parsed{}, err
		}
	}
	if err := mapCookies(&request, warn); err != nil {
		return Parsed{}, err
	}
	if err := mapAuthHeader(&request, warn); err != nil {
		return Parsed{}, err
	}
	total := len(request.QueryParams) + len(request.FormFields) + len(request.Headers) + len(request.Cookies)
	if total > maxRows {
		return Parsed{}, fail("请求参数总行数超过 10000 限制")
	}
	name := request.Method + " " + imported.path
	if runes := []rune(name); len(runes) > 120 {
		name = string(runes[:119]) + "…"
	}
	request.Name = name
	warn("仅导入请求定义，不执行命令；默认请求头、重定向、压缩及鉴权握手遵循工作台的 Go HTTP 行为。")
	if !timeoutSeen {
		warn("未指定超时，使用工作台默认 60 秒，不仿真命令行客户端的默认超时。")
	}
	return Parsed{Command: command, Request: request, Warnings: warnings}, nil
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// row makes one enabled parameter row.
func row(key, value string) apifox.KV {
	return apifox.KV{Enabled: true, Key: key, Value: value}
}

// formRow makes one enabled form field.
func formRow(key, value string) apifox.KV {
	return apifox.KV{Enabled: true, Key: key, Value: value, Type: "string"}
}

// parseTimeout reads a decimal seconds value as whole milliseconds.
func parseTimeout(value, name string, position int) (int, error) {
	if len(value) > 32 || !regexp.MustCompile(`^(?:\d+(?:\.\d*)?|\.\d+)$`).MatchString(value) {
		return 0, optionError(name, position, "超时必须是有限的十进制秒数")
	}
	whole, fraction, _ := strings.Cut(value, ".")
	integer := strings.TrimLeft(whole, "0")
	if integer == "" {
		integer = "0"
	}
	precision := strings.TrimRight(fraction, "0")
	if len(integer) > 3 || len(precision) > 3 {
		return 0, optionError(name, position, "超时必须精确到毫秒，范围为 1–120000 毫秒，不进行舍入")
	}
	seconds, _ := strconv.Atoi(integer)
	millis, _ := strconv.Atoi(precision + strings.Repeat("0", 3-len(precision)))
	ms := seconds*1000 + millis
	if ms < 1 || ms > 120000 {
		return 0, optionError(name, position, "超时必须在 1–120000 毫秒之间，不支持无限超时")
	}
	return ms, nil
}

// credentials checks an explicit user:password.
func credentials(value, name string, position int) error {
	if !strings.Contains(value, ":") {
		return optionError(name, position, "必须显式提供 username:password，不支持交互输入密码")
	}
	if hasAnyControl(value) {
		return optionError(name, position, "鉴权凭据包含控制字符")
	}
	return noTemplate(value, "鉴权凭据")
}

// headerRow reads one Header: value.
func headerRow(value, command, name string, position int) (apifox.KV, error) {
	if hasBadHeaderControl(value) {
		return apifox.KV{}, optionError(name, position, "请求头名称或值不合法，不允许 CR/LF")
	}
	if command == "curl" && strings.HasPrefix(value, "@") {
		return apifox.KV{}, optionError(name, position, "不支持从文件或 stdin 读取请求头")
	}
	colon := strings.IndexByte(value, ':')
	var key, content string
	if colon < 0 && command == "curl" && strings.HasSuffix(value, ";") {
		key, content = value[:len(value)-1], ""
	} else {
		if colon < 1 {
			return apifox.KV{}, optionError(name, position, "请求头需使用合法的 Header: value 格式")
		}
		key = value[:colon]
		content = strings.Trim(value[colon+1:], " \t")
		if content == "" && command == "curl" {
			return apifox.KV{}, optionError(name, position,
				"curl 的空冒号请求头表示移除，工作台不能等价表达；发送空值请使用 Header;")
		}
	}
	if !tokenName.MatchString(key) || hasBadHeaderControl(content) {
		return apifox.KV{}, optionError(name, position, "请求头名称或值不合法，不允许 CR/LF")
	}
	if err := noTemplate(key+content, "请求头"); err != nil {
		return apifox.KV{}, err
	}
	lower := strings.ToLower(key)
	for _, reserved := range []string{
		"content-length", "transfer-encoding", "trailer", "connection", "keep-alive",
		"upgrade", "te", "proxy-authorization", "proxy-connection",
	} {
		if lower == reserved {
			return apifox.KV{}, optionError(name, position, "此传输或代理请求头不能由工作台可靠还原")
		}
	}
	if content == "" && (lower == "host" || lower == "user-agent") {
		return apifox.KV{}, optionError(name, position, "此空请求头在 Go HTTP 中会被替换或省略，不能等价导入")
	}
	if lower == "host" {
		if err := validateHost(content); err != nil {
			return apifox.KV{}, err
		}
	}
	return row(key, content), nil
}

// formField reads one --form / --form-string value.
func formField(value string, literal bool, name string, position int) (apifox.KV, error) {
	equals := strings.IndexByte(value, '=')
	if equals < 1 {
		return apifox.KV{}, optionError(name, position, "文本表单需使用非空 key=value，允许空 value")
	}
	key, content := value[:equals], value[equals+1:]
	if hasAnyControl(key) || strings.ContainsAny(key, ";\"\\") {
		return apifox.KV{}, optionError(name, position, "仅支持不含控制字符或 multipart 元数据的简单字段名")
	}
	if !literal && (strings.HasPrefix(content, "@") || strings.HasPrefix(content, "<") ||
		strings.HasPrefix(content, "(") || strings.ContainsAny(content, ";\"\\")) {
		return apifox.KV{}, optionError(name, position,
			"仅支持简单文本表单；文件、引号语法及 type/filename/headers 元数据不支持，可用 --form-string 表达字面文本")
	}
	if err := noTemplate(key+content, "表单字段"); err != nil {
		return apifox.KV{}, err
	}
	return formRow(key, content), nil
}

// importedURL is a URL split into the parts the workbench stores.
type importedURL struct {
	base     string
	path     string
	query    string
	auth     string
	hasQuery bool
}

// parseURL checks one HTTP(S) URL without decoding its bytes away.
func parseURL(value, command string, warn func(string)) (importedURL, error) {
	if len(value) > maxURLBytes {
		return importedURL{}, fail("URL 超过 65536 字节限制")
	}
	if strings.ContainsAny(value, " \t\n\\") {
		return importedURL{}, fail("URL 不能含空白、控制字符或反斜杠，请使用合法百分编码")
	}
	if err := noTemplate(strings.SplitN(value, "#", 2)[0], "URL"); err != nil {
		return importedURL{}, err
	}
	match := urlShape.FindStringSubmatch(value)
	if match == nil {
		return importedURL{}, fail("请输入一个完整的 HTTP(S) URL")
	}
	scheme := strings.ToLower(match[1])
	authority := match[2]
	auth := ""
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		info := authority[:at]
		if strings.Contains(info, "@") || !strings.Contains(info, ":") {
			return importedURL{}, fail("URL 凭据必须显式提供安全的用户名和密码")
		}
		colon := strings.IndexByte(info, ':')
		user, err := url.PathUnescape(info[:colon])
		if err != nil {
			return importedURL{}, fail("URL 凭据的百分编码或 UTF-8 不合法")
		}
		password, err := url.PathUnescape(info[colon+1:])
		if err != nil {
			return importedURL{}, fail("URL 凭据的百分编码或 UTF-8 不合法")
		}
		if strings.Contains(user, ":") || hasAnyControl(user+password) {
			return importedURL{}, fail("URL 凭据不能安全映射为 Basic 鉴权")
		}
		if err := noTemplate(user+password, "URL 凭据"); err != nil {
			return importedURL{}, err
		}
		auth = user + ":" + password
		authority = authority[at+1:]
		warn("URL 中的显式凭据已移至 Basic Auth；凭据会随接口保存在本机，鉴权握手遵循 Go HTTP 行为。")
	}
	if err := validateHost(authority); err != nil {
		return importedURL{}, err
	}
	path := match[3]
	decoded, err := url.PathUnescape(path)
	if err != nil {
		return importedURL{}, fail("URL 路径的百分编码或 UTF-8 不合法")
	}
	if hasAnyControl(decoded) || strings.ContainsAny(decoded, "{}") {
		return importedURL{}, fail("URL 路径包含控制字符或工作台 Path/环境模板，不能安全按字面量导入")
	}
	if regexp.MustCompile(`(?i)%2f`).MatchString(path) {
		return importedURL{}, fail("URL 路径含编码斜杠，Go 请求构造会改变路径分段，无法无损导入")
	}
	for _, escaped := range regexp.MustCompile(`(?i)%([0-9a-f]{2})`).FindAllStringSubmatch(path, -1) {
		code, _ := strconv.ParseUint(escaped[1], 16, 8)
		ch := byte(code)
		if strings.ContainsAny(string(ch), "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~$&+:=@") {
			return importedURL{}, fail("URL 路径的编码字符会被 Go 转为字面字符，无法保留原始路径字节，请先确认并使用明确的路径")
		}
	}
	for _, part := range strings.Split(decoded, "/") {
		if part == "." || part == ".." {
			return importedURL{}, fail("URL 路径含点路径段，命令客户端和 Go 的规范化行为不一致")
		}
	}
	if command == "curl" && strings.ContainsAny(path+match[4], "[]{}") {
		return importedURL{}, fail("不支持 curl URL 的范围或花括号展开，请使用百分编码的字面 URL")
	}
	if match[5] != "" || strings.Contains(value, "#") {
		warn("URL 片段不会作为 HTTP 请求发送，已移除。")
	}
	if match[1] != scheme {
		warn("URL scheme 已规范为小写。")
	}
	requestPath := path
	if requestPath == "" {
		requestPath = "/"
	}
	beforeFragment := value
	if hash := strings.IndexByte(beforeFragment, '#'); hash >= 0 {
		beforeFragment = beforeFragment[:hash]
	}
	return importedURL{
		base:     scheme + "://" + authority + path,
		path:     requestPath,
		query:    match[4],
		auth:     auth,
		hasQuery: strings.Contains(beforeFragment, "?"),
	}, nil
}

// validateHost checks one URL or Host header authority.
func validateHost(host string) error {
	if host == "" || strings.ContainsAny(host, " \t\n\\/@?#%{}") {
		return fail("URL 或 Host 请求头的主机不合法")
	}
	parsed, err := url.Parse("http://" + host + "/")
	if err != nil || parsed.Hostname() == "" {
		return fail("URL 或 Host 请求头的主机不合法")
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || len(port) > 5 || number < 1 || number > 65535 {
			return fail("URL 或 Host 请求头的端口不合法")
		}
	}
	return nil
}

// encodeRFC3986 encodes one string as encodeURIComponent does.
func encodeRFC3986(value string) string {
	const hex = "0123456789ABCDEF"
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			out.WriteByte(c)
			continue
		}
		out.WriteByte('%')
		out.WriteByte(hex[c>>4])
		out.WriteByte(hex[c&0x0f])
	}
	return out.String()
}

// encodeForm encodes one form value, spaces as "+".
func encodeForm(value string) string {
	return strings.ReplaceAll(encodeRFC3986(value), "%20", "+")
}

// dataURLEncode reads one --data-urlencode value.
func dataURLEncode(value, name string, position int) (string, error) {
	if equals := strings.IndexByte(value, '='); equals >= 0 {
		prefix := ""
		if key := value[:equals]; key != "" {
			prefix = key + "="
		}
		return prefix + encodeRFC3986(value[equals+1:]), nil
	}
	if strings.Contains(value, "@") {
		return "", optionError(name, position, "不支持 --data-urlencode 的文件或 stdin 引用")
	}
	return encodeRFC3986(value), nil
}

// badPercent reports a percent sign that does not start two hex digits.
func badPercent(text string) bool {
	for i := 0; i < len(text); i++ {
		if text[i] != '%' {
			continue
		}
		if i+2 >= len(text) || !isHexDigit(text[i+1]) || !isHexDigit(text[i+2]) {
			return true
		}
	}
	return false
}

// pairs decodes a query or form body exactly once.
type pairsResult struct {
	fields []apifox.KV
	reason string // invalid, utf8, unsafe, template
}

func pairs(text string, form bool) (pairsResult, error) {
	if text == "" {
		return pairsResult{fields: []apifox.KV{}}, nil
	}
	if badPercent(text) || (!form && strings.Contains(text, ";")) {
		return pairsResult{reason: "invalid"}, nil
	}
	pieces := strings.Split(text, "&")
	if len(pieces) > maxRows {
		return pairsResult{}, fail("Query 或表单参数数量超过 10000 限制")
	}
	fields := make([]apifox.KV, 0, len(pieces))
	for _, piece := range pieces {
		equals := strings.IndexByte(piece, '=')
		if equals < 1 {
			return pairsResult{reason: "unsafe"}, nil
		}
		key, err := url.QueryUnescape(piece[:equals])
		if err != nil {
			return pairsResult{reason: "utf8"}, nil
		}
		value, err := url.QueryUnescape(piece[equals+1:])
		if err != nil {
			return pairsResult{reason: "utf8"}, nil
		}
		if strings.Contains(key, "{{") || strings.Contains(value, "{{") {
			return pairsResult{reason: "template"}, nil
		}
		if key == "" || hasAnyControl(key) || (form && hasBadControl(value)) || (!form && hasAnyControl(value)) {
			return pairsResult{reason: "unsafe"}, nil
		}
		if form {
			fields = append(fields, formRow(key, value))
		} else {
			fields = append(fields, row(key, value))
		}
	}
	return pairsResult{fields: fields}, nil
}

// mapQuery moves a URL's query into structured parameters, or leaves it in
// the URL with a warning when that would lose bytes.
func mapQuery(request *apifox.Request, imported importedURL, warn func(string)) error {
	request.URL = imported.base
	if !imported.hasQuery {
		return nil
	}
	if imported.query == "" {
		request.URL += "?"
		return nil
	}
	parsed, err := pairs(imported.query, false)
	if err != nil {
		return err
	}
	if parsed.fields != nil {
		request.QueryParams = parsed.fields
		warn("Query 已解码一次；发送时 Go 会按参数名排序并规范编码，重复值和空值保留，签名 URL 请核对。")
		return nil
	}
	request.URL += "?" + imported.query
	switch parsed.reason {
	case "invalid":
		warn("Query 的百分编码或分隔语法不合法，已保留 URL；当前 Go 请求构造会拒绝发送，请先修正。")
	case "template":
		warn("Query 中的模板样式文本保留在 URL 的百分编码中，避免作为结构化字段被环境变量展开。")
	case "utf8":
		warn("Query 含无法解码的 UTF-8，已保留原 URL，不保证工作台可发送或与命令等价。")
	default:
		warn("Query 含无名、无等号、控制字符或空参数段，已保留在 URL，不静默丢弃。")
	}
	warn("保留的原始 Query 仍受 Go 的解析和规范编码约束，不保证原始 Query 字节或参数顺序。")
	return nil
}

// mapCookies structures one Cookie header when it can be done losslessly.
func mapCookies(request *apifox.Request, warn func(string)) error {
	index := -1
	for i, field := range request.Headers {
		if strings.ToLower(field.Key) == "cookie" {
			index = i
			break
		}
	}
	if index < 0 {
		return nil
	}
	raw := request.Headers[index].Value
	pieces := strings.Split(raw, ";")
	if len(pieces) > maxRows {
		return fail("Cookie 参数数量超过 10000 限制")
	}
	cookies := make([]apifox.KV, 0, len(pieces))
	seen := map[string]bool{}
	for _, piece := range pieces {
		trimmed := strings.TrimLeft(piece, " \t")
		equals := strings.IndexByte(trimmed, '=')
		if equals < 0 {
			warn("Cookie 格式不适合结构化或名称重复，保留原始 Cookie 请求头，不生成重复的 Cookies 字段。")
			return nil
		}
		key, value := trimmed[:equals], trimmed[equals+1:]
		if equals < 1 || !tokenName.MatchString(key) || !cookieVal.MatchString(value) || seen[key] {
			warn("Cookie 格式不适合结构化或名称重复，保留原始 Cookie 请求头，不生成重复的 Cookies 字段。")
			return nil
		}
		seen[key] = true
		cookies = append(cookies, row(key, value))
	}
	canonical := make([]string, 0, len(cookies))
	for _, c := range cookies {
		canonical = append(canonical, c.Key+"="+c.Value)
	}
	joined := strings.Join(canonical, "; ")
	if len(joined) > 8192 {
		warn("Cookie 超过结构化的 8 KiB 限制，保留原始 Cookie 请求头。")
		return nil
	}
	if joined != raw {
		warn("Cookie 已转换为结构化字段，分隔空白按工作台规则生成。")
	}
	request.Cookies = cookies
	request.Headers = append(request.Headers[:index], request.Headers[index+1:]...)
	return nil
}

// mapAuthHeader moves a Bearer or Basic Authorization header into Auth.
func mapAuthHeader(request *apifox.Request, warn func(string)) error {
	index := -1
	for i, field := range request.Headers {
		if strings.ToLower(field.Key) == "authorization" {
			index = i
			break
		}
	}
	if index < 0 {
		return nil
	}
	if request.AuthType != "none" {
		return fail("Authorization 请求头不能与其他鉴权配置同时使用")
	}
	value := request.Headers[index].Value
	if bearer := regexp.MustCompile(`(?i)^Bearer ([A-Za-z0-9\-._~+/]+=*)$`).FindStringSubmatch(value); bearer != nil {
		request.AuthType = "bearer"
		request.AuthRaw = bearer[1]
		request.Headers = append(request.Headers[:index], request.Headers[index+1:]...)
		return nil
	}
	if basic := regexp.MustCompile(`(?i)^Basic ([A-Za-z0-9+/]+={0,2})$`).FindStringSubmatch(value); basic != nil && len(basic[1])%4 == 0 {
		if decoded, ok := decodeBasic(basic[1]); ok {
			request.AuthType = "basic"
			request.AuthRaw = decoded
			request.Headers = append(request.Headers[:index], request.Headers[index+1:]...)
			warn("显式 Basic 请求头已移至 Auth，发送时按 UTF-8 生成 Basic 鉴权。")
			return nil
		}
	}
	warn("Authorization 不能安全映射为 Basic/Bearer Auth，已保留原始请求头。")
	return nil
}

// decodeBasic accepts only a strict, UTF-8 user:password encoding.
func decodeBasic(encoded string) (string, bool) {
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || base64.StdEncoding.EncodeToString(raw) != encoded {
		return "", false
	}
	if !utf8.Valid(raw) {
		return "", false
	}
	decoded := string(raw)
	if !strings.Contains(decoded, ":") || hasAnyControl(decoded) || strings.Contains(decoded, "{{") {
		return "", false
	}
	return decoded, true
}

// mapBody keeps a body's bytes, structuring it only when that is lossless.
func mapBody(request *apifox.Request, raw string, warn func(string)) error {
	if len(raw) > maxInputBytes {
		return fail("编码后的正文超过 1 MiB 限制")
	}
	if err := noTemplate(raw, "正文"); err != nil {
		return err
	}
	contentType := ""
	for _, field := range request.Headers {
		if strings.ToLower(field.Key) == "content-type" {
			contentType = field.Value
			break
		}
	}
	media := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if contentType == "application/x-www-form-urlencoded" {
		parsed, err := pairs(raw, true)
		if err != nil {
			return err
		}
		if parsed.fields != nil {
			kept := make([]string, 0, len(parsed.fields))
			for _, field := range parsed.fields {
				kept = append(kept, encodeForm(field.Key)+"="+encodeForm(field.Value))
			}
			ordered := append([]apifox.KV(nil), parsed.fields...)
			sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Key < ordered[j].Key })
			sorted := make([]string, 0, len(ordered))
			for _, field := range ordered {
				sorted = append(sorted, encodeForm(field.Key)+"="+encodeForm(field.Value))
			}
			if strings.Join(kept, "&") == raw && strings.Join(sorted, "&") == raw {
				request.BodyType = "form-urlencoded"
				request.FormFields = parsed.fields
				return nil
			}
		}
		warn("正文无法无损结构化为 URL-encoded 表单，已保留原文字节及原 Content-Type。")
	}
	request.Body = raw
	if jsonValid(raw) {
		request.BodyType = "json"
		return nil
	}
	request.BodyType = "text"
	if media == "application/json" || strings.HasSuffix(media, "+json") {
		warn("显式 JSON 正文不是工作台可验证的 JSON，已作为文本原样保留，发送时不格式化或阻止其字面内容。")
	}
	return nil
}

// jsonValid accepts JSON the workbench can show, bounded in depth.
func jsonValid(value string) bool {
	if !json.Valid([]byte(value)) {
		return false
	}
	depth := 0
	quoted, escaped := false, false
	for _, c := range value {
		if quoted {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				quoted = false
			}
			continue
		}
		switch c {
		case '"':
			quoted = true
		case '{', '[':
			depth++
			if depth > 10000 {
				return false
			}
		case '}', ']':
			depth--
		}
	}
	return true
}
