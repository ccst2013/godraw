package workbench

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"godraw/internal/apifox"
)

const (
	responseRichLimit = 250_000
	responseLineLimit = 1_200
	responseBodyFont  = 14
)

var responseJSONToken = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?|true|false|null|[{}\[\],:]`)

type responseViewState struct {
	textMode  bool
	noWrap    bool
	source    *apifox.RequestResult
	dark      bool
	wasText   bool
	preview   responseBodyPreview
	document  *richtext.Document
	lineWidth float32
}

type responseBodyPreview struct {
	text, note string
	colored    bool
	plain      bool
}

// Only indentation changes in JSON mode; never round-trip through a Go value.
// Bound expansion before calling Indent, including deep and very wide arrays.
func makeResponsePreview(raw string, textMode bool) responseBodyPreview {
	text := strings.ToValidUTF8(raw, "\uFFFD")
	if len(text) > responseRichLimit || strings.Count(text, "\n") >= responseLineLimit {
		return responseBodyPreview{text: text, note: "大文本 · 原始文本", plain: true}
	}
	if textMode {
		return responseBodyPreview{text: text, note: "原始文本"}
	}
	if !utf8.ValidString(raw) || !json.Valid([]byte(raw)) {
		return responseBodyPreview{text: text, note: "非 JSON · 原始文本"}
	}
	depth, cost, lines := 0, len(raw), 0
	for _, token := range responseJSONToken.FindAllString(raw, -1) {
		switch token {
		case "{", "[":
			depth++
			if depth > 64 {
				return responseBodyPreview{text: text, note: "嵌套较深 · 原始文本", plain: true}
			}
		case "}", "]":
			depth--
		case ":":
			cost++
		default:
			if token != "," {
				continue
			}
		}
		if token != ":" {
			cost += depth*2 + 1
			lines++
		}
		if cost > responseRichLimit || lines >= responseLineLimit {
			return responseBodyPreview{text: text, note: "大文本 · 原始文本", plain: true}
		}
	}
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, []byte(raw), "", "  "); err != nil {
		return responseBodyPreview{text: text, note: "非 JSON · 原始文本"}
	}
	text = formatted.String()
	if strings.Count(text, "\n") >= responseLineLimit {
		return responseBodyPreview{text: raw, note: "大文本 · 原始文本", plain: true}
	}
	return responseBodyPreview{text: text, note: "已格式化", colored: true}
}

func responseCodeDocument(v responseBodyPreview, p apiPalette) *richtext.Document {
	if !v.colored {
		return richtext.NewDocument(richtext.NewText(v.text))
	}
	var runs []richtext.Run
	at := 0
	for _, hit := range responseJSONToken.FindAllStringIndex(v.text, -1) {
		start, end := hit[0], hit[1]
		token := v.text[start:end]
		var color ui.Color
		switch token[0] {
		case '"':
			color = p.success
			if end < len(v.text) && v.text[end] == ':' {
				color = p.patch
			}
		case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			color = p.warn
		case 't', 'f', 'n':
			color = p.primary
		default:
			continue
		}
		if start > at {
			runs = append(runs, richtext.Run{Text: v.text[at:start]})
		}
		runs = append(runs, richtext.Run{Text: token, Attributes: richtext.Attributes{Color: readableEditorColor(color, p.sidebar)}})
		at = end
	}
	if at < len(v.text) {
		runs = append(runs, richtext.Run{Text: v.text[at:]})
	}
	return richtext.NewDocument(richtext.TextOf(richtext.Paragraph{Runs: runs}))
}
func (s *responseViewState) clearPreview() {
	s.source, s.document, s.lineWidth = nil, nil, 0
	s.preview = responseBodyPreview{}
}

func (s *responseViewState) refresh(result *apifox.RequestResult, dark bool, p apiPalette) {
	if s.source == result && s.wasText == s.textMode && s.dark == dark {
		return
	}
	s.source, s.wasText, s.dark = result, s.textMode, dark
	s.preview = makeResponsePreview(result.Body, s.textMode)
	s.document, s.lineWidth = nil, 0
	if !s.preview.plain && result.Body != "" {
		s.document = responseCodeDocument(s.preview, p)
	}
}

func (a *App) responseBody(c *ui.Context, tab *requestTab, p apiPalette, x float32) {
	if tab.result.Body == "" {
		message := "未收到响应 Body"
		if tab.result.StatusCode > 0 && tab.result.Error == "" && !tab.result.Cancelled {
			message = "响应 Body 为空"
		}
		ui.Text(c, message).Padding(10, x).TextColor(p.muted)
		return
	}
	s := &tab.response
	s.refresh(tab.result, c.Theme().Dark, p)
	ui.Column(c.Key("response-body-card")).Fill().MinWidth(0).MinHeight(0).Margin(7, x, 9).
		Border(1, p.line).Radius(6).Background(p.sidebar).Clip().Children(func() {
		ui.Row(c.Key("response-body-tools")).Height(38).Shrink(0).FillWidth().MinWidth(0).Gap(4).Padding(0, 6).
			AlignItems(ui.Center).Background(p.head).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			for i, label := range []string{"JSON", "Text"} {
				textMode := i == 1
				selected := s.textMode == textMode
				b := apiTextButton(c, "response-mode-"+label, "响应格式 "+label, p).AccessSelected(selected).MinWidth(43).Shrink(0)
				b.Children(func() { ui.Text(c, label).FontSize(12) })
				if selected && !b.Pressed() {
					b.Background(p.selected).FontWeight(650)
				}
				b.TextColor(readableEditorColor(p.primary, p.head)).OnClick(func() { s.textMode = textMode })
			}
			ui.Text(c, s.preview.note).FontSize(12).SingleLine().MinWidth(0).TextColor(p.muted).Tooltip(s.preview.note)
			ui.Spacer(c).Grow(1).MinWidth(0)
			if s.document != nil {
				b := apiTextButton(c, "response-wrap", "自动换行", p).AccessSelected(!s.noWrap).Shrink(0)
				if !s.noWrap && !b.Pressed() {
					b.Background(p.selected)
				}
				b.OnClick(func() { s.noWrap = !s.noWrap })
			}
			a.responseCopy(c, "copy-response-body", "复制原文", tab.result.Body, "已复制响应 Body 原文", p)
		})
		if s.document == nil {
			text := s.preview.text
			responseReadOnly(c, tab.result, "响应 Body 只读内容", &text, p).Fill()
			return
		}
		if !s.noWrap {
			responseRichViewer(c, s.document, p)
			return
		}
		// The rich editor wraps to its box; give it the natural line width
		// inside a native horizontal scroller when wrapping is switched off.
		if s.lineWidth == 0 {
			s.lineWidth = 1
			for line := range strings.SplitSeq(s.preview.text, "\n") {
				line = strings.ReplaceAll(line, "\t", "    ")
				w, _ := c.MeasureText(0, ui.Span{Text: line, Font: apiMono(), Size: responseBodyFont})
				s.lineWidth = max(s.lineWidth, w)
			}
		}
		ui.ScrollHorizontal(c.Key("body-horizontal-scroll")).Fill().MinHeight(0).MinWidth(0).
			AlignItems(ui.Stretch).Label("响应 Body 横向滚动区").Children(func() {
			ui.Column(c).Width(s.lineWidth + 68).MinWidthPercent(100).FillHeight().MinHeight(0).Shrink(0).Children(func() {
				responseRichViewer(c, s.document, p)
			})
		})
	})
}

func responseRichViewer(c *ui.Context, doc *richtext.Document, p apiPalette) {
	ui.Row(c.Key(doc)).Fill().MinWidth(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		lines := doc.VisibleParagraphs()
		ui.Box(c.Key("line-numbers")).Width(42).Shrink(0).FillHeight().BorderEndWidth(1).BorderColor(p.line).DrawOver(func(painter *ui.Painter, r ui.Rect) {
			painter.Clip(r, 0, func() {
				for _, line := range lines {
					number := strconv.Itoa(line.Index + 1)
					painter.Text(r.X+r.W-9-float32(len(number))*7, r.Y+line.Top+2, number, 11, p.muted)
				}
			})
		})
		richtext.EditorBase(c.Key("body-content"), doc, richtext.EditorOptions{
			Label: "响应 Body 只读内容", ReadOnly: true, NoMarkdown: true,
			Font:  ui.Font{Family: apiMono(), Size: responseBodyFont, LineHeight: 1.55},
			Theme: &richtext.Theme{Text: p.code, Muted: p.muted, Selection: p.selected},
		}).Grow(1).FillHeight().MinWidth(0).MinHeight(0).Padding(7, 10).Background(p.sidebar)
	})
}

func responseReadOnly(c *ui.Context, key any, label string, text *string, p apiPalette) ui.Element {
	return ui.TextAreaBase(c.Key(key), text).ReadOnly(true).MinHeight(0).MinWidth(0).Font(apiMono()).
		FontSize(responseBodyFont).LineHeight(1.55).Padding(7, 10).BorderWidth(0).Radius(0).
		Background(p.sidebar).TextColor(p.code).Label(label)
}
