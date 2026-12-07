//go:build darwin

package capture

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"

	"godraw/internal/geo"
)

// screencapturePath is the system's own screenshot tool. It captures what the
// displays show at their device pixels, and it is the one part of macOS that
// keeps doing so as the frameworks change. The app asks it rather than the
// framework because a capture is one picture and one process, and no cgo.
const screencapturePath = "/usr/sbin/screencapture"

// grab captures each display, one picture each.
func grab() ([]Shot, error) {
	if !Allowed() {
		return nil, ErrDenied
	}
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		return nil, fmt.Errorf("capture: the system reports no display")
	}
	dir, err := os.MkdirTemp("", "godraw-shot")
	if err != nil {
		return nil, fmt.Errorf("capture: %w", err)
	}
	defer os.RemoveAll(dir)
	shots := make([]Shot, 0, len(displays))
	var firstErr error
	for i, d := range displays {
		shot, err := grabDisplay(d, filepath.Join(dir, "display-"+strconv.Itoa(i)+".png"))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		shots = append(shots, shot)
	}
	if len(shots) == 0 {
		return nil, firstErr
	}
	return shots, nil
}

// grabDisplay captures one display into path, and reads the picture back.
func grabDisplay(d mygo.Display, path string) (Shot, error) {
	bounds := geo.Box{
		X: float64(d.Bounds.X), Y: float64(d.Bounds.Y),
		W: float64(d.Bounds.Width), H: float64(d.Bounds.Height),
	}
	cmd := exec.Command(screencapturePath, captureArgs(bounds, path)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return Shot{}, fmt.Errorf("capture: %s: %v: %s", d.Label, err, bytes.TrimSpace(stderr.Bytes()))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Shot{}, fmt.Errorf("capture: %w", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return Shot{}, fmt.Errorf("capture: %s: %w", d.Label, err)
	}
	scale := d.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	scale = fitScale(img.Bounds().Dx(), bounds.W, scale)
	return newShot(d.ID, bounds, scale, img), nil
}

// captureArgs returns screencapture's arguments for a box of the screen, in
// DIPs, written to path. -x keeps it quiet: no shutter sound, and no window
// shadow to grow the picture past the box.
func captureArgs(b geo.Box, path string) []string {
	x := int(math.Round(b.X))
	y := int(math.Round(b.Y))
	w := int(math.Round(b.W))
	h := int(math.Round(b.H))
	region := fmt.Sprintf("%d,%d,%d,%d", x, y, w, h)
	return []string{"-x", "-t", "png", "-R", region, path}
}

// Allowed reports whether the system lets the app capture the screen. The
// system keeps the answer for each app, and a change of it shows at the next
// launch.
func Allowed() bool {
	st, err := permissionflow.Check(permissionflow.ScreenRecording)
	if err != nil {
		// The system has no such permission, or can't tell: let the
		// capture itself answer.
		return true
	}
	return st == permissionflow.Granted
}

// Request asks the system for the permission to capture the screen, which
// shows its own prompt the first time. macOS reports the new answer at the
// app's next launch, which is what the caller tells the user.
func Request() bool {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := permissionflow.Request(ctx, permissionflow.ScreenRecording)
	return err == nil && st == permissionflow.Granted
}

// Guide opens the system's settings where the user gives the permission, and
// waits for them to do it.
func Guide(ctx context.Context) error {
	_, err := permissionflow.Guide(ctx, permissionflow.ScreenRecording, permissionflow.GuideOptions{})
	return err
}
