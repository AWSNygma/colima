package inotify

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abiosoft/colima/environment"
	"github.com/abiosoft/colima/environment/container/docker"
	"github.com/sirupsen/logrus"
)

// fakeGuest has a single container with dir as its volume.
type fakeGuest struct {
	environment.GuestActions
	ctx context.Context
	dir string
	*guestState
}

type guestState struct {
	sync.Mutex
	synced map[string]int
	syncs  int
}

func (f fakeGuest) WithContext(ctx context.Context) environment.GuestActions {
	f.ctx = ctx
	return f
}

func (f fakeGuest) RunOutput(...string) (string, error) { return "container", nil }

func (f fakeGuest) RunWith(_ io.Reader, w io.Writer, args ...string) error {
	if args[1] == "events" {
		<-f.ctx.Done()
		return f.ctx.Err()
	}
	_, err := fmt.Fprintf(w, `[{"Mounts":[{"Source":%q}]}]`, f.dir)
	return err
}

func (f fakeGuest) RunQuiet(args ...string) error {
	time.Sleep(100 * time.Millisecond) // latency of a command in the VM
	f.Lock()
	defer f.Unlock()
	f.syncs++
	for i := len(syncEventCmd()); i < len(args); i += 2 {
		f.synced[args[i+1]]++
	}
	return nil
}

func Test_handleEvents(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const count = 300
	write := func(content string) {
		for i := range count {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(i)), []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	write("a")
	time.Sleep(time.Second)

	log := logrus.New()
	log.SetOutput(io.Discard)
	state := &guestState{synced: map[string]int{}}
	f := &inotifyProcess{
		log:     logrus.NewEntry(log),
		runtime: docker.Name,
		vmVols:  []string{filepath.Dir(dir)},
		guest:   fakeGuest{dir: dir, guestState: state},
	}

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- f.handleEvents(ctx, readyWatcher{dirWatcher: &defaultWatcher{log: f.log}, ready: ready})
	}()

	select {
	case <-ready:
	case <-time.After(volumesInterval * 2):
		t.Fatal("volumes not watched")
	}
	time.Sleep(500 * time.Millisecond)
	write("bb")

	total := func() int {
		state.Lock()
		defer state.Unlock()
		return len(state.synced)
	}
	for deadline := time.Now().Add(10 * time.Second); total() < count && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
	}
	if got := total(); got != count {
		t.Errorf("synced %d files, want %d", got, count)
	}
	state.Lock()
	if state.syncs > count/10 {
		t.Errorf("%d commands used to sync %d files", state.syncs, count)
	}
	state.Unlock()

	// must not panic nor block with events in flight
	write("ccc")
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("handler did not terminate")
	}
}

type readyWatcher struct {
	dirWatcher
	ready chan struct{}
}

func (r readyWatcher) Watch(ctx context.Context, dirs []string, c chan<- modEvent) error {
	defer close(r.ready)
	return r.dirWatcher.Watch(ctx, dirs, c)
}

func Test_modEvent(t *testing.T) {
	for mode, want := range map[fs.FileMode]string{
		0o644:                 "644",
		0o755 | fs.ModeSetuid: "4755",
		0o770 | fs.ModeSetgid: "2770",
		0o777 | fs.ModeSticky: "1777",
	} {
		if got := (modEvent{FileMode: mode}).Mode(); got != want {
			t.Errorf("Mode(%v) = %s, want %s", mode, got, want)
		}
	}

	now := time.Now()
	ev := modEvent{modTime: now, size: 1}
	if !ev.sameContent(modEvent{modTime: now, size: 1, FileMode: 0o600}) {
		t.Error("a mode change must not be regarded as a content change")
	}
	if ev.sameContent(modEvent{modTime: now.Add(1), size: 1}) {
		t.Error("a newer modification time must be regarded as a content change")
	}
}

func Test_batchEvents(t *testing.T) {
	var events []modEvent
	for range 100 {
		events = append(events, modEvent{path: strings.Repeat("x", 1000)})
	}
	total := 0
	for _, batch := range batchEvents(events) {
		size := 0
		for _, ev := range batch {
			size += len(ev.path)
		}
		if size > maxBatchBytes {
			t.Errorf("batch of %d bytes exceeds limit", size)
		}
		total += len(batch)
	}
	if total != len(events) {
		t.Errorf("got %d events, want %d", total, len(events))
	}
}
