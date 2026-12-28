package main

import (
	"context"
	"time"

	"github.com/ovander/backendkit/ctxutil"
	"github.com/sirupsen/logrus"
)

// autoDraftInterval is how often the coming weeks are checked for missing shifts.
const autoDraftInterval = 24 * time.Hour

// startAutoDrafts runs generate now and then once a day. The returned function
// cancels a run in progress and waits for it, so the database can be closed.
func startAutoDrafts(generate func(context.Context, time.Time) (int, error), log *logrus.Entry) (stop func()) {
	ctx, cancel := context.WithCancel(ctxutil.WithLogger(context.Background(), log))
	run := func() {
		// Without this a panic would take the API down, again at each restart.
		defer func() {
			if r := recover(); r != nil {
				log.WithField("panic", r).Error("automatic drafts: panicked")
			}
		}()
		n, err := generate(ctx, time.Now())
		if ctx.Err() != nil {
			return // shutting down: the next start checks the weeks again
		}
		if err != nil {
			log.WithError(err).WithField("shifts_created", n).Error("automatic drafts: incomplete, next try in 24 hours")
			return
		}
		log.WithField("shifts_created", n).Info("automatic drafts: coming weeks checked")
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(autoDraftInterval)
		defer t.Stop()
		for {
			run()
			select {
			case <-t.C:
			case <-ctx.Done():
				return
			}
		}
	}()
	return func() { cancel(); <-done }
}
