// godraw is a local whiteboard in the manner of tldraw, drawn with MyGo's
// native UI. It reads and writes tldraw's .tldr files. One window holds both
// the whiteboard and the API workbench, as direction one approved
// (docs/design/whiteboard-embed/direction-approved.md).
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
	"godraw/internal/app"
	"godraw/internal/capture"
	"godraw/internal/snapui"
	"godraw/internal/workbench"
)

// unified is the one window's workbench, which holds the whiteboard too.
var unified *workbench.App

// boardAct resolves the drawing on the UI thread when the command runs.
func boardAct(fn func(a *app.App)) {
	if wb := unified; wb != nil {
		wb.Update(func() {
			if a := wb.BoardApp(); a != nil {
				fn(a)
			}
		})
	}
}

// menu is the app menu; its File and View items route by the window's mode.
func menu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "File", Submenu: []*mygo.MenuItem{
			{Label: "New Drawing", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) {
				if wb := unified; wb != nil {
					wb.Update(wb.BoardNew)
				}
			}},
			{Label: "Open…", Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) {
				if wb := unified; wb != nil {
					wb.Update(wb.BoardOpenDialog)
				}
			}},
			mygo.Separator(),
			{Role: mygo.RoleClose},
			{Label: "Save", Accelerator: "CmdOrCtrl+S", Click: func(*mygo.MenuItem, *mygo.Window) {
				if wb := unified; wb != nil {
					wb.Update(wb.SaveCurrent)
				}
			}},
			{Label: "Save Drawing As…", Accelerator: "CmdOrCtrl+Shift+S", Click: func(*mygo.MenuItem, *mygo.Window) {
				if wb := unified; wb != nil {
					wb.Update(wb.BoardSaveAsDialog)
				}
			}},
			mygo.Separator(),
			{Label: "API Workbench…", Accelerator: "CmdOrCtrl+Shift+A", Click: func(*mygo.MenuItem, *mygo.Window) {
				if wb := unified; wb != nil {
					wb.Update(wb.EnterAPI)
				}
			}},
			mygo.Separator(),
			{Label: "Insert Image…", Accelerator: "CmdOrCtrl+U", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { a.InsertImageFromDialog() })
			}},
			{Label: "Capture Screen…", Click: func(*mygo.MenuItem, *mygo.Window) { captureScreen() }},
			{Label: "Export as PNG…", Accelerator: "CmdOrCtrl+Shift+E", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { a.ExportPNG() })
			}},
			{Label: "Export as SVG…", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { a.ExportSVG() })
			}},
			{Label: "Copy as PNG", Accelerator: "CmdOrCtrl+Shift+C", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { a.CopyPNG() })
			}},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "View", Submenu: []*mygo.MenuItem{
			{Label: "Zoom In", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { a.Editor().ZoomIn() })
			}},
			{Label: "Zoom Out", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { a.Editor().ZoomOut() })
			}},
			{Label: "Zoom to 100%", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { a.Editor().ResetZoom() })
			}},
			{Label: "Zoom to Fit", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { a.Editor().ZoomToFit() })
			}},
			{Label: "Zoom to Selection", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { a.Editor().ZoomToSelection() })
			}},
			mygo.Separator(),
			{Label: "Toggle Grid", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { e := a.Editor(); e.Grid = !e.Grid })
			}},
			{Label: "Toggle Focus Mode", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { e := a.Editor(); e.FocusMode = !e.FocusMode })
			}},
			{Label: "Toggle Dark Mode", Click: func(*mygo.MenuItem, *mygo.Window) {
				boardAct(func(a *app.App) { a.ToggleDark() })
			}},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	})
}

// openUnified opens the one window: the whiteboard by default, the API
// workbench with --workbench. It runs on the main thread, as NewWindow must.
func openUnified(startInAPI bool) {
	if unified != nil {
		return
	}
	svc, err := apifox.NewService()
	if err != nil {
		log.Printf("workbench: %v", err)
		return
	}
	mock, err := apifox.NewMockService(filepath.Join(filepath.Dir(svc.StoragePath()), "mock.json"))
	if err != nil {
		log.Printf("workbench: %v", err)
		return
	}
	wb := workbench.New(svc, mock)
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "godraw",
		Width:     1440,
		Height:    900,
		MinWidth:  1024,
		MinHeight: 680,
		StateKey:  "unified",
		Content:   ui.View(wb.View),
	})
	wb.SetWindow(win)
	unified = wb
	if !startInAPI {
		wb.EnterBoard()
	}
	win.OnFileDrop(func(e *mygo.FileDropEvent) {
		var drawings, images []string
		for _, path := range e.Paths {
			if isDrawing(path) {
				drawings = append(drawings, path)
			} else {
				images = append(images, path)
			}
		}
		x, y := float64(e.X), float64(e.Y)
		wb.Update(func() {
			if len(drawings) != 0 {
				wb.BoardOpenPaths(drawings)
				if len(images) != 0 {
					wb.Toast("画稿正在打开，请将图片单独拖入画布")
				}
			} else if len(images) != 0 {
				if wb.Page() == workbench.PageBoard {
					wb.DropBoardImages(images, x, y)
				} else {
					wb.Toast("请切换到白板模式插入图片")
				}
			}
		})
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		// MyGo calls this on the window thread, also when quitting the app.
		if err := wb.FlushForClose(); err != nil {
			e.PreventDefault()
			log.Printf("godraw: not closing: %v", err)
			wb.Update(func() { wb.Toast("窗口未关闭：" + err.Error()) })
		}
	})
	win.OnClosed(func() {
		unified = nil
		_ = mock.Stop()
	})
}

