# 截屏快捷键崩溃修复

## 现象

Godraw 在 ⌘⇧6 截屏时以 SIGSEGV 退出。12 月 2 日与 12 月 7 日各一次，栈帧相同：`captureScreen` → `snapui.Open` → `capture.Windows` → `integerOf`。

## 原因

截屏整条链路跑在 goroutine 里：

1. `go captureScreen()` 把 AppKit 工作移出主线程。
2. `snapui.Open` 在主线程之外调用 `mygo.NewWindow` 并显示窗口。
3. 截屏失败时的 `mygo.Dialog` 同样不在主线程。
4. 窗口列表的 NSString 键由 `stringWithUTF8String:` 创建，属于自动释放对象；读取线程没有自动释放池。

MyGo 的 `GlobalShortcut.Register` 本就在主线程回调，`NewWindow` 也要求主线程。上面第 1 步是多余的线程切换。

## 修复

- `main.go`：`captureWith` 只在后台跑 `capture.Grab`（外部子进程），结果经 `runOnMain` 回到窗口线程再展示。`runOnMain` 复用 `workbench.App.Update`，可从任意 goroutine 调用。
- `main.go`：`capturing` 从按下快捷键一直持有到叠加层关闭。期间再按快捷键静默忽略。
- `main.go`：抓取失败时，权限对话框关闭后才释放，对话框期间同样不可再抓取。
- `internal/snapui/session.go`：移除 `Start`；`Open` 注明须在窗口线程调用。
- `internal/snapui/session.go`：`OnClose` 在会话关闭时通知一次，用于释放上面的互斥。
- `internal/capture/windows_darwin.go`：窗口键改用 `alloc` + `initWithUTF8String:` 持有，进程内不释放；枚举包进 `NSAutoreleasePool`；Foundation 未加载时返回错误而不是继续。

## 测试

- `main_test.go`：抓取不得在窗口线程之外展示；失败提示也必须经窗口线程。
- `internal/capture/windows_darwin_test.go`：窗口列表连续读取三轮，覆盖重复调用。
- 全量 `go test ./...`、`-race`、`CGO_ENABLED=0 go test ./...`、`go tool mygo vet .` 通过。

## 仍需人工确认

自动化无法按键。请连按 ⌘⇧6：叠加层未关闭前，后续按键应无任何反应；关闭后再按应重新截屏。再试拒绝权限时的对话框，关闭前不可再抓。关闭全部窗口时不响应，这是已知取舍。