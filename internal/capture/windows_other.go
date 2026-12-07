//go:build !darwin

package capture

// Windows lists the windows on the screen, which these platforms do not tell
// yet: a capture falls back to drawing its region by hand.
func Windows() ([]Window, error) { return nil, ErrUnsupported }
