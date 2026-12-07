package workbench

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

func editorTest(t *testing.T) (*App, *ui.Tester, *requestTab) {
	t.Helper()
	a, tt := newTest(t, 1440, 900)
	seedLayoutData(a)
	a.page = PageAPIs
	tab := a.ActiveTab()
	if err := a.flushNow(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.saveMu.Lock()
		if a.saveTimer != nil {
			a.saveTimer.Stop()
		}
		a.saveMu.Unlock()
	})
	tt.Frame()
	return a, tt, tab
}

func replaceEditorText(t *testing.T, tt *ui.Tester, label, value string) {
	t.Helper()
	click(t, tt, label)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(value)
	tt.Frame()
}

func TestRequestWorkbenchJSONFormatPreservesTokens(t *testing.T) {
	for _, raw := range []string{
		`{"z":"{{token}}","a":900719925474099312345,"a":1.2300e+40,"escape":"\u0061\/\n","negative":-0}`,
		`[1e-9999,123456789012345678901234567890,{"b":true,"a":null}]`,
		`"{{baseUrl}}"`, `[]`, `{}`, `null`,
	} {
		t.Run(raw, func(t *testing.T) {
			a := &App{}
			tab := &requestTab{request: apifox.Request{BodyType: "json", Body: raw}}
			defer func() {
				if a.saveTimer != nil {
					a.saveTimer.Stop()
				}
			}()
			var want bytes.Buffer
			if err := json.Indent(&want, []byte(raw), "", "  "); err != nil {
				t.Fatal(err)
			}
			a.formatJSONBody(tab)
			if tab.request.Body != want.String() || tab.formatErr != "" {
				t.Fatalf("formatted = %q, error = %q", tab.request.Body, tab.formatErr)
			}
			var before, after bytes.Buffer
			_ = json.Compact(&before, []byte(raw))
			_ = json.Compact(&after, []byte(tab.request.Body))
			if before.String() != after.String() {
				t.Fatal("formatter changed raw JSON tokens")
			}
			if a.dirty != (raw != want.String()) {
				t.Fatalf("dirty = %t for actual change %t", a.dirty, raw != want.String())
			}
			a.dirty = false
			a.formatJSONBody(tab)
			if a.dirty {
				t.Fatal("formatting unchanged content marked dirty")
			}
		})
	}
}

func TestRequestWorkbenchInvalidFormatKeepsDraft(t *testing.T) {
	for _, raw := range []string{"", "   ", `{"a":`, `{"a":{{value}}}`, `{"a":1,}`, `{} {}`} {
		for _, dirty := range []bool{false, true} {
			a := &App{dirty: dirty, saveErr: "existing save error"}
			tab := &requestTab{request: apifox.Request{BodyType: "json", Body: raw}}
			a.formatJSONBody(tab)
			if tab.request.Body != raw || tab.formatErr == "" || a.dirty != dirty || a.saveTimer != nil || a.saveErr != "existing save error" {
				t.Fatalf("invalid format changed state: raw=%q tab=%+v dirty=%t", raw, tab, a.dirty)
			}
		}
	}
}

func TestRequestWorkbenchTabsMapAndKeepIndependentViews(t *testing.T) {
	a, tt, tab := editorTest(t)
	if PageHeaders != 1 || PageCookies != 2 || PageBody != 3 || PageAuth != 4 {
		t.Fatal("stored Page constant semantics changed")
	}
	before := tab.request
	var right float32
	for i, label := range []string{"Params", "Body", "Headers", "Cookies", "Auth"} {
		box := layoutBox(t, tt, label)
		if i > 0 && box.X < right {
			t.Fatalf("tab %s is out of order", label)
		}
		right = box.X + box.W
		click(t, tt, label)
		if tab.page != requestPageOrder[i] || a.dirty {
			t.Fatalf("%s mapped to %d, dirty=%t", label, tab.page, a.dirty)
		}
	}
	click(t, tt, "Params")
	click(t, tt, "Path 参数")
	if tab.paramPage != 1 || a.dirty {
		t.Fatal("Path view switch changed model")
	}
	if _, ok := tt.Find("query 参数表"); ok {
		t.Fatal("Query table is drawn in Path view")
	}
	if _, ok := tt.Find("path 参数表"); !ok {
		t.Fatal("Path table is missing")
	}
	a.tabs = append(a.tabs, &requestTab{folderID: tab.folderID, request: apifox.Request{ID: "second", Name: "第二接口", Method: "GET", BodyType: "none", AuthType: "none"}})
	a.activeTab = 1
	tt.Frame()
	if a.ActiveTab().paramPage != 0 {
		t.Fatal("new request inherited Path view")
	}
	a.activeTab = 0
	tt.Frame()
	if tab.paramPage != 1 || !reflect.DeepEqual(tab.request, before) || a.dirty {
		t.Fatal("request view/draft did not survive tab switch")
	}
	click(t, tt, "Query 参数")
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if tab.paramPage != 1 || !tt.Focused("Path 参数") || a.dirty {
		t.Fatal("native secondary tab keyboard navigation failed")
	}
	click(t, tt, "Params")
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if tab.page != PageBody || !tt.Focused("Body") || a.dirty {
		t.Fatal("native primary tab keyboard mapping failed")
	}
}

