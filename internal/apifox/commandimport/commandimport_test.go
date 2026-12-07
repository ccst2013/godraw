package commandimport

import (
	"strings"
	"testing"

	"godraw/internal/apifox"
)

func mustParse(t *testing.T, command string) Parsed {
	t.Helper()
	parsed, err := Parse(command)
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return parsed
}

func mustFail(t *testing.T, command, want string) error {
	t.Helper()
	_, err := Parse(command)
	if err == nil {
		t.Fatalf("%s: expected an error containing %q", command, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("%s: err = %q, want %q", command, err.Error(), want)
	}
	return err
}

func hasWarning(warnings []string, want string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, want) {
			return true
		}
	}
	return false
}

func TestDefaultsAndNaming(t *testing.T) {
	parsed := mustParse(t, `curl 'https://api.example.com/users?page=1'`)
	if parsed.Command != "curl" {
		t.Fatalf("command = %q", parsed.Command)
	}
	got := parsed.Request
	if got.Method != "GET" || got.ParameterVersion != 2 || got.TimeoutMs != 0 ||
		got.BodyType != "none" || got.AuthType != "none" || got.Body != "" {
		t.Fatalf("defaults = %+v", got)
	}
	if got.Name != "GET /users" {
		t.Fatalf("name = %q", got.Name)
	}
	if len(got.QueryParams) != 1 || got.QueryParams[0].Key != "page" || got.QueryParams[0].Value != "1" {
		t.Fatalf("query = %+v", got.QueryParams)
	}
	if got.URL != "https://api.example.com/users" {
		t.Fatalf("url = %q", got.URL)
	}
	if len(got.Headers) != 0 || len(got.Cookies) != 0 || len(got.FormFields) != 0 {
		t.Fatalf("unexpected fields: %+v", got)
	}
	if !hasWarning(parsed.Warnings, "未指定超时") {
		t.Fatalf("warnings = %v", parsed.Warnings)
	}
}

func TestOptionsTakeTheLastValue(t *testing.T) {
	parsed := mustParse(t, `curl -X post -X PUT -H 'A: 1' -A 'agent' -H 'User-Agent: mine' -m 2.5 https://x.example/a`)
	if parsed.Request.Method != "PUT" {
		t.Fatalf("method = %q", parsed.Request.Method)
	}
	if !hasWarning(parsed.Warnings, "重复的方法") {
		t.Fatalf("warnings = %v", parsed.Warnings)
	}
	agents := 0
	for _, field := range parsed.Request.Headers {
		if strings.EqualFold(field.Key, "User-Agent") {
			agents++
			if field.Value != "mine" {
				t.Fatalf("user-agent = %q", field.Value)
			}
		}
	}
	if agents != 1 {
		t.Fatalf("user-agent headers = %d (%+v)", agents, parsed.Request.Headers)
	}
	if parsed.Request.TimeoutMs != 2500 {
		t.Fatalf("timeout = %d", parsed.Request.TimeoutMs)
	}
}

func TestURLThroughFlagAndSeparator(t *testing.T) {
	parsed := mustParse(t, `curl --url https://x.example/one`)
	if parsed.Request.URL != "https://x.example/one" {
		t.Fatalf("url = %q", parsed.Request.URL)
	}
	separated := mustParse(t, `curl -- https://x.example/two`)
	if separated.Request.URL != "https://x.example/two" {
		t.Fatalf("url = %q", separated.Request.URL)
	}
	mustFail(t, `curl https://x.example/a https://x.example/b`, "一次只能导入一个 URL")
}

func TestQuotingAndContinuation(t *testing.T) {
	parsed := mustParse(t, "curl -X POST https://x.example/a \\\n  -H 'X-A: 1'")
	if parsed.Request.Method != "POST" || len(parsed.Request.Headers) != 1 {
		t.Fatalf("request = %+v", parsed.Request)
	}
	parsed = mustParse(t, `curl 'https://x.example/a?p=*'`)
	if len(parsed.Request.QueryParams) != 1 || parsed.Request.QueryParams[0].Value != "*" {
		t.Fatalf("query = %+v", parsed.Request.QueryParams)
	}
	parsed = mustParse(t, `curl $'https://x.example/a?p=caf\xc3\xa9'`)
	if len(parsed.Request.QueryParams) != 1 || parsed.Request.QueryParams[0].Value != "café" {
		t.Fatalf("query = %+v", parsed.Request.QueryParams)
	}
}

