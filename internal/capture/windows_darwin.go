//go:build darwin

package capture

import (
	"errors"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"godraw/internal/geo"
)

// The window server's list, and the option bits that keep it to what shows:
// the windows off screen, which could only be captured blind, are left out.
const (
	optionOnScreenOnly     = 1 << 0
	optionExcludeDeskItems = 1 << 4
)

var (
	windowsOnce sync.Once
	windowsErr  error

	windowList func(option, relativeTo uint32) objc.ID
	cfRelease  func(obj objc.ID)

	selCount         objc.SEL
	selObjectAtIndex objc.SEL
	selObjectForKey  objc.SEL
	selIntegerValue  objc.SEL
	selDoubleValue   objc.SEL
	selUTF8String    objc.SEL
	selLengthOfBytes objc.SEL
	selAlloc         objc.SEL
	selInit          objc.SEL
	selInitWithUTF8  objc.SEL
	selDrain         objc.SEL
	poolClass        objc.ID

	// The keys of the list's dictionaries, made once: they are the same
	// few for as long as the app runs.
	keyBounds, keyLayer, keyAlpha, keyNumber, keyOwner objc.ID
	keyX, keyY, keyWidth, keyHeight                    objc.ID
)

// Windows lists the windows on the screen, the frontmost first: what a
// pointer over them takes. It is the window server's own list, so a window
// is found where it is, not where its picture seems to be.
func Windows() ([]Window, error) {
	windowsOnce.Do(loadWindows)
	if windowsErr != nil {
		return nil, windowsErr
	}
	var out []Window
	var listErr error
	// The window server hands back Foundation dictionaries and numbers:
	// they are drained here, on the thread that read them.
	withPool(func() {
		list := windowList(optionOnScreenOnly|optionExcludeDeskItems, 0)
		if list == 0 {
			listErr = errors.New("capture: the window server listed no windows")
			return
		}
		defer cfRelease(list)
		n := int(objc.Send[uint](list, selCount))
		out = make([]Window, 0, n)
		for i := 0; i < n; i++ {
			w := objc.Send[objc.ID](list, selObjectAtIndex, uintptr(i))
			if w == 0 {
				continue
			}
			// Every layer is listed: the menu bar, the Dock, a screenshot's
			// own overlay. An app's window is the only one worth taking.
			if integerOf(w, keyLayer) != 0 || doubleOf(w, keyAlpha) < 0.05 {
				continue
			}
			b := objc.Send[objc.ID](w, selObjectForKey, uintptr(keyBounds))
			if b == 0 {
				continue
			}
			x, y := doubleOf(b, keyX), doubleOf(b, keyY)
			width, height := doubleOf(b, keyWidth), doubleOf(b, keyHeight)
			if width < 2 || height < 2 {
				continue
			}
			out = append(out, Window{
				ID:     integerOf(w, keyNumber),
				Bounds: geo.Box{X: x, Y: y, W: width, H: height},
				App:    stringOf(objc.Send[objc.ID](w, selObjectForKey, uintptr(keyOwner))),
			})
		}
	})
	if listErr != nil {
		return nil, listErr
	}
	return out, nil
}

// loadWindows finds the window server's list and its dictionaries' names.
func loadWindows() {
	cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		windowsErr = err
		return
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		windowsErr = err
		return
	}
	if _, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
		windowsErr = err
		return
	}
	purego.RegisterLibFunc(&windowList, cg, "CGWindowListCopyWindowInfo")
	purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
	selCount = objc.RegisterName("count")
	selObjectAtIndex = objc.RegisterName("objectAtIndex:")
	selObjectForKey = objc.RegisterName("objectForKey:")
	selIntegerValue = objc.RegisterName("integerValue")
	selDoubleValue = objc.RegisterName("doubleValue")
	selUTF8String = objc.RegisterName("UTF8String")
	selLengthOfBytes = objc.RegisterName("lengthOfBytesUsingEncoding:")
	selAlloc = objc.RegisterName("alloc")
	selInit = objc.RegisterName("init")
	selInitWithUTF8 = objc.RegisterName("initWithUTF8String:")
	selDrain = objc.RegisterName("drain")
	poolClass = objc.ID(objc.GetClass("NSAutoreleasePool"))
	keyBounds = nsString("kCGWindowBounds")
	keyLayer = nsString("kCGWindowLayer")
	keyAlpha = nsString("kCGWindowAlpha")
	keyNumber = nsString("kCGWindowNumber")
	keyOwner = nsString("kCGWindowOwnerName")
	keyX = nsString("X")
	keyY = nsString("Y")
	keyWidth = nsString("Width")
	keyHeight = nsString("Height")
	if poolClass == 0 || keyLayer == 0 {
		windowsErr = errors.New("capture: Foundation is not loaded")
	}
}

// nsString returns an NSString the app keeps for its whole run: the
// dictionaries' keys are the same few every time. It is owned, not
// autoreleased, so a pool drains without taking the keys with it.
func nsString(s string) objc.ID {
	if s == "" {
		return 0
	}
	cls := objc.ID(objc.GetClass("NSString"))
	if cls == 0 {
		return 0
	}
	b := append([]byte(s), 0)
	str := objc.Send[objc.ID](cls, selAlloc)
	str = objc.Send[objc.ID](str, selInitWithUTF8, uintptr(unsafe.Pointer(&b[0])))
	runtime.KeepAlive(b)
	return str
}

// withPool runs fn inside an autorelease pool: the window server's
// dictionaries and numbers are Foundation objects, and a thread with no pool
// of its own cannot drain them.
func withPool(fn func()) {
	if poolClass == 0 {
		fn()
		return
	}
	pool := objc.Send[objc.ID](poolClass, selAlloc)
	pool = objc.Send[objc.ID](pool, selInit)
	if pool == 0 {
		fn()
		return
	}
	defer objc.Send[objc.ID](pool, selDrain)
	fn()
}

// integerOf returns a number of a dictionary.
func integerOf(dict objc.ID, key objc.ID) int64 {
	if v := objc.Send[objc.ID](dict, selObjectForKey, uintptr(key)); v != 0 {
		return objc.Send[int64](v, selIntegerValue)
	}
	return 0
}

// doubleOf returns a real number of a dictionary.
func doubleOf(dict objc.ID, key objc.ID) float64 {
	if v := objc.Send[objc.ID](dict, selObjectForKey, uintptr(key)); v != 0 {
		return objc.Send[float64](v, selDoubleValue)
	}
	return 0
}

// stringOf copies a string of a dictionary into Go, up to a name's length.
func stringOf(id objc.ID) string {
	if id == 0 {
		return ""
	}
	// NSUTF8StringEncoding.
	n := int(objc.Send[int64](id, selLengthOfBytes, uintptr(4)))
	if n <= 0 || n > 256 {
		return ""
	}
	p := objc.Send[uintptr](id, selUTF8String)
	if p == 0 {
		return ""
	}
	return string(unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), n))
}
