package workbench

import (
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

func TestResponsePreviewPreservesJSONTokens(t *testing.T) {
	raw := `{"z":1e+02,"z":-0,"n":9007199254740993,"s":"\u0020{}","total":269.90}`
	want := "{\n  \"z\": 1e+02,\n  \"z\": -0,\n  \"n\": 9007199254740993,\n  \"s\": \"\\u0020{}\",\n  \"total\": 269.90\n}"
	formatted := makeResponsePreview(raw, false)
	if !formatted.colored || formatted.text != want {
		t.Fatalf("JSON preview = %+v", formatted)
	}
	doc := responseCodeDocument(formatted, apiColors(&ui.Theme{}))
	if got := doc.Text().String(); got != want {
		t.Fatalf("highlighted text = %q", got)
	}
	for _, test := range []struct {
		name, input, want string
		textMode, plain   bool
	}{
		{"text", raw, raw, true, false},
		{"invalid JSON", `{"x":`, `{"x":`, false, false},
		{"invalid UTF-8", "a\xffz", "a\uFFFDz", false, false},
		{"large", strings.Repeat("a", responseRichLimit+1), strings.Repeat("a", responseRichLimit+1), false, true},
		{"deep", strings.Repeat("[", 65) + "0" + strings.Repeat("]", 65), strings.Repeat("[", 65) + "0" + strings.Repeat("]", 65), false, true},
		{"many lines", strings.Repeat("x\n", responseLineLimit), strings.Repeat("x\n", responseLineLimit), true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := makeResponsePreview(test.input, test.textMode)
			if v.text != test.want || v.plain != test.plain || v.colored {
				t.Fatalf("unexpected fallback: bytes=%d, note=%q, plain=%t, colored=%t", len(v.text), v.note, v.plain, v.colored)
			}
		})
	}
}

func TestResponseInspectorLayoutAndActions(t *testing.T) {
	a, tt, tab := editorTest(t)
	long := strings.Repeat("ab12cd34", 24)
	r := &apifox.RequestResult{
		OK: true, StatusCode: 200, StatusText: "OK", DurationMs: 128,
		Body:    `{"data":{"orderId":"ord_0715","status":"paid","total":269.90,"currency":"CNY","items":[{"sku":"KB-75","quantity":1}]},"meta":{"sequence":9007199254740993,"hasMore":false}}`,
		Headers: map[string]string{"Content-Type": "application/json; charset=utf-8", "Link": long},
		Method:  "POST", ResolvedURL: "https://api.example.test/v1/orders/search?cursor=" + long,
		RequestHeaders: map[string]string{"Accept": "application/json"}, RequestBody: `{"limit":20}`,
	}
	r.SizeBytes = int64(len(r.Body))
	tab.result = r
	tt.Frame()
	nav := layoutBox(t, tt, "响应导航")
	pane := layoutBox(t, tt, "响应面板")
	code := layoutBox(t, tt, "响应 Body 只读内容")
	assertNear(t, "navigation width", nav.W, responseNavWidth)
	assertInside(t, "code", code, pane)
	if code.X <= nav.X+nav.W || code.H < 50 {
		t.Fatalf("invalid desktop inspector: nav=%+v code=%+v", nav, code)
	}
	layoutSnapshot(t, tt, "native-response-body-1440")
	clickControl(t, tt, ui.RoleButton, "复制原文")
	if tt.Clipboard() != r.Body || a.toast != "已复制响应 Body 原文" {
		t.Fatal("copy did not report the original response")
	}
	clickControl(t, tt, ui.RoleButton, "响应格式 Text")
	if got := tab.response.document.Text().String(); got != r.Body {
		t.Fatalf("text mode = %q", got)
	}
	clickControl(t, tt, ui.RoleButton, "自动换行")
	if !tab.response.noWrap {
		t.Fatal("wrap switch did not toggle")
	}
	layoutBox(t, tt, "响应 Body 横向滚动区")
	if view := layoutBox(t, tt, "响应 Body 只读内容"); view.H < 30 {
		t.Fatalf("horizontal scroller lost editor: %+v", view)
	}
	clickControl(t, tt, ui.RoleButton, "自动换行")
	clickControl(t, tt, ui.RoleButton, "响应格式 JSON")
	clickControl(t, tt, ui.RoleTab, "响应 Body 页签")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if tab.respPage != 1 {
		t.Fatalf("down arrow selected view %d", tab.respPage)
	}
	header := layoutBox(t, tt, "响应头表格")
	value := layoutBox(t, tt, long)
	assertInside(t, "long header", value, header)
	if value.H < 30 {
		t.Fatalf("long header did not wrap: %+v", value)
	}
	layoutSnapshot(t, tt, "native-response-headers-1440")
	clickControl(t, tt, ui.RoleTab, "实际请求")
	layoutBox(t, tt, "实际请求头表格")
	url := layoutBox(t, tt, r.ResolvedURL)
	assertInside(t, "resolved URL", url, pane)
	if url.H < 30 {
		t.Fatalf("long URL did not wrap: %+v", url)
	}
	layoutSnapshot(t, tt, "native-response-request-1440")
	clickControl(t, tt, ui.RoleButton, "复制 URL")
	if tt.Clipboard() != r.ResolvedURL {
		t.Fatal("did not copy URL from snapshot")
	}
	clickControl(t, tt, ui.RoleButton, "复制请求 Body 原文")
	if tt.Clipboard() != r.RequestBody || a.dirty {
		t.Fatal("snapshot copy did not preserve data or changed the project")
	}
	tt.SetSize(1024, 680)
	tt.Frame()
	assertNear(t, "compact nav height", layoutBox(t, tt, "响应页签").H, apiTabHeight)
	if _, ok := tt.Find("响应导航"); ok {
		t.Fatal("wide sidebar remained in compact mode")
	}
	if tab.respPage != 2 {
		t.Fatal("resize changed selected view")
	}
	layoutSnapshot(t, tt, "native-response-request-1024")
	clickControl(t, tt, ui.RoleTab, "响应 Body 页签")
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if tab.respPage != 1 {
		t.Fatalf("right arrow selected view %d", tab.respPage)
	}
	assertInside(t, "compact long header", layoutBox(t, tt, long), layoutBox(t, tt, "响应头表格"))
	clickControl(t, tt, ui.RoleTab, "响应 Body 页签")
	layoutSnapshot(t, tt, "native-response-body-1024")
}

func TestResponseInspectorDoesNotSubstituteDraft(t *testing.T) {
	_, tt, tab := editorTest(t)
	tab.result = &apifox.RequestResult{Error: "变量未解析"}
	tab.respPage = 2
	tt.Frame()
	layoutBox(t, tt, "未生成请求快照")
	if _, ok := tt.Find("复制 URL"); ok {
		t.Fatal("offered copy for a nonexistent snapshot")
	}
	tab.result = &apifox.RequestResult{StatusCode: 422, StatusText: "Unprocessable Entity", Body: `{"error":"invalid"}`}
	tab.respPage = 0
	tt.Frame()
	layoutBox(t, tt, "422 Unprocessable Entity")
	layoutBox(t, tt, "响应 Body 只读内容")
	if !reflect.DeepEqual(tab.result.Body, `{"error":"invalid"}`) {
		t.Fatal("HTTP error body changed")
	}
	tab.sending = true
	tt.Frame()
	layoutBox(t, tt, "正在等待响应")
	if _, ok := tt.Find("响应 Body 只读内容"); ok {
		t.Fatal("old result was shown while waiting")
	}
}
