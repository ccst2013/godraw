//go:build darwin

package capture

import (
	"testing"

	"godraw/internal/geo"
)

func TestCaptureArgs(t *testing.T) {
	got := captureArgs(geo.Box{X: 10, Y: 20, W: 800, H: 600}, "/tmp/shot.png")
	want := []string{"-x", "-t", "png", "-R", "10,20,800,600", "/tmp/shot.png"}
	if len(got) != len(want) {
		t.Fatalf("arguments %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("arguments %q, want %q", got, want)
		}
	}
	// A display off the main one keeps its place in the screen.
	got = captureArgs(geo.Box{X: -1440, Y: -120, W: 1440, H: 900}, "/tmp/shot.png")
	if got[4] != "-1440,-120,1440,900" {
		t.Fatalf("a display to the left took %q", got[4])
	}
}
