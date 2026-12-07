package main

import (
	"errors"
	"testing"
	"time"

	"godraw/internal/capture"
)

// captureTest replaces the window thread with a queue the test drains itself,
// so it can see what ran there and in which order.
func captureTest(t *testing.T) chan func() {
	t.Helper()
	original := runOnMain
	t.Cleanup(func() { runOnMain = original })
	queued := make(chan func(), 1)
	runOnMain = func(fn func()) { queued <- fn }
	return queued
}

func waitFor(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not happen", what)
	}
}

func TestCaptureGrabRunsOffTheWindowThread(t *testing.T) {
	queued := captureTest(t)
	grabbed := make(chan struct{})
	presented := make(chan []capture.Shot, 1)
	failed := make(chan error, 1)

	captureWith(
		func() ([]capture.Shot, error) {
			close(grabbed)
			return []capture.Shot{{}}, nil
		},
		func(shots []capture.Shot) { presented <- shots },
		func(err error) { failed <- err },
	)
	waitFor(t, "the grab", grabbed)

	// The worker cannot build the overlay itself: it only queues the work.
	select {
	case <-presented:
		t.Fatal("the capture was presented on the worker")
	default:
	}
	select {
	case fn := <-queued:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("the capture was never queued on the window thread")
	}
	select {
	case shots := <-presented:
		if len(shots) != 1 {
			t.Fatalf("presented %d shots", len(shots))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the capture was not presented")
	}
	select {
	case err := <-failed:
		t.Fatalf("reported %v", err)
	default:
	}
}

func TestCaptureReportsOnTheWindowThread(t *testing.T) {
	queued := captureTest(t)
	want := errors.New("no permission")
	reported := make(chan error, 1)

	captureWith(
		func() ([]capture.Shot, error) { return nil, want },
		func([]capture.Shot) { t.Error("presented a failed grab") },
		func(err error) { reported <- err },
	)
	select {
	case <-reported:
		t.Fatal("reported the failure on the worker")
	case <-time.After(100 * time.Millisecond):
	}
	select {
	case fn := <-queued:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("the failure was never queued on the window thread")
	}
	select {
	case err := <-reported:
		if !errors.Is(err, want) {
			t.Fatalf("reported %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the failure was not reported")
	}
}
