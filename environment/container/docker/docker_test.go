package docker

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/abiosoft/colima/cli"
	"github.com/abiosoft/colima/environment"
	"github.com/abiosoft/colima/environment/guest/systemctl"
)

// startGuest fails with err when docker is accessed without root.
type startGuest struct {
	environment.GuestActions
	err      error
	restarts *int
}

func (s startGuest) WithContext(context.Context) environment.GuestActions { return s }
func (startGuest) Run(...string) error                                    { return nil }
func (s startGuest) Restart(context.Context) error                        { *s.restarts++; return nil }
func (s startGuest) RunQuiet(args ...string) error {
	if args[0] == "docker" {
		return s.err
	}
	return nil
}

func Test_Start_restart(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "accessible", want: 0},
		{name: "permission denied", err: errors.New("permission denied"), want: 1},
		{name: "slow response", err: fmt.Errorf("error running docker: %w", context.DeadlineExceeded), want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			restarts := 0
			guest := startGuest{err: tt.err, restarts: &restarts}
			d := dockerRuntime{guest: guest, systemctl: systemctl.New(guest), CommandChain: cli.New(Name)}
			if err := d.Start(context.Background()); err != nil {
				t.Fatal(err)
			}
			if restarts != tt.want {
				t.Errorf("VM restarted %d times, want %d", restarts, tt.want)
			}
		})
	}
}
