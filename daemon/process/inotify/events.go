package inotify

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"time"
)

type modEvent struct {
	path string // filename
	fs.FileMode

	modTime time.Time
	size    int64
}

// Mode returns the file mode in the octal format accepted by chmod.
func (m modEvent) Mode() string {
	mode := uint32(m.Perm())
	if m.FileMode&fs.ModeSetuid != 0 {
		mode |= 0o4000
	}
	if m.FileMode&fs.ModeSetgid != 0 {
		mode |= 0o2000
	}
	if m.FileMode&fs.ModeSticky != 0 {
		mode |= 0o1000
	}
	return fmt.Sprintf("%o", mode)
}

// sameContent reports whether the file has not been written to between both events.
func (m modEvent) sameContent(o modEvent) bool {
	return m.size == o.size && m.modTime.Equal(o.modTime)
}

// syncEventScript receives pairs of mode and path as arguments.
// Files that do not exist in the VM are skipped.
const syncEventScript = `while [ "$#" -gt 1 ]; do [ -f "$2" ] && /bin/chmod "$1" "$2" && true >> "$2"; shift 2; done; true`

func syncEventCmd(events ...modEvent) []string {
	args := []string{"sudo", "/bin/sh", "-c", syncEventScript, "sh"}
	for _, ev := range events {
		args = append(args, ev.Mode(), ev.path)
	}
	return args
}

const (
	// syncDelay is the duration to wait for more events before syncing.
	syncDelay = 100 * time.Millisecond
	// syncTimeout is the timeout for syncing a batch of events.
	syncTimeout = 60 * time.Second

	// limits for a batch, to stay below the limits for the length of a command.
	maxBatchFiles = 200
	maxBatchBytes = 32 * 1024

	// maxSynced is the number of synced files to keep track of.
	maxSynced = 10000
)

// batchEvents splits events into batches that can each be synced with a single command.
func batchEvents(events []modEvent) (batches [][]modEvent) {
	var batch []modEvent
	size := 0
	for _, ev := range events {
		if len(batch) > 0 && (len(batch) >= maxBatchFiles || size+len(ev.path) > maxBatchBytes) {
			batches = append(batches, batch)
			batch, size = nil, 0
		}
		batch = append(batch, ev)
		size += len(ev.path)
	}
	if len(batch) > 0 {
		batches = append(batches, batch)
	}
	return batches
}

// syncEvents triggers the events in the VM.
func (f *inotifyProcess) syncEvents(ctx context.Context, events []modEvent) {
	log := f.log
	for _, batch := range batchEvents(events) {
		if ctx.Err() != nil {
			return
		}
		for _, ev := range batch {
			log.Debugf("syncing inotify event for %s", ev.path)
		}
		log.Infof("syncing inotify events for %d file(s)", len(batch))

		func() {
			ctx, cancel := context.WithTimeout(ctx, syncTimeout)
			defer cancel()
			if err := f.guest.WithContext(ctx).RunQuiet(syncEventCmd(batch...)...); err != nil {
				log.Warn(fmt.Errorf("error syncing inotify events: %w", err))
			}
		}()
	}
}

func (f *inotifyProcess) handleEvents(ctx context.Context, watcher dirWatcher) error {
	log := f.log
	log.Trace("begin inotify event handler")

	mod := make(chan modEvent)
	vols := make(chan []string)

	if err := f.monitorContainerVolumes(ctx, vols); err != nil {
		return fmt.Errorf("error watching container volumes: %w", err)
	}

	var cancelWatch context.CancelFunc
	var currentVols []string

	// events waiting to be synced, only the latest for each file is relevant.
	pending := map[string]modEvent{}
	// last synced events, syncing a file may trigger another event for the file on the host.
	synced := map[string]modEvent{}

	var flush <-chan time.Time         // active when a sync is scheduled
	syncDone := make(chan struct{}, 1) // signals the end of a sync
	syncing := false

	for {
		select {

		// exit signal
		case <-ctx.Done():
			return ctx.Err()

		// watch only container volumes
		case vols := <-vols:
			if slices.Equal(vols, currentVols) {
				continue
			}
			log.Tracef("volumes changed from: %+v, to: %+v", currentVols, vols)

			watchCtx, cancel := context.WithCancel(ctx)
			if err := watcher.Watch(watchCtx, vols, mod); err != nil {
				// current volumes are left unchanged for another attempt on the next update.
				log.Error(fmt.Errorf("error running watcher: %w", err))
				cancel()
				continue
			}

			currentVols = vols
			if cancel := cancelWatch; cancel != nil {
				// delay a bit to avoid zero downtime
				time.AfterFunc(time.Second*1, cancel)
			}
			cancelWatch = cancel

		// handle modification events
		case ev := <-mod:
			if last, ok := synced[ev.path]; ok && last.sameContent(ev) {
				continue
			}
			pending[ev.path] = ev
			if !syncing && flush == nil {
				flush = time.After(syncDelay)
			}

		case <-flush:
			flush = nil
			syncing = true

			if len(synced)+len(pending) > maxSynced {
				clear(synced)
			}
			events := make([]modEvent, 0, len(pending))
			for path, ev := range pending {
				events = append(events, ev)
				synced[path] = ev
			}
			clear(pending)

			// sync in the background to keep receiving events
			go func() {
				f.syncEvents(ctx, events)
				syncDone <- struct{}{}
			}()

		case <-syncDone:
			syncing = false
			if len(pending) > 0 {
				flush = time.After(syncDelay)
			}
		}
	}
}
