// Package workbench is the native UI of the API workbench: projects, their
// folders and requests, environments, scenarios and the local mock server, in
// MyGo's native UI.
//
// The App holds the window's state; View rebuilds the interface from it every
// frame. Slow work — HTTP, files, saving — runs on the app's own goroutines
// and comes back through Update.
package workbench

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
	"godraw/internal/apifox/commandimport"
)

// Pages of the workbench sidebar, and the whiteboard mode that replaces it.
const (
	PageProjects     = "projects"
	PageAPIs         = "apis"
	PageEnvironments = "environments"
	PageScenarios    = "scenarios"
	PageMock         = "mock"
	// PageBoard is direction one's whiteboard mode: the rail hides and the
	// document column with the drawing takes the window.
	PageBoard = "board"
)

// App is one workbench window's state.
type App struct {
	svc  *apifox.Service
	mock *apifox.MockService
	win  *mygo.Window

	page           string
	toast          string
	toastGen       int
	saveFlashUntil atomic.Int64 // unix nanos the save flash ends at

	// The workspace as it is on disk, and the projects it holds.
	project apifox.Project
	catalog apifox.ProjectCatalog
	loadErr string

	// The projects page.
	search            string
	newOpen           bool
	newName           string
	renameOpen        bool
	renameID          string
	renameName        string
	deleteOpen        bool
	deleteID          string
	dialogErr         string
	projectGrid       ui.GridState
	projectItems      []apifox.ProjectSummary
	projectIndex      int
	projectSelectedID string
	projectQuery      string
	projectMenus      map[string]*ui.Handle
	projectSearch     ui.Handle
	projectNew        ui.Handle
	projectInput      ui.Handle
	projectCancel     ui.Handle
	projectReturn     string
	projectRestore    bool
	projectBusy       bool
	catalogErr        string
	projectErr        string

	// The environments page: the row on screen, the row waiting to be deleted
	// once the confirmation says so, and the name dialog for a new one.
	envDetail    string
	confirmEnvID string
	envOpen      bool
	envRenameID  string
	envName      string
	envErr       string

	// The APIs page: the folder tree, the open requests and their drafts.
	tabs            []*requestTab
	activeTab       int
	folder          string
	treeRow         int
	tree            ui.OutlineState[string]
	treeSearch      string
	editorPercent   float32
	editorSplit     ui.Handle // committed bounds only, never a frame Element or Context
	editorGrip      ui.Handle
	editorDragging  bool
	closeRequest    int              // tab index + 1 chosen for closing, 0 when none
	confirmCloseTab int              // tab index + 1 awaiting a discard confirmation
	treeMenus       map[string]*bool // per-row menu open state, from MyGo
	moveDrag        string           // a drop waits for this frame's rows to be built
	moveTarget      string

	// The folder dialog's parent tree: open, its search and its expansion.
	folderParentOpen     bool
	folderParentQuery    string
	folderParentExpanded map[string]bool
	folderScope          string // creation scope: a folder and its subtree, empty for the project

	// Deleting a request asks first, as the original product does.
	confirmRequestFolder string
	confirmRequestID     string

	// The folder dialogs: create, rename, move and delete.
	folderOpen    bool
	folderID      string
	folderParent  string
	folderName    string
	moveOpen      bool
	moveID        string
	moveParent    string
	confirmFolder string

	// The curl/wget dialog: the command, its parse, and its folder.
	commandOpen    bool
	commandFolder  string
	commandText    string
	commandErr     string
	commandPreview *commandimport.Parsed

	// The scenarios page: the chosen scenario, its steps, the list search, the
	// edit tab, the delete confirmations and the last run. confirmStep is the
	// row awaiting confirmation, -1 when none.
	scenarioIndex   int
	stepIndex       int
	scenarioSearch  string
	scenarioTab     int
	confirmScenario bool
	confirmStep     int
	scenarioResult  *apifox.ScenarioReport
	scenarioRunning bool
	scenarioCancel  context.CancelFunc
	scenarioErr     string

	// The mock page: its routes and the server's status.
	mockConfig apifox.MockConfig
	mockStatus apifox.MockStatus
	mockLoaded bool
	mockRoute  int
	mockPort   string
	mockErr    string
	mockDirty  bool
	// The confirmations ask before deleting a route or an expectation.
	confirmMockRoute  string
	confirmMockExpect int
	mockCopyPending   string
	// The expectation dialog: open, the expectation being edited (empty for a
	// new one), its deep-copied draft, the numeric text fields and validation.
	mockExpectOpen   bool
	mockExpectEditID string
	mockExpectDraft  *apifox.MockExpectation
	mockExpectStatus string
	mockExpectDelay  string
	mockExpectErr    string

	// Saving: the debounced write, its worker, and what the toolbar reports.
	dirty       bool
	saving      bool
	saveErr     string
	savePending bool
	saveTimer   *time.Timer
	saveMu      sync.Mutex

	// Each whiteboard document keeps its editor and undo history. File jobs
	// hand their results back to the window thread before changing this state.
	boardDocs      []*boardDoc
	boardIndex     int
	boardSearch    string
	boardInit      bool
	boardReturn    string
	boardBusy      bool
	boardOpenQueue []string

	// Work posted from other goroutines while no window exists, drained by
	// the next build.
	queued  []func()
	queueMu sync.Mutex
}

