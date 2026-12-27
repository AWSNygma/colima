package inotify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/abiosoft/colima/environment"
	"github.com/abiosoft/colima/environment/container/containerd"
	"github.com/abiosoft/colima/environment/container/docker"
)

func (f *inotifyProcess) monitorContainerVolumes(ctx context.Context, c chan<- []string) error {
	log := f.log

	if f.runtime == "" {
		return fmt.Errorf("empty runtime")
	}

	fetch := func() ([]string, error) {
		var vols []string

		switch f.runtime {

		case docker.Name:
			vols, err := f.fetchVolumes(docker.Name)
			if err != nil {
				return nil, fmt.Errorf("error fetching docker volumes: %w", err)
			}
			return vols, nil

		case containerd.Name:
			var namespaces []string
			ctx, cancel := context.WithTimeout(ctx, environment.ProbeTimeout)
			defer cancel()
			out, err := f.guest.WithContext(ctx).RunOutput("sudo", "nerdctl", "namespace", "list", "-q")
			if err != nil {
				return nil, fmt.Errorf("error retrieving containerd namespaces: %w", err)
			}
			if out != "" {
				namespaces = strings.Fields(out)
			}

			for _, ns := range namespaces {
				v, err := f.fetchVolumes("sudo", "nerdctl", "--namespace", ns)
				if err != nil {
					return nil, fmt.Errorf("error retrieving containerd volumes: %w", err)
				}
				if len(v) > 0 {
					vols = append(vols, v...)
				}
			}

			return vols, nil
		}

		return nil, nil
	}

	go func() {
		// containers starting and stopping, only available for docker.
		changes := make(chan struct{}, 1)
		// whether changes are currently being reported, otherwise rely on polling.
		var streaming atomic.Bool
		if f.runtime == docker.Name {
			go f.watchDockerEvents(ctx, changes, &streaming)
		}

		delay := volumesInterval
		for {
			select {
			case <-ctx.Done():
				log.Trace("stop signal received")
				return
			case <-changes:
			case <-time.After(delay):
			}

			vols, err := fetch()
			if err != nil {
				log.Error(err)
				delay = volumesInterval
				continue
			}
			delay = volumesInterval
			if streaming.Load() {
				delay = volumesResyncInterval
			}

			select {
			case c <- vols:
			case <-ctx.Done():
				return
			}
		}
	}()

	return nil
}

// watchDockerEvents sends to changes when a container is started or stopped.
// The events stream is restarted if interrupted e.g. when docker is restarted.
func (f *inotifyProcess) watchDockerEvents(ctx context.Context, changes chan<- struct{}, streaming *atomic.Bool) {
	delay := volumesInterval
	for ctx.Err() == nil {
		started := time.Now()
		streaming.Store(true)
		err := f.guest.WithContext(ctx).RunWith(nil, notifyWriter(changes), "docker", "events",
			"--filter", "type=container",
			"--filter", "event=start",
			"--filter", "event=die",
			"--format", "{{.Type}}",
		)
		streaming.Store(false)
		if ctx.Err() != nil {
			return
		}
		f.log.Warn(fmt.Sprintf("docker events stream ended, falling back to polling: %v", err))

		// changes may have been missed, and polling needs to resume.
		_, _ = notifyWriter(changes).Write(nil)

		// back off if the stream is not usable
		if time.Since(started) > volumesResyncInterval {
			delay = volumesInterval
		}
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
		delay = min(delay*2, maxStreamRetryInterval)
	}
}

// notifyWriter is a writer that discards the content and only signals that there was a write.
type notifyWriter chan<- struct{}

func (n notifyWriter) Write(p []byte) (int, error) {
	select {
	case n <- struct{}{}:
	default: // already signalled
	}
	return len(p), nil
}

func (f *inotifyProcess) fetchVolumes(cmdArgs ...string) ([]string, error) {
	log := f.log

	ctx, cancel := context.WithTimeout(context.Background(), environment.ProbeTimeout)
	defer cancel()
	guest := f.guest.WithContext(ctx)

	// fetch all containers
	var containers []string
	{
		args := append([]string{}, cmdArgs...)
		args = append(args, "ps", "-q")
		out, err := guest.RunOutput(args...)
		if err != nil {
			return nil, fmt.Errorf("error listing containers: %w", err)
		}
		containers = strings.Fields(out)
		if len(containers) == 0 {
			return nil, nil
		}
	}

	log.Tracef("found containers %+v", containers)

	// fetch volumes
	var resp []struct {
		Mounts []struct {
			Source string `json:"Source"`
		} `json:"Mounts"`
	}
	{
		args := append([]string{}, cmdArgs...)
		args = append(args, "inspect")
		args = append(args, containers...)

		var buf bytes.Buffer
		if err := guest.RunWith(nil, &buf, args...); err != nil {
			return nil, fmt.Errorf("error inspecting containers: %w", err)
		}
		if err := json.NewDecoder(&buf).Decode(&resp); err != nil {
			return nil, fmt.Errorf("error decoding docker response")
		}
	}

	// process and discard redundant volumes
	vols := []string{}
	{
		shouldMount := func(child string) bool {
			// ignore all invalid directories.
			// i.e. directories not within the mounted VM directories
			for _, parent := range f.vmVols {
				if strings.HasPrefix(child, parent) {
					return true
				}
			}
			return false
		}

		for _, r := range resp {
			for _, mount := range r.Mounts {
				if shouldMount(mount.Source) {
					vols = append(vols, mount.Source)
				}
			}
		}

		vols = omitChildrenDirectories(vols)
		log.Tracef("found volumes %+v", vols)
	}

	return vols, nil
}

func omitChildrenDirectories(dirs []string) []string {
	sort.Strings(dirs) // sort to put the parent directories first

	// keep track for uniqueness
	set := map[string]struct{}{}

	var newVols []string

	omitted := map[int]struct{}{}
	for i := 0; i < len(dirs); i++ {
		// if the index is omitted, skip
		if _, ok := omitted[i]; ok {
			continue
		}

		parent := dirs[i]
		if _, ok := set[parent]; !ok {
			newVols = append(newVols, parent)
			set[parent] = struct{}{}
		}

		for j := i + 1; j < len(dirs); j++ {
			child := dirs[j]
			if strings.HasPrefix(child, strings.TrimSuffix(parent, "/")+"/") {
				omitted[j] = struct{}{}
			}
		}
	}

	return newVols
}
