// Package commandimport reads one curl or wget command into a request
// definition. It never runs a shell, reads a file or a variable, expands a
// glob, or sends anything: the command is only text.
//
// The rules are the ones the React workbench enforced in services/
// commandImport.ts, moved to Go when the workbench became native UI.
package commandimport

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	maxInputBytes = 1 << 20
	maxURLBytes   = 65536
	maxRows       = 10000
)

var (
	tokenName = regexp.MustCompile(`^[!#$%&'*+\-.^_\x60|~0-9A-Za-z]+$`)
	cookieVal = regexp.MustCompile(`^[\x21\x23-\x2b\x2d-\x3a\x3c-\x5b\x5d-\x7e]*$`)
	urlShape  = regexp.MustCompile(`(?i)^(https?)://([^/?#]*)([^?#]*)(?:\?([^#]*))?(?:#(.*))?$`)
)

// fail returns a diagnostic. Like the React version's, it names a position
// and an option, never an argument value.
func fail(format string, args ...any) error { return fmt.Errorf(format, args...) }

// optionError names the option and the argument it came from.
func optionError(option string, position int, format string, args ...any) error {
	label := ""
	if regexp.MustCompile(`^(?:--[A-Za-z][A-Za-z0-9-]{0,48}|-[A-Za-z#])$`).MatchString(option) {
		label = "（" + option + "）"
	}
	return fail("第 %d 个参数%s：%s", position+1, label, fmt.Sprintf(format, args...))
}

// hasBadControl reports the control characters a command may not carry. Tab,
// newline and carriage return are separators, not content.
func hasBadControl(s string) bool {
	for _, r := range s {
		if r <= 0x08 || r == 0x0b || r == 0x0c || (r >= 0x0e && r <= 0x1f) || (r >= 0x7f && r <= 0x9f) {
			return true
		}
	}
	return false
}

// hasAnyControl reports every control character, tab included.
func hasAnyControl(s string) bool {
	for _, r := range s {
		if r <= 0x1f || (r >= 0x7f && r <= 0x9f) {
			return true
		}
	}
	return false
}

// hasBadHeaderControl rejects the bytes a header name or value may not carry.
func hasBadHeaderControl(s string) bool {
	for _, r := range s {
		if r <= 0x08 || (r >= 0x0a && r <= 0x1f) || (r >= 0x7f && r <= 0x9f) {
			return true
		}
	}
	return false
}

// noTemplate refuses text the workbench would expand as a variable.
func noTemplate(text, context string) error {
	if strings.Contains(text, "{{") {
		return fail("%s包含工作台模板起始符，无法按命令字面量安全导入", context)
	}
	return nil
}

// ansiQuote decodes one $'…' literal as a run of bytes.
func ansiQuote(text string, start int) (string, int, error) {
	var out []byte
	i := start
	simple := map[byte]byte{
		'a': 7, 'b': 8, 'e': 27, 'E': 27, 'f': 12, 'n': 10, 'r': 13, 't': 9, 'v': 11,
		'\\': 92, '\'': 39, '"': 34, '?': 63,
	}
	for i < len(text) {
		if text[i] == '\'' {
			value := string(out)
			if !utf8.ValidString(value) || hasBadControl(value) {
				return "", 0, fail("字符位置 %d：ANSI 引号包含非法 UTF-8 或控制字符", start+1)
			}
			return value, i + 1, nil
		}
		if text[i] != '\\' {
			from := i
			for i < len(text) && text[i] != '\\' && text[i] != '\'' {
				i++
			}
			out = append(out, text[from:i]...)
			continue
		}
		escapePos := i
		i++
		if i >= len(text) {
			return "", 0, fail("字符位置 %d：未完成 ANSI 转义", escapePos+1)
		}
		c := text[i]
		i++
		switch {
		case simple[c] != 0 || c == 'a' || c == 'b' || c == 'e' || c == 'E' || c == 'f' || c == 'n' || c == 'r' || c == 't' || c == 'v' || c == '\\' || c == '\'' || c == '"' || c == '?':
			out = append(out, simple[c])
		case c >= '0' && c <= '7':
			digits := string(c)
			for len(digits) < 3 && i < len(text) && text[i] >= '0' && text[i] <= '7' {
				digits += string(text[i])
				i++
			}
			byteValue, err := parseBase(digits, 8)
			if err != nil || byteValue > 255 {
				return "", 0, fail("字符位置 %d：ANSI 字节转义超出范围", escapePos+1)
			}
			out = append(out, byte(byteValue))
		case c == 'x':
			digits := ""
			for len(digits) < 2 && i < len(text) && isHexDigit(text[i]) {
				digits += string(text[i])
				i++
			}
			if digits == "" {
				return "", 0, fail("字符位置 %d：ANSI 十六进制转义缺少数字", escapePos+1)
			}
			byteValue, _ := parseBase(digits, 16)
			out = append(out, byte(byteValue))
		case c == 'u' || c == 'U':
			count := 4
			if c == 'U' {
				count = 8
			}
			if i+count > len(text) || !allHex(text[i:i+count]) {
				return "", 0, fail("字符位置 %d：ANSI Unicode 转义不完整", escapePos+1)
			}
			point, _ := parseBase(text[i:i+count], 16)
			if point > 0x10ffff || (point >= 0xd800 && point <= 0xdfff) {
				return "", 0, fail("字符位置 %d：ANSI Unicode 码点不合法", escapePos+1)
			}
			out = append(out, []byte(string(rune(point)))...)
			i += count
		default:
			return "", 0, fail("字符位置 %d：不支持此 ANSI 转义", escapePos+1)
		}
	}
	return "", 0, fail("字符位置 %d：ANSI 引号未闭合", start+1)
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func allHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isHexDigit(s[i]) {
			return false
		}
	}
	return true
}

