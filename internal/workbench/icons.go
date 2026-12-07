package workbench

import "github.com/egoist/mygo/ui"

// The rail and the request line use 16 DIP linear glyphs, drawn in the theme's
// text color (the SVGs' currentColor). They are inline so the workbench does
// not depend on the whiteboard's icon set.
var (
	iconCanvas       = glyph(`<rect x="3" y="4" width="18" height="13" rx="2"/><path d="M8 21h8M12 17v4"/>`)
	iconBoard        = glyph(`<path d="M3 17l5-5 4 4 7-7"/><path d="M3 21h18"/>`)
	iconBullet       = glyph(`<path d="M5 6h.01M9 6h10M5 12h.01M9 12h10M5 18h.01M9 18h10"/>`)
	iconGlobe        = glyph(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18"/>`)
	iconPlay         = glyph(`<path d="M7 4l12 8-12 8z"/>`)
	iconServer       = glyph(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 9l3 3-3 3M14 15h3"/>`)
	iconSend         = glyph(`<path d="M4 12l16-8-6 16-2-6z"/>`)
	iconDots         = glyph(`<circle cx="5" cy="12" r="1.4"/><circle cx="12" cy="12" r="1.4"/><circle cx="19" cy="12" r="1.4"/>`)
	iconFolder       = glyph(`<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z"/>`)
	iconChevronRight = glyph(`<path d="M9 6l6 6-6 6"/>`)
	iconChevronDown  = glyph(`<path d="M6 9l6 6 6-6"/>`)
	iconPlus         = glyph(`<path d="M12 5v14M5 12h14"/>`)
	iconCollapse     = glyph(`<path d="M6 15l6-6 6 6"/><path d="M6 20l6-6 6 6"/>`)
	iconTrash        = glyph(`<path d="M4 7h16M9 7V5h6v2M6 7l1 13h10l1-13M10 11v6M14 11v6"/>`)
	iconSave         = glyph(`<path d="M5 4h11l3 3v13H5z"/><path d="M8 4v5h7V4"/><rect x="8" y="13" width="8" height="6"/>`)
	iconClock        = glyph(`<circle cx="12" cy="12" r="8"/><path d="M12 7v5l3 2"/>`)
	iconCheck        = glyph(`<path d="M5 12l5 5 9-11"/>`)
	iconPlug         = glyph(`<path d="M9 3v6M15 3v6"/><path d="M6 9h12v3a6 6 0 0 1-12 0z"/><path d="M12 18v3"/>`)
	iconPencil       = glyph(`<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="M14 6l4 4"/>`)
	iconStop         = glyph(`<rect x="6" y="6" width="12" height="12" rx="1"/>`)
	iconRefresh      = glyph(`<path d="M20 12a8 8 0 1 1-2.34-5.66"/><path d="M20 4v4h-4"/>`)
	iconCopy         = glyph(`<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/>`)
	iconImport       = glyph(`<path d="M12 3v10M8 9l4 4 4-4"/><path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/>`)
	iconMove         = glyph(`<path d="M8 3L4 7l4 4"/><path d="M4 7h16"/><path d="M16 21l4-4-4-4"/><path d="M20 17H4"/>`)
	iconArrowUp      = glyph(`<path d="M12 19V5"/><path d="M5 12l7-7 7 7"/>`)
	iconArrowDown    = glyph(`<path d="M12 5v14"/><path d="M19 12l-7 7-7-7"/>`)
	iconX            = glyph(`<path d="M6 6l12 12M18 6L6 18"/>`)
)

// glyph parses one inline SVG body, in the stroke style of the app's icons.
func glyph(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}