func TestQueryDecodedOnce(t *testing.T) {
	parsed := mustParse(t, `curl 'https://x.example/s?b=2&a=1&a=&x=%E4%B8%AD&p=%2525'`)
	query := parsed.Request.QueryParams
	if len(query) != 5 {
		t.Fatalf("query = %+v", query)
	}
	if query[0].Key != "b" || query[1].Key != "a" || query[2].Value != "" || query[3].Value != "中" || query[4].Value != "%25" {
		t.Fatalf("query = %+v", query)
	}
	if parsed.Request.URL != "https://x.example/s" {
		t.Fatalf("url = %q", parsed.Request.URL)
	}
	// An encoded template stays in the URL instead of becoming a field.
	templated := mustParse(t, `curl 'https://x.example/s?q=%7B%7Bname%7D%7D'`)
	if len(templated.Request.QueryParams) != 0 || !strings.Contains(templated.Request.URL, "%7B%7Bname%7D%7D") {
		t.Fatalf("templated = %+v", templated.Request)
	}
	if !hasWarning(templated.Warnings, "模板") {
		t.Fatalf("warnings = %v", templated.Warnings)
	}
	// An explicit empty query and a fragment both survive as the URL has them.
	fragment := mustParse(t, `curl 'https://x.example/s?#part'`)
	if fragment.Request.URL != "https://x.example/s?" {
		t.Fatalf("url = %q", fragment.Request.URL)
	}
	if !hasWarning(fragment.Warnings, "片段") {
		t.Fatalf("warnings = %v", fragment.Warnings)
	}
}

func TestBodiesAndJSON(t *testing.T) {
	parsed := mustParse(t, `curl -X POST https://x.example/a -d 'a=1' -d 'b=2'`)
	if parsed.Request.BodyType != "json" && parsed.Request.BodyType != "form-urlencoded" {
		t.Fatalf("body type = %q", parsed.Request.BodyType)
	}
	jsonBody := mustParse(t, `curl -X POST https://x.example/a --json '{"big":12345678901234567890}'`)
	if jsonBody.Request.BodyType != "json" || jsonBody.Request.Body != `{"big":12345678901234567890}` {
		t.Fatalf("json = %+v", jsonBody.Request)
	}
	hasCT, hasAccept := false, false
	for _, field := range jsonBody.Request.Headers {
		switch strings.ToLower(field.Key) {
		case "content-type":
			hasCT = field.Value == "application/json"
		case "accept":
			hasAccept = field.Value == "application/json"
		}
	}
	if !hasCT || !hasAccept {
		t.Fatalf("headers = %+v", jsonBody.Request.Headers)
	}
	// Repeated --json concatenates without a separator.
	joined := mustParse(t, `curl --json '{"a":1}' --json '{"b":2}' https://x.example/a`)
	if joined.Request.Body != `{"a":1}{"b":2}` {
		t.Fatalf("body = %q", joined.Request.Body)
	}
	// Invalid explicit JSON stays text, with a warning.
	bad := mustParse(t, `curl -X POST https://x.example/a -H 'Content-Type: application/json' -d '{oops}'`)
	if bad.Request.BodyType != "text" || bad.Request.Body != "{oops}" {
		t.Fatalf("bad = %+v", bad.Request)
	}
	if !hasWarning(bad.Warnings, "不是工作台可验证的 JSON") {
		t.Fatalf("warnings = %v", bad.Warnings)
	}
	// An explicit Content-Type wins over the default.
	kept := mustParse(t, `curl -X POST https://x.example/a -H 'Content-Type: application/json; charset=utf-8' -d 'hello'`)
	for _, field := range kept.Request.Headers {
		if strings.EqualFold(field.Key, "Content-Type") && field.Value != "application/json; charset=utf-8" {
			t.Fatalf("content type = %q", field.Value)
		}
	}
}

func TestFormBodies(t *testing.T) {
	parsed := mustParse(t, `curl https://x.example/a -H 'Content-Type: application/x-www-form-urlencoded' -d 'a=1&b=2'`)
	if parsed.Request.BodyType != "form-urlencoded" || len(parsed.Request.FormFields) != 2 {
		t.Fatalf("form = %+v", parsed.Request)
	}
	unsorted := mustParse(t, `curl https://x.example/a -H 'Content-Type: application/x-www-form-urlencoded' -d 'b=2&a=1'`)
	if unsorted.Request.BodyType != "text" || unsorted.Request.Body != "b=2&a=1" {
		t.Fatalf("unsorted = %+v", unsorted.Request)
	}
	multipart := mustParse(t, `curl https://x.example/a -F 'name=alice' -F 'tag=x' -F 'tag=y'`)
	if multipart.Request.BodyType != "form-data" || len(multipart.Request.FormFields) != 3 {
		t.Fatalf("multipart = %+v", multipart.Request)
	}
	literal := mustParse(t, `curl https://x.example/a --form-string 'note=@literal;type=text/plain'`)
	if literal.Request.FormFields[0].Value != "@literal;type=text/plain" {
		t.Fatalf("literal = %+v", literal.Request.FormFields[0])
	}
	mustFail(t, `curl https://x.example/a -F 'file=@/etc/passwd'`, "仅支持简单文本表单")
	mustFail(t, `curl https://x.example/a -F 'a=1' -d 'b=2'`, "不能与其他正文选项混合使用")
}

