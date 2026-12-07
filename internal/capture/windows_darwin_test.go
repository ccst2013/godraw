//go:build darwin

package capture

import "testing"

// TestTheWindowServerListsWindows asks the window server itself: the list a
// pointer takes its region from. It skips where there is no desktop to list.
func TestTheWindowServerListsWindows(t *testing.T) {
	windows, err := Windows()
	if err != nil {
		t.Skipf("the window server told nothing: %v", err)
	}
	if len(windows) == 0 {
		t.Skip("no windows on screen")
	}
	for _, w := range windows {
		if w.Bounds.W < 2 || w.Bounds.H < 2 {
			t.Fatalf("window %d has bounds %+v", w.ID, w.Bounds)
		}
	}
}