func parseBase(s string, base int) (int, error) {
	var value int
	for i := 0; i < len(s); i++ {
		var digit int
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			digit = int(c - '0')
		case c >= 'a' && c <= 'f':
			digit = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			digit = int(c-'A') + 10
		default:
			return 0, fmt.Errorf("not a digit")
		}
		if digit >= base {
			return 0, fmt.Errorf("not a digit")
		}
		value = value*base + digit
	}
	return value, nil
}

// tokenize reads the words of one command line: a deliberately small POSIX
// shell subset, which never expands a variable or runs a substitution.
func tokenize(text string) ([]string, error) {
	if len(text) > maxInputBytes {
		return nil, fail("命令超过 1 MiB UTF-8 限制")
	}
	if !utf8.ValidString(text) || hasBadControl(text) {
		return nil, fail("命令包含非法 Unicode 或控制字符")
	}
	tokens := make([]string, 0, 16)
	var word strings.Builder
	active := false
	terminated := false
	finish := func() error {
		if !active {
			return nil
		}
		if len(tokens) >= maxRows {
			return fail("命令参数数量超过 10000 限制")
		}
		tokens = append(tokens, word.String())
		word.Reset()
		active = false
		return nil
	}
	continuation := func(i int) int {
		if i >= len(text) {
			return 0
		}
		if text[i] == '\n' {
			return 1
		}
		if text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n' {
			return 2
		}
		return 0
	}
	i := 0
	for i < len(text) {
		c := text[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			if err := finish(); err != nil {
				return nil, err
			}
			if (c == '\r' || c == '\n') && len(tokens) > 0 {
				terminated = true
			}
			i++
			continue
		}
		if terminated {
			return nil, fail("字符位置 %d：只支持一条命令，请使用反斜杠续行", i+1)
		}
		switch {
		case c == '\\':
			if length := continuation(i + 1); length > 0 {
				i += 1 + length
				continue
			}
			if i+1 >= len(text) {
				return nil, fail("字符位置 %d：未完成转义", i+1)
			}
			word.WriteByte(text[i+1])
			active = true
			i += 2
		case c == '\'':
			end := strings.IndexByte(text[i+1:], '\'')
			if end < 0 {
				return nil, fail("字符位置 %d：单引号未闭合", i+1)
			}
			word.WriteString(text[i+1 : i+1+end])
			active = true
			i += end + 2
		case c == '"':
			start := i
			i++
			active = true
			closed := false
			for i < len(text) {
				if text[i] == '"' {
					i++
					closed = true
					break
				}
				if text[i] == '$' || text[i] == '`' {
					return nil, fail("字符位置 %d：不支持变量展开或命令替换", i+1)
				}
				if text[i] == '\\' {
					if length := continuation(i + 1); length > 0 {
						i += 1 + length
						continue
					}
					if i+1 >= len(text) {
						return nil, fail("字符位置 %d：未完成转义", i+1)
					}
					if strings.ContainsRune("$`\"\\", rune(text[i+1])) {
						word.WriteByte(text[i+1])
						i += 2
						continue
					}
					// POSIX double quotes keep the backslash before others.
					word.WriteByte('\\')
					i++
					continue
				}
				word.WriteByte(text[i])
				i++
			}
			if !closed {
				return nil, fail("字符位置 %d：双引号未闭合", start+1)
			}
		case c == '$' && i+1 < len(text) && text[i+1] == '\'':
			value, end, err := ansiQuote(text, i+2)
			if err != nil {
				return nil, err
			}
			word.WriteString(value)
			active = true
			i = end
		default:
			if strings.ContainsRune("$`|&;<>()", rune(c)) {
				return nil, fail("字符位置 %d：不支持变量、命令替换、管道、重定向或多命令语法", i+1)
			}
			if strings.ContainsRune("*?[]{}", rune(c)) {
				return nil, fail("字符位置 %d：不支持未引号的 glob 或花括号展开，请引用或转义字面参数", i+1)
			}
			if c == '~' || (!active && c == '#') {
				return nil, fail("字符位置 %d：不支持 shell 注释或主目录展开", i+1)
			}
			word.WriteByte(c)
			active = true
			i++
		}
	}
	if err := finish(); err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return nil, fail("请输入一条 curl 或 wget 命令")
	}
	return tokens, nil
}
