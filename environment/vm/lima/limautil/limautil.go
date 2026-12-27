package limautil

import (
	"context"
	"os"
	"os/exec"
	"time"

	"github.com/abiosoft/colima/cli"
	"github.com/abiosoft/colima/config"
)

// EnvLimaHome is the environment variable for the Lima directory.
const EnvLimaHome = "LIMA_HOME"

// EnvLimaDrivers is the environment variable for the path to external Lima drivers.
const EnvLimaDrivers = "LIMA_DRIVERS_PATH"

// LimactlCommand is the limactl command.
const LimactlCommand = "limactl"

// queryTimeout is the timeout for limactl commands that only retrieve information.
const queryTimeout = 30 * time.Second

// limactlQuery runs a limactl command that only retrieves information and returns the output.
func limactlQuery(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()

	cmd := cli.CommandContext(ctx, LimactlCommand, args...)
	cmd.Env = append(os.Environ(), EnvLimaHome+"="+config.LimaDir())
	cmd.Stdout = nil
	cmd.Stderr = nil

	b, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return b, err
}

// Limactl prepares a limactl command.
func Limactl(args ...string) *exec.Cmd {
	cmd := cli.Command(LimactlCommand, args...)
	cmd.Env = append(cmd.Env, os.Environ()...)
	cmd.Env = append(cmd.Env, EnvLimaHome+"="+config.LimaDir())
	return cmd
}