func TestRequestWorkbenchContinuousKVInputAndDirty(t *testing.T) {
	for _, table := range []struct {
		label     string
		page, sub int
	}{
		{"query", PageParams, 0}, {"path", PageParams, 1}, {"header", PageHeaders, 0}, {"cookie", PageCookies, 0}, {"form", PageBody, 0},
	} {
		t.Run(table.label, func(t *testing.T) {
			a, tt, tab := editorTest(t)
			tab.request.QueryParams, tab.request.PathParams, tab.request.Headers, tab.request.Cookies, tab.request.FormFields = nil, nil, nil, nil, nil
			tab.request.BodyType = "form-urlencoded"
			tab.page, tab.paramPage = table.page, table.sub
			tt.Frame()
			click(t, tt, "新参数名")
			for i, text := range []string{"p", "a", "g", "e"} {
				tt.Type(text)
				tt.Frame()
				rows := requestTestRows(tab, table.label)
				if len(*rows) != 1 || (*rows)[0].Key != "page"[:i+1] || !(*rows)[0].Enabled {
					t.Fatalf("continuous entry = %+v at pass %d", *rows, i)
				}
				if !tt.Focused(table.label + "-0-key") {
					t.Fatalf("promoted row lost focus at pass %d", i)
				}
			}
			if !a.dirty {
				t.Fatal("continuous entry did not mark dirty")
			}
			for _, column := range []string{"value", "desc"} {
				if err := a.flushNow(); err != nil {
					t.Fatal(err)
				}
				replaceEditorText(t, tt, table.label+"-0-"+column, "changed")
				if !a.dirty {
					t.Fatalf("%s edit did not mark dirty", column)
				}
			}
			if err := a.flushNow(); err != nil {
				t.Fatal(err)
			}
			click(t, tt, table.label+"-0-on")
			if !a.dirty || (*requestTestRows(tab, table.label))[0].Enabled {
				t.Fatal("checkbox edit did not mark dirty/disable")
			}
			replaceEditorText(t, tt, table.label+"-0-value", "disabled draft")
			if (*requestTestRows(tab, table.label))[0].Enabled {
				t.Fatal("editing disabled row re-enabled it")
			}
		})
	}
}

func requestTestRows(tab *requestTab, label string) *[]apifox.KV {
	switch label {
	case "path":
		return &tab.request.PathParams
	case "header":
		return &tab.request.Headers
	case "cookie":
		return &tab.request.Cookies
	case "form":
		return &tab.request.FormFields
	default:
		return &tab.request.QueryParams
	}
}

func TestRequestWorkbenchBodyRadioDraftsAndFormatFocus(t *testing.T) {
	a, tt, tab := editorTest(t)
	tab.page = PageBody
	tab.request.Body, tab.request.BodyType = `{"n":1}`, "json"
	tab.request.FormFields = []apifox.KV{{Enabled: false, Key: "draft", Value: "retained", Type: "string"}}
	tt.Frame()
	beforeForm := append([]apifox.KV(nil), tab.request.FormFields...)
	for i, label := range []string{"Text", "x-www-form-urlencoded", "form-data", "none", "JSON"} {
		if err := a.flushNow(); err != nil {
			t.Fatal(err)
		}
		click(t, tt, label)
		want := []string{"text", "form-urlencoded", "form-data", "none", "json"}[i]
		if tab.request.BodyType != want || !a.dirty || !tt.Focused(label) {
			t.Fatalf("radio %s => %q dirty=%t focused=%t", label, tab.request.BodyType, a.dirty, tt.Focused(label))
		}
		if tab.request.Body != `{"n":1}` || !reflect.DeepEqual(tab.request.FormFields, beforeForm) {
			t.Fatal("body type switch discarded text or form draft")
		}
	}
	click(t, tt, "格式化 JSON")
	if tab.request.Body != "{\n  \"n\": 1\n}" || !tt.Focused("请求正文") {
		t.Fatalf("format/focus = %q, focused=%t", tab.request.Body, tt.Focused("请求正文"))
	}
	if err := a.flushNow(); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "格式化 JSON")
	if a.dirty {
		t.Fatal("unchanged UI formatting marked dirty")
	}
	replaceEditorText(t, tt, "请求正文", `{"bad":`)
	if err := a.flushNow(); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "格式化 JSON")
	if a.dirty || tab.request.Body != `{"bad":` || tab.formatErr == "" || !tt.Focused("请求正文") {
		t.Fatal("failed UI formatting did not preserve draft/focus")
	}
}

