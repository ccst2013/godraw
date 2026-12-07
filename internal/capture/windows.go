package capture

import "godraw/internal/geo"

// Window is a window on the screen, as the window server lists it: where it
// is, and whose it is.
type Window struct {
	// ID is the window's number: the one screencapture's -l takes.
	ID int64
	// Bounds is where the window is in the screen, in DIPs, without its
	// shadow: the frame a screenshot of the window is taken of.
	Bounds geo.Box
	// App is the name of the application whose window it is, empty when the
	// system keeps it back.
	App string
}