func TestGetMovesDataIntoQuery(t *testing.T) {
	parsed := mustParse(t, `curl -G https://x.example/a -d 'b=2' -d 'a=1'`)
	if parsed.Request.Method != "GET" || len(parsed.Request.QueryParams) != 2 || parsed.Request.BodyType != "none" {
		t.Fatalf("request = %+v", parsed.Request)
	}
	if has := parsed.Request.Headers; len(has) != 0 {
		t.Fatalf("headers = %+v", has)
	}
	mustFail(t, `curl -G https://x.example/a -d 'a b'`, "--get 的 data 含未编码空白")
}

func TestDataURLEncode(t *testing.T) {
	parsed := mustParse(t, `curl https://x.example/a --data-urlencode 'q=a b!'`)
	if parsed.Request.Body != "q=a%20b%21" {
		t.Fatalf("body = %q", parsed.Request.Body)
	}
	mustFail(t, `curl https://x.example/a --data-urlencode '@/tmp/x'`, "不支持 --data-urlencode 的文件")
}

func TestHeadersAndCookies(t *testing.T) {
	parsed := mustParse(t, `curl https://x.example/a -H 'X-Trace: ab' -b 'sid=abc; theme=dark'`)
	if len(parsed.Request.Headers) != 1 || parsed.Request.Headers[0].Key != "X-Trace" {
		t.Fatalf("headers = %+v", parsed.Request.Headers)
	}
	if len(parsed.Request.Cookies) != 2 || parsed.Request.Cookies[0].Key != "sid" || parsed.Request.Cookies[1].Value != "dark" {
		t.Fatalf("cookies = %+v", parsed.Request.Cookies)
	}
	// A Cookie header that cannot be structured stays as it came.
	raw := mustParse(t, `curl https://x.example/a -H 'Cookie: a=1; a=2'`)
	if len(raw.Request.Cookies) != 0 || len(raw.Request.Headers) != 1 {
		t.Fatalf("raw cookie = %+v", raw.Request)
	}
	if !hasWarning(raw.Warnings, "保留原始 Cookie") {
		t.Fatalf("warnings = %v", raw.Warnings)
	}
	mustFail(t, `curl https://x.example/a -H 'Cookie: a=1' -b 'b=2'`, "Cookie 选项不能与 Cookie 请求头同时使用")
	mustFail(t, `curl https://x.example/a -H 'Content-Length: 3'`, "此传输或代理请求头")
	mustFail(t, `curl https://x.example/a -H 'X-A: 1' -H 'X-A: 2'`, "重复请求头")
	mustFail(t, `curl https://x.example/a -H 'X-A: 1' -H 'Transfer-Encoding: chunked'`, "此传输或代理请求头")
}

func TestAuth(t *testing.T) {
	bearer := mustParse(t, `curl https://x.example/a -H 'Authorization: Bearer abc.def'`)
	if bearer.Request.AuthType != "bearer" || bearer.Request.AuthRaw != "abc.def" || len(bearer.Request.Headers) != 0 {
		t.Fatalf("bearer = %+v", bearer.Request)
	}
	basic := mustParse(t, `curl https://x.example/a -H 'Authorization: Basic YWxpY2U6c2VjcmV0'`)
	if basic.Request.AuthType != "basic" || basic.Request.AuthRaw != "alice:secret" {
		t.Fatalf("basic = %+v", basic.Request)
	}
	kept := mustParse(t, `curl https://x.example/a -H 'Authorization: Basic !!!'`)
	if kept.Request.AuthType != "none" || len(kept.Request.Headers) != 1 {
		t.Fatalf("kept = %+v", kept.Request)
	}
	user := mustParse(t, `curl https://x.example/a -u alice:secret`)
	if user.Request.AuthType != "basic" || user.Request.AuthRaw != "alice:secret" {
		t.Fatalf("user = %+v", user.Request)
	}
	mustFail(t, `curl https://x.example/a -u alice`, "必须显式提供 username:password")
	mustFail(t, `curl https://alice:secret@x.example/a -u bob:pw`, "不能重复或冲突配置")
	mustFail(t, `curl https://x.example/a -u a:b -H 'Authorization: Bearer t'`, "不能重复或冲突配置")
}