func TestRequestWorkbenchLineAndAuthEdits(t *testing.T) {
	a, tt, tab := editorTest(t)
	for _, edit := range []struct{ label, value string }{{"接口名称", "新名称"}, {"请求 URL", "https://example.invalid/edited"}} {
		replaceEditorText(t, tt, edit.label, edit.value)
		if !a.dirty || !tt.Focused(edit.label) {
			t.Fatalf("%s did not dirty or keep focus", edit.label)
		}
		if err := a.flushNow(); err != nil {
			t.Fatal(err)
		}
	}
	click(t, tt, "HTTP 方法")
	click(t, tt, "POST")
	if tab.request.Method != "POST" || !a.dirty {
		t.Fatal("method selection did not update draft")
	}
	for _, kind := range []string{"none", "bearer", "basic", "apikey"} {
		tab.page, tab.request.AuthType = PageAuth, kind
		tt.Frame()
		if kind != "none" {
			if err := a.flushNow(); err != nil {
				t.Fatal(err)
			}
			value := "X-Test={{" + kind + "}}"
			replaceEditorText(t, tt, "鉴权值", value)
			if tab.request.AuthRaw != value || !a.dirty {
				t.Fatalf("auth %s edit lost", kind)
			}
		}
	}
}

func TestRequestWorkbenchErrorVisibility(t *testing.T) {
	for _, test := range []struct {
		message   string
		page, sub int
	}{
		{"Path 参数名称重复", PageParams, 1}, {"路径包含未填写或禁用的 Path 参数", PageParams, 1},
		{"URL Query 编码不合法", PageParams, 0}, {"JSON Body 不合法", PageBody, 0},
		{"Cookie 冲突", PageCookies, 0}, {"请求头名称或值不合法", PageHeaders, 0},
		{"API Key 需使用合法 Header=Value 格式", PageAuth, 0},
	} {
		tab := &requestTab{page: PageAuth}
		tab.revealError(test.message)
		if tab.page != test.page || tab.paramPage != test.sub {
			t.Fatalf("%q revealed page=%d sub=%d", test.message, tab.page, tab.paramPage)
		}
	}
}

func TestRequestWorkbenchResponseViewsAreReadOnly(t *testing.T) {
	a, tt, tab := editorTest(t)
	tab.result.Method, tab.result.ResolvedURL = "GET", "https://example.invalid/me"
	tab.result.RequestHeaders = map[string]string{"Accept": "application/json"}
	before := *tab.result
	for i, view := range responseLabels {
		clickControl(t, tt, ui.RoleTab, view)
		if i == 0 {
			click(t, tt, "响应 Body 只读内容")
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("must not edit")
			tt.Frame()
			if got := tab.response.document.Text().String(); got != tab.response.preview.text {
				t.Fatalf("read-only Body was edited: %q", got)
			}
		}
		if tab.respPage != i || !reflect.DeepEqual(*tab.result, before) || a.dirty {
			t.Fatalf("read-only view %s changed model", view)
		}
	}
	for _, state := range []struct {
		result  *apifox.RequestResult
		sending bool
		label   string
	}{
		{nil, false, "未发送"}, {nil, true, "发送中"},
		{&apifox.RequestResult{Cancelled: true}, false, "已取消"},
		{&apifox.RequestResult{Error: "failure"}, false, "请求失败"},
		{&apifox.RequestResult{StatusCode: 204, StatusText: "No Content"}, false, "204 No Content"},
	} {
		tab.result, tab.sending, tab.respPage = state.result, state.sending, 0
		tt.Frame()
		if _, ok := tt.Find(state.label); !ok {
			t.Fatalf("response state %s missing", state.label)
		}
	}
}

