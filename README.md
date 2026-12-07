# godraw

A local, native whiteboard in the manner of [tldraw](https://github.com/tldraw/tldraw),
written in Go and drawn with [MyGo](https://github.com/egoist/mygo)'s native UI: no web
view, no JavaScript. It reads and writes tldraw's `.tldr` files.

godraw is an independent reimplementation. It contains no tldraw code and isn't
affiliated with tldraw, Inc.

## Run

```sh
go run .                    # open the whiteboard workspace
go run . drawing.tldr       # open a drawing in the same window
go run . --workbench        # start in API Workbench mode
go tool mygo build          # package build/<platform>/godraw.app and a .dmg
go test ./...
```

## Try the showcase

```sh
go run . examples/showcase.tldr
```

Three pages: a poster with a live diagram (drag a box and its arrows follow), a generative
flow field of 1,700 pen strokes, and a sheet of every style. `go run ./examples/showcase`
regenerates it.

## What it does

**Tools.** Select, hand, draw, eraser, arrow, text, note, image, line, highlighter, laser,
frame, and 20 geo shapes. Keep a tool selected with `Q`. Press `?` for every shortcut.

**Editing.** Multiple selection and brush selection, move, resize, rotate, flip, duplicate,
alt-drag to copy, snapping (hold `⌘`), grid, group and ungroup, lock, reorder, align and
distribute, copy and paste, undo and redo, and multiple pages.

**Shapes.**
- Hand-drawn, dashed, dotted and solid strokes
- None, semi, solid, pattern and full fills
- Four sizes and four fonts
- Opacity
- Labels on shapes, notes and arrows
- Arrows that bind to shapes and follow them, bend, or route as elbows, with eight arrowheads
- Lines with draggable vertices and curves
- Frames that clip and hold their contents

**Documents.** The whiteboard and API Workbench share one window. The whiteboard
lists `.tldr` files from Documents and can open files from other folders. Use the
top bar to switch modes without closing the current drawing or API tabs.
`CmdOrCtrl+S` saves the current drawing. Edited drawings are also saved before
switching away or closing. If a disk conflict is detected, use **File → Save Drawing As…**
to keep your version without replacing the changed file. Legacy crash-recovery
drafts from the old document controller are not imported automatically.

**Export.** PNG and SVG, of the selection or the page.

**Screenshot.** ⌘⇧6 freezes the screen, dims what you don't pick, and takes the window
under the pointer whole — Tab walks the windows that overlap there. It magnifies the
pixels while the region is picked, and draws over it with rectangles, circles, four
arrows, a pen, text (with a filled chip), and mosaics — brushed, boxed, or patterned. Undo
and redo every stroke; Enter copies the region, at the screen's own pixels, to the
clipboard. See [docs/screenshot.md](docs/screenshot.md).

**View.** Pan, zoom and pinch, zoom to fit, minimap, dark mode, focus mode.

## Compatibility with tldraw

Files are written at the versions of `@tldraw/tlschema` 5.6.0, and tldraw migrates them as
it opens them. Against that package's validators, the app's output passes for every record
type it writes, and the test fixture `internal/doc/testdata/tldraw.tldr` was made with
tldraw's own encoder.

What the app doesn't model is kept and written back: shapes of unknown types (embeds,
bookmarks and video show as labeled boxes), record `meta`, and rich text you haven't edited.

Known differences:

- Rich text shows as plain text. Bold, lists and so on survive until you edit that text,
  which then saves as plain paragraphs.
- Clipboard data is godraw's own, so shapes don't paste across to tldraw. Use `.tldr` files
  to move drawings between the two.
- Hand-drawn strokes and arrow routing are drawn by this app's own algorithms, so they are
  similar to tldraw's, not identical. The colors and sizes are tldraw's.
- SVG export names its fonts instead of embedding them.
- Not implemented: cropping images, note "clone" handles, video playback, multiplayer.

## Layout

| Path | What it is |
| --- | --- |
| `main.go` | The shared window, menus, file-open events and screenshot entry |
| `internal/workbench` | API pages and the whiteboard's document sidebar and save flow |
| `internal/geo` | Vectors, matrices, paths, hit tests; no dependencies |
| `internal/doc` | Records, fractional indices, and the `.tldr` format |
| `internal/editor` | Camera, selection, tools and gestures, undo, and what each shape draws; no UI dependency, so it is tested without a window |
| `internal/app` | The native UI: canvas painter, panels, keyboard, export |
| `internal/capture` | The displays' pictures, and the permission to take them |
| `internal/snap` | A screenshot's shapes, their pixels, and undo; no window |
| `internal/snapui` | The capture's overlay: region, magnifier, tools, clipboard |
| `internal/assets` | Embedded font and icons |
| `e2e.go` | With `-tags e2e`, lets another process drive the app over MyGo's automation socket |

Committed records are immutable: an edit replaces a record. So undo holds the records
themselves, a snapshot for saving is a copy of the maps, and undoing back to what the file
has leaves the document unedited. Each shape's display list is cached on its record and
reused across moves and zooms.

## Credits

- [Shantell Sans](https://github.com/arrowtype/shantell-sans), the handwriting font (SIL OFL)
- [Lucide](https://lucide.dev), the icons (ISC)

Licenses are in `internal/assets`.
