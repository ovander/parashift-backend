package main

import (
	"context"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
)

// A panicking run must not take the process down, and stop must cancel the run
// in progress and wait for it, without logging an error that promises a retry.
func TestStartAutoDrafts(t *testing.T) {
	log := logrus.NewEntry(logrus.New())

	startAutoDrafts(func(context.Context, time.Time) (int, error) { panic("boom") }, log)()

	logger, logs := logtest.NewNullLogger()
	started, finished := make(chan struct{}), false
	stop := startAutoDrafts(func(ctx context.Context, _ time.Time) (int, error) {
		close(started)
		<-ctx.Done()
		finished = true
		return 0, ctx.Err()
	}, logrus.NewEntry(logger))
	<-started
	stop()
	if !finished {
		t.Fatal("stop returned before the run ended")
	}
	if e := logs.LastEntry(); e != nil {
		t.Fatalf("a run cut short by the shutdown logged %q", e.Message)
	}
}
