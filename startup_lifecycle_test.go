package main

import (
	"errors"
	"testing"
)

func TestStartupLifecycleQuitBeforeSelectionPreventsInitialization(t *testing.T) {
	lifecycle := newStartupLifecycle()
	<-lifecycle.stop()
	if err := lifecycle.begin(); !errors.Is(err, errStartupCanceled) {
		t.Fatalf("initialization after quit = %v", err)
	}
}

func TestStartupLifecycleQuitWaitsForResourceCleanup(t *testing.T) {
	lifecycle := newStartupLifecycle()
	if err := lifecycle.begin(); err != nil {
		t.Fatal(err)
	}
	finished := lifecycle.stop()
	select {
	case <-finished:
		t.Fatal("quit completed before initialization and cleanup finished")
	default:
	}
	lifecycle.finish()
	<-finished
	lifecycle.finish() // An error or a repeated shutdown must not panic.
}
