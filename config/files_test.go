package config

import (
	"path/filepath"
	"testing"
)

func Test_configBaseDir_missingColimaHome(t *testing.T) {
	want := filepath.Join(t.TempDir(), "missing")
	t.Setenv("COLIMA_HOME", want)

	if got, err := configBaseDir.dir(); err != nil || got != want {
		t.Errorf("dir() = %q, %v, want %q", got, err, want)
	}
}
