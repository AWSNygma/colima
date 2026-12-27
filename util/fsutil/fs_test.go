package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func Test_WriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	for _, content := range []string{"first", "second"} {
		if err := WriteFileAtomic(file, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(file); string(b) != content {
			t.Errorf("content = %q, want %q", b, content)
		}
	}
	if stat, _ := os.Stat(file); stat.Mode().Perm() != 0644 {
		t.Errorf("mode = %v", stat.Mode())
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}
