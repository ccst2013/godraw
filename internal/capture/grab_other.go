//go:build !darwin

package capture

import "context"

// grab takes no picture where the platform has no way to yet.
func grab() ([]Shot, error) { return nil, ErrUnsupported }

// Allowed reports whether the app may capture the screen: on the platforms
// that keep no such permission for apps, it may.
func Allowed() bool { return true }

// Request asks for the permission to capture the screen, which these
// platforms don't have.
func Request() bool { return false }

// Guide opens the settings where the permission is given, which these
// platforms don't have.
func Guide(context.Context) error { return ErrUnsupported }