func TestRequestWorkbenchSharedKVDefaultUnchanged(t *testing.T) {
	a := &App{}
	rows := []apifox.KV{{Enabled: false, Key: "existing", Value: "v"}}
	changed := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			a.kvEditor(c, &rows, kvOptions{Label: "shared", Changed: func() { changed++ }})
		})
	}, 800, 600)
	tt.Frame()
	for _, label := range []string{"名称", "值", "说明", "新参数名"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("default table lost %s", label)
		}
	}
	if _, ok := tt.Find("参数名"); ok {
		t.Fatal("shared table opted in implicitly")
	}
	click(t, tt, "新参数名")
	for _, s := range []string{"n", "e", "w"} {
		tt.Type(s)
		tt.Frame()
	}
	if len(rows) != 2 || rows[1].Key != "new" || rows[0].Enabled || changed == 0 {
		t.Fatalf("shared continuous entry changed behavior: %+v notices=%d", rows, changed)
	}
}

func TestRequestWorkbenchEnabledSummary(t *testing.T) {
	rows := []apifox.KV{{Enabled: true, Key: "a"}, {Enabled: false, Key: "b"}, {Enabled: true, Key: "c"}}
	if enabledCountText(rows) != "2" || enabledCountText(nil) != "0" {
		t.Fatal("enabled summary includes disabled rows")
	}
	for i, page := range requestPageOrder {
		if requestPageIndex(page) != i {
			t.Fatal(fmt.Sprintf("page mapping %d is not reversible", page))
		}
	}
	if !reflect.DeepEqual(responseHeaderNames(map[string]string{"Z": "z", "a": "a"}), []string{"a", "Z"}) {
		t.Fatal("response headers no longer sorted")
	}
}

func TestRequestWorkbenchClosePreservesSavedAndUnsavedDraft(t *testing.T) {
	for _, saveFirst := range []bool{false, true} {
		t.Run(fmt.Sprint(saveFirst), func(t *testing.T) {
			a, tt, tab := editorTest(t)
			tab.request.URL = "https://example.invalid/edited"
			tab.request.Name = "保留草稿"
			tab.request.Body = `{"keep":true}`
			a.requestSave()
			if saveFirst {
				if err := a.flushNow(); err != nil {
					t.Fatal(err)
				}
			}
			folder, id := tab.folderID, tab.request.ID
			a.closeTab(0)
			tt.Frame()
			a.openRequest(folder, id)
			tt.Frame()
			if got := a.ActiveTab().request; got.URL != tab.request.URL || got.Name != tab.request.Name || got.Body != tab.request.Body {
				t.Fatalf("reopened stale draft: %+v", got)
			}
			if err := a.flushNow(); err != nil {
				t.Fatal(err)
			}
			p, err := a.svc.GetProject()
			if err != nil {
				t.Fatal(err)
			}
			if p.Folders[0].Requests[0].URL != tab.request.URL {
				t.Fatal("reopen overwrote saved edits")
			}
		})
	}
}

func TestRequestWorkbenchCloseKeepsActiveRequestAndAccessibleAction(t *testing.T) {
	a, tt, first := editorTest(t)
	for i := 1; i <= 2; i++ {
		r := first.request
		r.ID = fmt.Sprint(i)
		r.Name = fmt.Sprintf("接口%d", i)
		a.project.Folders[0].Requests = append(a.project.Folders[0].Requests, r)
		a.openRequest(first.folderID, r.ID)
	}
	a.activeTab = 1
	active := a.ActiveTab()
	a.closeTab(0)
	tt.Frame()
	if a.ActiveTab() != active {
		t.Fatal("closing preceding tab changed active request")
	}
	label := "关闭 " + active.request.Name
	// The product's card tab uses a 24 DIP close icon inside the tab.
	if node, ok := tt.AccessByRole(ui.RoleButton, label); !ok || !node.Focusable || node.Bounds.W < 24 || node.Bounds.H < 24 {
		t.Fatalf("close action inaccessible: %+v found=%t", node, ok)
	}
	click(t, tt, label)
	tt.Frame()
	if len(a.tabs) != 1 {
		t.Fatal("accessible close action did not close exactly one request")
	}
}