// New returns the state of a workbench window. mock may be nil in tests.
func New(svc *apifox.Service, mock *apifox.MockService) *App {
	a := &App{svc: svc, mock: mock, page: PageProjects, editorPercent: 48, confirmStep: -1}
	a.loadProject()
	if mock != nil {
		a.mockConfig = mock.GetConfig()
		a.mockStatus = mock.Status()
		a.mockPort = strconv.Itoa(a.mockConfig.Port)
		a.mockLoaded = true
		a.mockRoute = 0
	}
	return a
}

// Window returns the window the workbench is drawn in, nil before it opens.
func (a *App) Window() *mygo.Window { return a.win }

// SetWindow records the window, which workers use to reach the UI thread.
func (a *App) SetWindow(w *mygo.Window) { a.win = w }

// Update runs fn on the UI thread and draws a frame after it. It is safe from
// any goroutine. Without a window — a headless test — the work waits in a
// queue that the next build drains, so the view's state is only ever touched
// on the thread that builds it.
func (a *App) Update(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	a.queueMu.Lock()
	a.queued = append(a.queued, fn)
	a.queueMu.Unlock()
}

// drain runs the work other goroutines posted, at the top of a build.
func (a *App) drain() {
	a.queueMu.Lock()
	queued := a.queued
	a.queued = nil
	a.queueMu.Unlock()
	for _, fn := range queued {
		fn()
	}
}

// Page returns the page the sidebar shows.
func (a *App) Page() string { return a.page }

// View builds the whole workbench window: the title bar, the activity rail and
// the page it chose.
func (a *App) View(c *ui.Context) {
	a.drain()
	if !a.projectBusy && !a.boardBusy {
		c.OnShortcut(ui.Cmd, ui.KeyS, a.SaveCurrent)
	}
	t := c.Theme()
	ui.Column(c).Fill().Label("工作台根布局").Background(t.Background).Disabled(a.projectBusy || a.boardBusy).Children(func() {
		a.topBar(c)
		ui.Divider(c)
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Label("工作台主体").Children(func() {
			if a.page == PageBoard {
				// Direction one hides the rail: the document column and the
				// drawing take the whole body.
				a.boardPage(c)
			} else {
				a.rail(c)
				ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Label("工作台内容").Children(func() {
					a.pageView(c)
				})
			}
		})
	})
	a.toastOverlay(c)
}

// toastOverlay floats a message under the top bar. It sits outside the layout
// on purpose: a notice must never move the page while it shows. The layer takes
// the pill's box only, so what is beside it still gets its clicks.
func (a *App) toastOverlay(c *ui.Context) {
	if a.toast == "" {
		return
	}
	t := c.Theme()
	w, _ := c.Size()
	tw, _ := c.MeasureText(0, ui.Span{Text: a.toast, Size: 12})
	width := tw + 16 + 8 + 28
	if width > w-24 {
		width = w - 24
	}
	left := (w - width) / 2
	if left < 12 {
		left = 12
	}
	ui.Overlay(c, func() {
		ui.Row(c).Absolute().Top(54).Left(left).Width(width).Height(34).Radius(8).Gap(8).
			Justify(ui.Center).AlignItems(ui.Center).Background(t.Background).
			Border(1, t.Border).Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.18)).
			Label("提示").Children(func() {
			ui.Box(c).Size(16, 16).Radius(8).Background(t.Success).Center().Children(func() {
				ui.Icon(c, iconCheck).Size(10, 10).TextColor(ui.RGB(255, 255, 255))
			})
			ui.Text(c, a.toast).FontSize(12).SingleLine().TextColor(t.Text)
		})
	})
}

// showToast shows a message for a moment; a newer one replaces it early.
func (a *App) showToast(message string) {
	a.toast = message
	a.toastGen++
	gen := a.toastGen
	time.AfterFunc(2400*time.Millisecond, func() {
		a.Update(func() {
			if a.toastGen == gen {
				a.toast = ""
			}
		})
	})
}

// flashSaved turns the save button into a short "已保存" state.
func (a *App) flashSaved() {
	a.saveFlashUntil.Store(time.Now().Add(1200 * time.Millisecond).UnixNano())
	time.AfterFunc(1200*time.Millisecond, func() { a.Update(func() {}) })
	a.showToast("已保存到磁盘")
}

// pageView draws the page the sidebar chose; each page has its own file.
func (a *App) pageView(c *ui.Context) {
	switch a.page {
	case PageAPIs:
		a.apisPage(c)
	case PageEnvironments:
		a.environmentsPage(c)
	case PageScenarios:
		a.scenariosPage(c)
	case PageMock:
		a.mockPage(c)
	default:
		a.projectsPage(c)
	}
}

// placeholder draws a page a later stage fills in.
func placeholder(c *ui.Context, title, detail string) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(8).Children(func() {
		ui.Text(c, title).FontSize(22).Bold()
		ui.Text(c, detail).FontSize(13).TextColor(t.TextMuted)
	})
}
