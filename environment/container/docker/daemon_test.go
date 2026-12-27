package docker

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/abiosoft/colima/config"
	"github.com/abiosoft/colima/environment"
	"gopkg.in/yaml.v3"
)

type fakeGuest struct {
	environment.GuestActions
	files map[string]string
}

func (fakeGuest) RunOutput(...string) (string, error) { return "192.168.5.2", nil }
func (f fakeGuest) Write(name string, body []byte) error {
	f.files[name] = string(body)
	return nil
}

func Test_daemonConfig(t *testing.T) {
	tests := []struct {
		name         string
		conf         string
		wantGateway  string
		wantExecOpts []string
	}{
		{
			name:         "defaults",
			wantGateway:  "192.168.5.2",
			wantExecOpts: []string{"native.cgroupdriver=cgroupfs"},
		},
		{
			name:         "user values",
			conf:         "docker: {host-gateway-ip: 10.9.8.7, exec-opts: [foo=bar]}",
			wantGateway:  "10.9.8.7",
			wantExecOpts: []string{"foo=bar", "native.cgroupdriver=cgroupfs"},
		},
		{
			name:         "user cgroup driver",
			conf:         "docker: {exec-opts: [native.cgroupdriver=systemd]}",
			wantGateway:  "192.168.5.2",
			wantExecOpts: []string{"native.cgroupdriver=systemd"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var conf, orig config.Config
			for _, c := range []*config.Config{&conf, &orig} {
				if err := yaml.Unmarshal([]byte(tt.conf), c); err != nil {
					t.Fatal(err)
				}
			}
			guest := fakeGuest{files: map[string]string{}}
			d := dockerRuntime{guest: guest}
			if err := d.createDaemonFile(conf.Docker, nil); err != nil {
				t.Fatal(err)
			}
			if err := d.addHostGateway(conf.Docker); err != nil {
				t.Fatal(err)
			}

			if unit := guest.files[systemdUnitFilename]; !strings.Contains(unit, "--host-gateway-ip="+tt.wantGateway+"\n") {
				t.Errorf("host gateway %s not in unit file: %s", tt.wantGateway, unit)
			}
			var got struct {
				ExecOpts  []string `json:"exec-opts"`
				GatewayIP *string  `json:"host-gateway-ip"`
			}
			if err := json.Unmarshal([]byte(guest.files[daemonFile]), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.ExecOpts, tt.wantExecOpts) {
				t.Errorf("exec-opts = %v, want %v", got.ExecOpts, tt.wantExecOpts)
			}
			if got.GatewayIP != nil {
				t.Error("host-gateway-ip must not be in daemon.json")
			}
			if !reflect.DeepEqual(conf.Docker, orig.Docker) {
				t.Errorf("user config modified: %v, want %v", conf.Docker, orig.Docker)
			}
		})
	}
}