func TestURLCredentialsBecomeBasic(t *testing.T) {
	parsed := mustParse(t, `curl 'https://alice:se%63ret@x.example/a'`)
	if parsed.Request.AuthType != "basic" || parsed.Request.AuthRaw != "alice:secret" {
		t.Fatalf("auth = %+v", parsed.Request)
	}
	if strings.Contains(parsed.Request.URL, "@") {
		t.Fatalf("url kept credentials: %q", parsed.Request.URL)
	}
	if !hasWarning(parsed.Warnings, "显式凭据已移至 Basic Auth") {
		t.Fatalf("warnings = %v", parsed.Warnings)
	}
	mustFail(t, `curl 'https://x.example:99999/a'`, "端口不合法")
	mustFail(t, `curl 'https://x.example/a%2Fb'`, "编码斜杠")
	mustFail(t, `curl 'https://x.example/a%41'`, "会被 Go 转为字面字符")
	mustFail(t, `curl 'https://x.example/a/../b'`, "点路径段")
}

func TestWgetCommands(t *testing.T) {
	post := mustParse(t, `wget -q --method=POST --body-data='{"a":1}' https://x.example/a`)
	if post.Command != "wget" || post.Request.Method != "POST" || post.Request.Body != `{"a":1}` {
		t.Fatalf("post = %+v", post.Request)
	}
	if !hasWarning(post.Warnings, "已忽略 wget") {
		t.Fatalf("warnings = %v", post.Warnings)
	}
	spider := mustParse(t, `wget --spider https://x.example/a`)
	if spider.Request.Method != "HEAD" {
		t.Fatalf("spider method = %q", spider.Request.Method)
	}
	mustFail(t, `wget --body-data 'x' https://x.example/a`, "必须配合显式 --method")
	mustFail(t, `wget --post-data 'x' --method=PUT https://x.example/a`, "与非 POST 的显式方法冲突")
	mustFail(t, `wget --http-user=alice https://x.example/a`, "必须显式同时提供")
	creds := mustParse(t, `wget --http-user=alice --http-password=pw https://x.example/a`)
	if creds.Request.AuthType != "basic" || creds.Request.AuthRaw != "alice:pw" {
		t.Fatalf("creds = %+v", creds.Request)
	}
}

func TestRefusals(t *testing.T) {
	cases := []struct{ command, want string }{
		{`curl https://x.example/a | cat`, "不支持变量、命令替换、管道"},
		{`curl https://x.example/a && curl https://x.example/b`, "不支持变量、命令替换、管道"},
		{"curl https://x.example/a\ncurl https://x.example/b", "只支持一条命令"},
		{`sh -c 'curl https://x.example/a'`, "仅支持一条明确的 curl 或 wget 命令"},
		{`curl https://x.example/$TOKEN`, "不支持变量、命令替换、管道"},
		{`curl "https://x.example/$TOKEN"`, "不支持变量展开或命令替换"},
		{`curl https://x.example/*`, "不支持未引号的 glob"},
		{`curl https://x.example/a --data @file.json`, "不支持从文件或 stdin 读取正文"},
		{`curl https://x.example/a --proxy http://p:1`, "不支持此选项"},
		{`curl ftp://x.example/a`, "请输入一个完整的 HTTP(S) URL"},
		{`curl https://x.example/a -m 200`, "超时必须在 1–120000 毫秒之间"},
		{`curl https://x.example/a -X TRACE`, "HTTP 方法不在工作台支持范围内"},
		{`curl https://x.example/a -H 'X-A: {{secret}}'`, "模板起始符"},
		{`echo hello`, "仅支持一条明确的 curl 或 wget 命令"},
	}
	for _, tc := range cases {
		mustFail(t, tc.command, tc.want)
	}
}

func TestErrorsDoNotEchoSecrets(t *testing.T) {
	err := mustFail(t, `curl https://x.example/a -u alice:supersecret -H 'X-A: {{v}}'`, "模板起始符")
	for _, secret := range []string{"supersecret", "alice:"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error echoes %q: %s", secret, err.Error())
		}
	}
	err = mustFail(t, `curl https://x.example/a -H 'Authorization: Bearer tok' -H 'X-A: {{v}}'`, "模板起始符")
	if strings.Contains(err.Error(), "tok") {
		t.Fatalf("error echoes the token: %s", err.Error())
	}
}

func TestBounds(t *testing.T) {
	big := strings.Repeat("a", maxInputBytes+1)
	mustFail(t, "curl https://x.example/a -d '"+big+"'", "1 MiB")
	mustFail(t, `curl https://x.example/a `+strings.Repeat(`-H x `, maxRows), "参数数量超过")
}

func TestOnlyDefinitionsAreReturned(t *testing.T) {
	parsed := mustParse(t, `curl https://x.example/a`)
	if parsed.Request.ID != "" {
		t.Fatalf("import invented an ID: %q", parsed.Request.ID)
	}
	if strings.Contains(parsed.Request.Name, "?") || strings.Contains(parsed.Request.Name, "@") {
		t.Fatalf("name leaks the URL: %q", parsed.Request.Name)
	}
	if _, ok := any(parsed.Request).(apifox.Request); !ok {
		t.Fatal("unexpected request type")
	}
}
