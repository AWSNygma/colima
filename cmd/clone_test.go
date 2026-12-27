package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func Test_cloneDir(t *testing.T) {
	src, dest := t.TempDir(), filepath.Join(t.TempDir(), "clone")
	for _, name := range []string{"diffdisk", "lima.yaml", "vz-identifier", "ha.pid", "ha.sock", "serial.log"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(name), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		"disk":      "diffdisk",
		"disk-abs":  filepath.Join(src, "diffdisk"),
		"in_use_by": "/some/instance",
	} {
		if err := os.Symlink(target, filepath.Join(src, link)); err != nil {
			t.Fatal(err)
		}
	}

	if err := cloneDir(src, dest); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{"diffdisk": "diffdisk", "lima.yaml": "lima.yaml", "disk": "diffdisk", "vz-identifier": ""} {
		if b, err := os.ReadFile(filepath.Join(dest, name)); err != nil || string(b) != want {
			t.Errorf("%s = %q, %v, want %q", name, b, err, want)
		}
	}
	if target, _ := os.Readlink(filepath.Join(dest, "disk-abs")); target != filepath.Join(dest, "diffdisk") {
		t.Errorf("absolute link points to %q", target)
	}
	for _, name := range []string{"ha.pid", "ha.sock", "serial.log", "in_use_by"} {
		if _, err := os.Lstat(filepath.Join(dest, name)); err == nil {
			t.Errorf("%s must not be cloned", name)
		}
	}
}
