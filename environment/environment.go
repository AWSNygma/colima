package environment

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/abiosoft/colima/config"
)

type runActions interface {
	// Run runs command
	Run(args ...string) error
	// RunQuiet runs command whilst suppressing the output.
	// Useful for commands that only the exit code matters.
	RunQuiet(args ...string) error
	// RunOutput runs command and returns its output.
	RunOutput(args ...string) (string, error)
	// RunInteractive runs command interactively.
	RunInteractive(args ...string) error
	// RunWith runs with stdin and stdout.
	RunWith(stdin io.Reader, stdout io.Writer, args ...string) error
}

type fileActions interface {
	Read(fileName string) (string, error)
	Write(fileName string, body []byte) error
	Stat(fileName string) (os.FileInfo, error)
}

// HostActions are actions performed on the host.
type HostActions interface {
	runActions
	fileActions
	// WithEnv creates a new instance based on the current instance
	// with the specified environment variables.
	WithEnv(env ...string) HostActions
	// WithDir creates a new instance based on the current instance
	// with the working directory set to dir.
	WithDir(dir string) HostActions
	// WithContext creates a new instance based on the current instance
	// with non-interactive commands killed when ctx is done.
	WithContext(ctx context.Context) HostActions
	// Env retrieves environment variable on the host.
	Env(string) string
}

// GuestActions are actions performed on the guest i.e. VM.
type GuestActions interface {
	runActions
	fileActions
	// WithContext creates a new instance based on the current instance
	// with non-interactive commands killed when ctx is done.
	WithContext(ctx context.Context) GuestActions
	// Start starts up the VM
	Start(ctx context.Context, conf config.Config) error
	// Stop shuts down the VM
	Stop(ctx context.Context, force bool) error
	// Restart restarts the VM
	Restart(ctx context.Context) error
	// SSH performs an ssh connection to the VM
	SSH(workingDir string, args ...string) error
	// Created returns if the VM has been previously created.
	Created() bool
	// Running returns if the VM is currently running.
	Running(ctx context.Context) bool
	// Env retrieves environment variable in the VM.
	Env(string) (string, error)
	// Get retrieves a configuration in the VM.
	Get(key string) string
	// Set sets configuration in the VM.
	Set(key, value string) error
	// User returns the username of the user in the VM.
	User() (string, error)
	// Arch returns the architecture of the VM.
	Arch() Arch
}

// ProbeTimeout is the duration after which the guest is considered unresponsive
// to a command that is expected to return promptly.
const ProbeTimeout = 30 * time.Second

// Probe runs a short-lived command in the guest whilst suppressing the output.
// It fails if the command does not complete within ProbeTimeout.
func Probe(guest GuestActions, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), ProbeTimeout)
	defer cancel()
	return guest.WithContext(ctx).RunQuiet(args...)
}

// Dependencies are dependencies that must exist on the host.
type Dependencies interface {
	// Dependencies are dependencies that must exist on the host.
	// TODO this may need to accommodate non-brew installable dependencies
	Dependencies() []string
}
