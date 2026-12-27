package vmnet

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/abiosoft/colima/daemon/process"
	"github.com/abiosoft/colima/embedded"
	"github.com/abiosoft/colima/environment"
)

var _ process.Dependency = sudoerFile{}

type sudoerFile struct{}

// Installed implements Dependency
func (s sudoerFile) Installed() bool { return embedded.SudoersInstalled() }

// Install implements Dependency
func (s sudoerFile) Install(host environment.HostActions) error {
	return embedded.InstallSudoers(host)
}

var _ process.Dependency = vmnetFile{}

const BinaryPath = "/opt/colima/bin/socket_vmnet"
const ClientBinaryPath = "/opt/colima/bin/socket_vmnet_client"

type vmnetFile struct{}

// Installed implements Dependency
func (v vmnetFile) Installed() bool {
	gz, err := v.archive()
	if err != nil {
		return false
	}
	for _, bin := range v.bins() {
		stat, err := os.Stat(bin)
		if err != nil {
			return false
		}
		// the binaries are run as root and must only be modifiable by root
		if s, ok := stat.Sys().(*syscall.Stat_t); !ok || s.Uid != 0 {
			return false
		}
	}
	return upToDate(gz, optDir)
}

// upToDate checks if the files in the gzipped archive have the same content in dir.
func upToDate(archive []byte, dir string) bool {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return false
	}
	for r := tar.NewReader(gz); ; {
		header, err := r.Next()
		if err == io.EOF {
			return true
		}
		if err != nil {
			return false
		}
		// macOS tar restores the ._ files as extended attributes
		if header.Typeflag != tar.TypeReg || strings.HasPrefix(path.Base(header.Name), "._") {
			continue
		}
		want, err := io.ReadAll(r)
		if err != nil {
			return false
		}
		got, err := os.ReadFile(filepath.Join(dir, header.Name))
		if err != nil || !bytes.Equal(got, want) {
			return false
		}
	}
}

// archive returns the embedded archive for the host architecture.
func (v vmnetFile) archive() ([]byte, error) {
	arch := "x86_64"
	if runtime.GOARCH != "amd64" {
		arch = "arm64"
	}
	return embedded.Read("network/vmnet_" + arch + ".tar.gz")
}

func (v vmnetFile) bins() []string {
	return []string{BinaryPath, ClientBinaryPath}
}
func (v vmnetFile) Install(host environment.HostActions) error {
	// read the embedded file
	gz, err := v.archive()
	if err != nil {
		return fmt.Errorf("error retrieving embedded vmnet file: %w", err)
	}

	// write tar to tmp directory
	f, err := os.CreateTemp("", "vmnet.tar.gz")
	if err != nil {
		return fmt.Errorf("error creating temp file: %w", err)
	}
	if _, err := f.Write(gz); err != nil {
		return fmt.Errorf("error writing temp file: %w", err)
	}
	_ = f.Close() // not a fatal error

	defer func() {
		_ = os.Remove(f.Name())
	}()

	// extract tar to desired location
	dir := optDir
	if err := host.RunInteractive("sudo", "mkdir", "-p", dir); err != nil {
		return fmt.Errorf("error preparing colima privileged dir: %w", err)
	}
	if err := host.RunInteractive("sudo", "sh", "-c", vmnetInstallScript, "sh", dir, f.Name(), BinaryPath, ClientBinaryPath); err != nil {
		return fmt.Errorf("error extracting vmnet archive: %w", err)
	}

	return nil
}

// vmnetInstallScript extracts the archive as root owned files.
// Existing files are removed first as replacing a binary in place breaks its running processes.
const vmnetInstallScript = `set -e
cd "$1"
rm -f "$3" "$4"
tar -x -z -o -f "$2" 2>/dev/null
chown 0:0 "$3" "$4"
chmod 755 "$3" "$4"`

var _ process.Dependency = vmnetRunDir{}

type vmnetRunDir struct{}

// Install implements Dependency
func (v vmnetRunDir) Install(host environment.HostActions) error {
	return host.RunInteractive("sudo", "mkdir", "-p", runDir())
}

// Installed implements Dependency
func (v vmnetRunDir) Installed() bool {
	stat, err := os.Stat(runDir())
	return err == nil && stat.IsDir()
}

const optDir = "/opt/colima"

// runDir is the directory to the rootful daemon run related files. e.g. pid files
func runDir() string { return filepath.Join(optDir, "run") }
