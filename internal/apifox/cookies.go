package apifox

import (
	"fmt"
	"net/http"
	"strings"
)

// The limit covers the complete structured Cookie field value, including '='
// and '; ' separators. Legacy manual Cookie headers keep their old behavior.
const maxCookieHeaderBytes = 8 << 10

// cookieValueValid accepts exactly RFC 6265 cookie-octet, including empty values.
// Do not trim, quote, URL-encode or use http.Cookie's lossy sanitization.
func cookieValueValid(value string) bool {
	for i := 0; i < len(value); i++ {
		c := value[i]
		if !(c == 0x21 || c >= 0x23 && c <= 0x2b || c >= 0x2d && c <= 0x3a || c >= 0x3c && c <= 0x5b || c >= 0x5d && c <= 0x7e) {
			return false
		}
	}
	return true
}

// prepareCookies runs after Headers and Auth. Header presence (not Get, which
// conflates absent and empty) detects raw conflicts after name substitution.
// Validation is transactional: no header is changed until all rows are valid.
func prepareCookies(headers http.Header, rows []KV, vars map[string]string) error {
	hasRaw := false
	for name := range headers {
		if strings.EqualFold(name, "Cookie") {
			hasRaw = true
			break
		}
	}
	seen := map[string]bool{}
	var value strings.Builder
	for i, row := range rows {
		if !row.Enabled || row.Key == "" {
			continue
		}
		fail := func(message string) error { return fmt.Errorf("Cookies 第 %d 行：%s", i+1, message) }
		name, err := substituteStrict(row.Key, vars)
		if err != nil {
			return fail("存在未定义或未解析的变量")
		}
		text, err := substituteStrict(row.Value, vars)
		if err != nil {
			return fail("存在未定义或未解析的变量")
		}
		if !mockToken(name) || !cookieValueValid(text) {
			return fail("名称或值不合法")
		}
		if seen[name] {
			return fail("名称重复")
		}
		if hasRaw {
			return fail("不能与手动 Cookie 请求头或 Cookie API Key 同时使用")
		}
		separator := ""
		if value.Len() > 0 {
			separator = "; "
		}
		remaining := maxCookieHeaderBytes - value.Len() - len(separator) - 1
		if len(name) > remaining || len(text) > remaining-len(name) {
			return fail("Cookie 请求头超过 8 KiB 限制")
		}
		seen[name] = true
		value.WriteString(separator)
		value.WriteString(name)
		value.WriteByte('=')
		value.WriteString(text)
	}
	if value.Len() > 0 {
		headers.Set("Cookie", value.String())
	}
	return nil
}
