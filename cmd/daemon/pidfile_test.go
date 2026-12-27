package daemon

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
)

func Test_stop_stalePidFile(t *testing.T) {
	orig := dir
	defer func() { dir = orig }()
	tmp := t.TempDir()
	dir = func() string { return tmp }

	// unrelated process that reuses the pid of a previous daemon
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	defer func() { _ = cmd.Process.Kill(); <-exited }()

	if err := os.WriteFile(Info().PidFile, []byte(strconv.Itoa(cmd.Process.Pid)), 0644); err != nil {
		t.Fatal(err)
	}

	if err := status(); err == nil {
		t.Error("status() = nil for a stale pid file, want error")
	}
	if err := stop(context.Background()); err != nil {
		t.Errorf("stop() error = %v", err)
	}
	if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
		t.Errorf("unrelated process was terminated: %v", err)
	}
}
