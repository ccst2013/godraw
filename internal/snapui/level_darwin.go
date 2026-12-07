//go:build darwin

package snapui

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
)

// nsStatusWindowLevel is the level of the menu bar itself. A window at it
// draws over the menu bar and the Dock, which a panel's own level is below.
const nsStatusWindowLevel = 25

var (
	levelOnce sync.Once
	msgSend   uintptr
	setLevel  objc.SEL
)

// raiseAboveMenuBar puts an overlay's window above the menu bar and the Dock.
//
// A panel draws above other apps' windows but under the menu bar, and a
// screenshot's overlay has to cover the strip the menu bar takes, or the
// region's top would show it instead of the dimming. The one Objective-C call
// it takes is here, and nothing else depends on it: when the runtime is
// missing, the window stays where mygo put it and the menu bar shows over it.
func raiseAboveMenuBar(w *mygo.Window) {
	if w == nil {
		return
	}
	levelOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		addr, err := purego.Dlsym(lib, "objc_msgSend")
		if err != nil {
			return
		}
		msgSend = addr
		setLevel = objc.RegisterName("setLevel:")
	})
	if msgSend == 0 {
		return
	}
	mygo.RunOnMain(func() {
		handle := w.NativeHandle()
		if handle == 0 {
			return
		}
		purego.SyscallN(msgSend, handle, uintptr(setLevel), nsStatusWindowLevel)
	})
}
