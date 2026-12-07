//go:build !darwin

package snapui

import "github.com/egoist/mygo"

// raiseAboveMenuBar leaves the window where the system puts it: only macOS
// keeps a level above its menu bar that a screenshot's overlay has to take.
func raiseAboveMenuBar(*mygo.Window) {}
