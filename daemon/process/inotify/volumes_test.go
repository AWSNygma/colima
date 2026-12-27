package inotify

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abiosoft/colima/environment"
	"github.com/sirupsen/logrus"
)

type brokenStreamGuest struct{ environment.GuestActions }

func (b brokenStreamGuest) WithContext(context.Context) environment.GuestActions { return b }
func (brokenStreamGuest) RunWith(io.Reader, io.Writer, ...string) error {
	return errors.New("stream failed")
}

func Test_watchDockerEvents_fallsBackToPolling(t *testing.T) {
	log := logrus.New()
	log.SetOutput(io.Discard)
	f := &inotifyProcess{log: logrus.NewEntry(log), guest: brokenStreamGuest{}}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := make(chan struct{}, 1)
	var streaming atomic.Bool
	go f.watchDockerEvents(ctx, changes, &streaming)

	select {
	case <-changes:
	case <-time.After(2 * time.Second):
		t.Fatal("volumes must be refreshed when the stream fails")
	}
	if streaming.Load() {
		t.Error("a failed stream must not be reported as active")
	}
}