func TestRequestWorkbenchStatusContrast(t *testing.T) {
	luminance := func(c ui.Color) float64 {
		channel := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*channel(c.R) + .7152*channel(c.G) + .0722*channel(c.B)
	}
	for _, theme := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		for _, background := range []ui.Color{editorSurface(theme), theme.Surface, theme.Accent} {
			// A saturated accent background cannot reach 4.5:1 with any text;
			// status text never sits on it, so compare only feasible pairs.
			best := func() float64 {
				bg := luminance(background)
				white := (luminance(ui.RGB(255, 255, 255)) + .05) / (bg + .05)
				black := (bg + .05) / (luminance(ui.RGB(0, 0, 0)) + .05)
				return max(white, black)
			}()
			if best < 4.5 {
				continue
			}
			for _, color := range []ui.Color{theme.TextMuted, theme.Accent, theme.Success, theme.Warning, theme.Danger, theme.AccentText} {
				adjusted := readableEditorColor(color, background)
				fg, bg := luminance(adjusted), luminance(background)
				if ratio := (max(fg, bg) + .05) / (min(fg, bg) + .05); ratio < 4.5 {
					t.Fatalf("status contrast %.2f dark=%t", ratio, theme.Dark)
				}
			}
		}
	}
}

func TestRequestWorkbenchAttachmentResolvesAfterSliceGrowth(t *testing.T) {
	a := &App{project: apifox.Project{ID: "project-a"}}
	rows := make([]apifox.KV, 1, 1)
	rows[0] = apifox.KV{Key: "attachment", Type: "file"}
	resolve := a.attachmentRowResolver(&rows, 0)
	old := &rows[0]
	rows = append(rows, apifox.KV{Key: "new-row"})
	if resolve() == old || resolve() != &rows[0] {
		t.Fatal("resolver retained old backing-array pointer")
	}
	resolve().File = &apifox.FormFile{ID: "demo", Name: "sample.txt"}
	if rows[0].File == nil || old.File != nil {
		t.Fatal("attachment was assigned outside current draft")
	}
	rows = nil
	if resolve() != nil {
		t.Fatal("removed row still resolves")
	}
	rows = append(rows, apifox.KV{})
	a.project.ID = "project-b"
	if resolve() != nil {
		t.Fatal("attachment resolves after project switch")
	}
}

func TestRequestWorkbenchSeparatorKeyboardAndCapturedDrag(t *testing.T) {
	a, tt, _ := editorTest(t)
	if a.editorPercent != 48 {
		t.Fatalf("initial configuration share = %v", a.editorPercent)
	}
	separator, ok := tt.AccessByRole(ui.RoleSplitter, apiSeparatorLabel)
	if !ok || !separator.Focusable || separator.Bounds.H != 44 {
		t.Fatalf("separator is not a native 44 DIP target: %+v found=%t", separator, ok)
	}
	identity := layoutBox(t, tt, "接口名称路径状态")
	line := layoutBox(t, tt, "请求操作栏")
	click(t, tt, apiSeparatorLabel)
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	assertNear(t, "keyboard down share", a.editorPercent, 52)
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	assertNear(t, "keyboard up share", a.editorPercent, 48)
	grip := layoutBox(t, tt, apiSeparatorLabel)
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	tt.Press(x, y)
	tt.Frame()
	tt.Move(x, y+24)
	tt.Frame()
	tt.Release(x, y+24)
	tt.Frame()
	if a.editorPercent <= 48 || a.editorPercent > 72 || a.dirty {
		t.Fatalf("drag share=%v dirty=%t", a.editorPercent, a.dirty)
	}
	assertNear(t, "drag leaves identity fixed", layoutBox(t, tt, "接口名称路径状态").Y, identity.Y)
	assertNear(t, "drag leaves URL bar fixed", layoutBox(t, tt, "请求操作栏").Y, line.Y)
	if a.editorDragging {
		t.Fatal("released separator kept its dragging flag")
	}
}

func TestRequestWorkbenchDraftTitleAndPathPresentation(t *testing.T) {
	_, tt, tab := editorTest(t)
	replaceEditorText(t, tt, "接口名称", "目录同步草稿")
	if _, ok := tt.AccessByRole(ui.RoleTab, "目录同步草稿"); !ok {
		t.Fatal("open tab title did not follow draft")
	}
	if node, ok := tt.AccessByRole(ui.RoleTreeItem, "GET 目录同步草稿"); !ok && node.Name == "" {
		// Tree items may expose child text without the method's separator.
		found := false
		for _, node := range tt.AccessAll() {
			if node.Role == ui.RoleTreeItem && strings.Contains(node.Name, "目录同步草稿") {
				found = true
			}
		}
		if !found {
			t.Fatal("directory title did not follow unsaved active draft")
		}
	}
	if tab.request.Name != "目录同步草稿" {
		t.Fatal("presentation changed draft name")
	}
}
