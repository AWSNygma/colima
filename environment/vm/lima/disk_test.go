package lima

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func Test_diskMountScript_format(t *testing.T) {
	tests := []struct {
		name   string
		format bool
		blkid  string
		want   bool
	}{
		{name: "new disk", format: true, blkid: "exit 2", want: true},
		{name: "partition without filesystem", format: true, blkid: "exit 0", want: true},
		{name: "existing data", format: true, blkid: "echo ext4", want: false},
		{name: "unknown state", format: true, blkid: "exit 4", want: false},
		{name: "format not requested", format: false, blkid: "exit 2", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bin := t.TempDir()
			calls := filepath.Join(bin, "calls")
			// only the stubs are reachable by the script
			stubs := map[string]string{"blkid": tt.blkid, "findmnt": "exit 1", "df": "exit 0", "tail": "exit 0", "grep": "exit 1"}
			for _, name := range []string{"sudo", "sfdisk", "mkfs.ext4", "e2label", "mkdir", "mount"} {
				stubs[name] = `echo "$0" >> ` + calls
			}
			for name, body := range stubs {
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
					t.Fatal(err)
				}
			}

			cmd := exec.Command("/bin/sh", "-c", diskMountScript(tt.format))
			cmd.Env = []string{"PATH=" + bin}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}

			b, _ := os.ReadFile(calls)
			if got := strings.Contains(string(b), "mkfs.ext4"); got != tt.want {
				t.Errorf("formatted = %v, want %v", got, tt.want)
			}
			if !strings.Contains(string(b), "/mount") {
				t.Error("disk not mounted")
			}
		})
	}
}
