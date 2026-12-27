package vmnet

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func Test_upToDate(t *testing.T) {
	archive, err := vmnetFile{}.archive()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if upToDate(archive, dir) {
		t.Error("upToDate() = true for missing files")
	}

	file := filepath.Join(t.TempDir(), "vmnet.tar.gz")
	if err := os.WriteFile(file, archive, 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("tar", "-x", "-z", "-o", "-f", file, "-C", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !upToDate(archive, dir) {
		t.Error("upToDate() = false for extracted files")
	}

	if err := os.WriteFile(filepath.Join(dir, "bin", filepath.Base(BinaryPath)), []byte("older version"), 0755); err != nil {
		t.Fatal(err)
	}
	if upToDate(archive, dir) {
		t.Error("upToDate() = true for a different version")
	}
}
