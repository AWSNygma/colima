package limautil

import (
	"os"
	"path/filepath"
	"testing"
)

func Test_RunningInstances_largeOutput(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("LIMA_HOME", t.TempDir())
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	script := `#!/bin/sh
for name in colima colima-dev; do
	printf '{"name":"%s","status":"Running","config":"' "$name"
	head -c 100000 /dev/zero | tr '\0' x
	printf '"}\n'
done
`
	if err := os.WriteFile(filepath.Join(bin, LimactlCommand), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}

	instances, err := RunningInstances()
	if err != nil {
		t.Fatal(err)
	}
	if len(instances) != 2 || instances[0].Name != "default" || instances[1].Name != "dev" {
		t.Errorf("RunningInstances() = %+v, want default and dev", instances)
	}
}
