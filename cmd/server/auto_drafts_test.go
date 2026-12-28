package main

import (
	"context"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
)

// A panicking run must not take the process down, and stop must cancel the run
// in progress and wait for it.
func TestStartAutoDrafts(t *testing.T) {
	log := logrus.NewEntry(logrus.New())

	startAutoDrafts(func(context.Context, time.Time) (int, error) { panic("boom") }, log)()

	started, finished := make(chan struct{}), false
	stop := startAutoDrafts(func(ctx context.Context, _ time.Time) (int, error) {
		close(started)
		<-ctx.Done()
		finished = true
		return 0, ctx.Err()
	}, log)
	<-started
	stop()
	if !finished {
		t.Fatal("stop returned before the run ended")
	}
}