// wantsWorkbench reports whether the command line asks for the API workbench.
func wantsWorkbench() bool {
	for _, a := range os.Args[1:] {
		if a == "--workbench" {
			return true
		}
	}
	return false
}

// captureShortcut takes a screenshot from anywhere, ⌘⇧6: the digits the
// system's own screenshots take are its, and ⌘⇧A is the workbench's.
const captureShortcut = "CmdOrCtrl+Shift+6"

// capturing spans one capture: from the shortcut until its overlays close, or
// until a failure's dialog closes. A press meanwhile is ignored, silently.
var capturing atomic.Bool

// runOnMain runs fn on the window thread, where AppKit work belongs. Tests
// replace it to follow the order of the work.
var runOnMain = func(fn func()) {
	if wb := unified; wb != nil {
		wb.Update(fn)
	}
	// Without a window there is nowhere to draw a capture over.
}

// captureWith grabs on a worker, where the screenshot subprocess belongs, and
// presents on the window thread: a grab takes a moment, and the window stays
// live while it does.
func captureWith(grab func() ([]capture.Shot, error), present func([]capture.Shot), report func(error)) {
	go func() {
		shots, err := grab()
		runOnMain(func() {
			if err != nil {
				report(err)
				return
			}
			present(shots)
		})
	}()
}

// captureScreen takes a screenshot: the displays' pictures freeze, and the
// region the user draws over them goes to the clipboard. One capture runs at a
// time: a press while it is unfinished does nothing.
func captureScreen() {
	if !capturing.CompareAndSwap(false, true) {
		return
	}
	captureWith(capture.Grab,
		func(shots []capture.Shot) {
			session := snapui.Open(shots)
			if len(session.Overlays()) == 0 {
				capturing.Store(false)
				return
			}
			// The capture is unfinished until its overlays close.
			session.OnClose(func() { capturing.Store(false) })
		},
		func(err error) {
			// The dialog is modal: while it is up, the capture is unfinished.
			reportCapture(err)
			capturing.Store(false)
		})
}

// reportCapture tells why a capture didn't start: the permission macOS keeps
// for one, with a way to give it, or what the system said.
func reportCapture(err error) {
	if errors.Is(err, capture.ErrDenied) {
		res, _ := mygo.Dialog.Message(mygo.MessageOptions{
			Type:         mygo.MessageWarning,
			Title:        "需要屏幕录制权限",
			Message:      "godraw 需要「屏幕录制」权限才能截屏。",
			Detail:       "在「系统设置 → 隐私与安全性 → 屏幕录制」里允许 godraw，然后重新打开 godraw：macOS 只在应用重新启动后生效。",
			Buttons:      []string{"打开系统设置", "稍后"},
			CancelButton: 1,
		})
		if res.Button == 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			_ = capture.Guide(ctx)
		}
		return
	}
	if errors.Is(err, capture.ErrUnsupported) {
		mygo.Dialog.Error("截屏", "这个平台还不支持截屏。")
		return
	}
	mygo.Dialog.Error("截屏失败", err.Error())
}

// wantsCapture reports whether the command line asks for a screenshot now.
func wantsCapture() bool {
	for _, a := range os.Args[1:] {
		if a == "--capture" {
			return true
		}
	}
	return false
}

// fileArgs returns the drawings named on the command line. MyGo opens them
// itself in apps the mygo CLI built; this covers go run and go build too, and
// a file asked for twice just brings its document forward.
func fileArgs() []string {
	var files []string
	for _, a := range os.Args[1:] {
		if !isDrawing(a) {
			continue
		}
		if info, err := os.Stat(a); err != nil || !info.Mode().IsRegular() {
			log.Printf("godraw: can't open %s", a)
			continue
		}
		files = append(files, a)
	}
	return files
}

// isDrawing reports whether a path names a drawing.
func isDrawing(path string) bool { return strings.EqualFold(filepath.Ext(path), ".tldr") }

func main() {
	files := fileArgs()
	workbenchAtStartup := wantsWorkbench()
	captureAtStartup := wantsCapture()
	ready := false
	mygo.App.OnOpenFile(func(path string) {
		if !isDrawing(path) {
			return
		}
		if !ready {
			files = append(files, path)
			return
		}
		openUnified(workbenchAtStartup)
		if wb := unified; wb != nil {
			wb.Window().Show()
			wb.Window().Focus()
			wb.Update(func() { wb.BoardOpenPaths([]string{path}) })
		}
	})
	mygo.App.OnActivate(func(visible bool) {
		if ready && !visible {
			openUnified(workbenchAtStartup)
		}
	})
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(menu())
		// ⌘⇧6 takes a screenshot from any app, as before.
		if err := mygo.GlobalShortcut.Register(captureShortcut, func() { captureScreen() }); err != nil {
			log.Printf("godraw: the capture shortcut: %v", err)
		}
		ready = true
		openUnified(workbenchAtStartup)
		if wb := unified; wb != nil {
			wb.BoardOpenPaths(files)
		}
		files = nil
		if captureAtStartup {
			captureScreen()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
