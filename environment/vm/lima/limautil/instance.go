package limautil

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/abiosoft/colima/config"
	"github.com/abiosoft/colima/config/configmanager"
)

// Instance returns current instance.
func Instance() (InstanceInfo, error) {
	return getInstance(config.CurrentProfile().ID)
}

// InstanceInfo is the information about a Lima instance
type InstanceInfo struct {
	Name    string `json:"name,omitempty"`
	Status  string `json:"status,omitempty"`
	Arch    string `json:"arch,omitempty"`
	CPU     int    `json:"cpus,omitempty"`
	Memory  int64  `json:"memory,omitempty"`
	Disk    int64  `json:"disk,omitempty"`
	Dir     string `json:"dir,omitempty"`
	Network []struct {
		VNL       string `json:"vnl,omitempty"`
		Interface string `json:"interface,omitempty"`
	} `json:"network,omitempty"`
	IPAddress string `json:"address,omitempty"`
	Runtime   string `json:"runtime,omitempty"`
}

// Running checks if the instance is running.
func (i InstanceInfo) Running() bool { return i.Status == limaStatusRunning }

// Config returns the current Colima config
func (i InstanceInfo) Config() (config.Config, error) {
	return configmanager.LoadFrom(config.ProfileFromName(i.Name).StateFile())
}

// Lima statuses
const (
	limaStatusRunning = "Running"
)

func getInstance(profileID string) (InstanceInfo, error) {
	var i InstanceInfo
	b, err := limactlQuery("list", profileID, "--json")
	if err != nil {
		return i, fmt.Errorf("error retrieving instance: %w", err)
	}

	if len(b) == 0 {
		return i, fmt.Errorf("instance '%s' does not exist", config.ProfileFromName(profileID).DisplayName)
	}

	if err := json.Unmarshal(b, &i); err != nil {
		return i, fmt.Errorf("error retrieving instance: %w", err)
	}

	if conf, err := i.Config(); err == nil {
		if conf.Disk > 0 {
			i.Disk = config.Disk(conf.Disk).Int()
		}
	}
	return i, nil
}

// Instances returns Lima instances created by colima.
func Instances(ids ...string) ([]InstanceInfo, error) {
	instances, err := listInstances(ids...)
	if err != nil {
		return nil, err
	}

	// each address requires a command in the VM, retrieve them concurrently
	// to prevent an unresponsive VM from delaying the others.
	var wg sync.WaitGroup
	for i := range instances {
		if !instances[i].Running() {
			continue
		}
		wg.Add(1)
		go func(i *InstanceInfo) {
			defer wg.Done()
			if ip := i.ReachableIPAddress(); ip != fallbackIPAddress {
				i.IPAddress = ip
			}
		}(&instances[i])
	}
	wg.Wait()

	// network is low level, remove
	for i := range instances {
		instances[i].Network = nil
	}

	return instances, nil
}

// listInstances returns Lima instances created by colima, without the IP addresses.
func listInstances(ids ...string) ([]InstanceInfo, error) {
	limaIDs := make([]string, len(ids))
	for i := range ids {
		limaIDs[i] = config.ProfileFromName(ids[i]).ID
	}
	args := append([]string{"list", "--json"}, limaIDs...)

	b, err := limactlQuery(args...)
	if err != nil {
		return nil, fmt.Errorf("error retrieving instances: %w", err)
	}

	var instances []InstanceInfo
	decoder := json.NewDecoder(bytes.NewReader(b))
	for {
		var i InstanceInfo
		if err := decoder.Decode(&i); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("error retrieving instances: %w", err)
		}

		// limit to colima instances
		if !strings.HasPrefix(i.Name, "colima") {
			continue
		}

		conf, _ := i.Config()
		i.Runtime = getRuntime(conf)

		// rename to local friendly names
		i.Name = config.ProfileFromName(i.Name).ShortName

		// report correct disk usage
		if conf.Disk > 0 {
			i.Disk = config.Disk(conf.Disk).Int()
		}

		instances = append(instances, i)
	}

	return instances, nil
}

// RunningInstances returns Lima instances that have a running status.
// IP addresses are not included.
func RunningInstances() ([]InstanceInfo, error) {
	allInstances, err := listInstances()
	if err != nil {
		return nil, err
	}

	var runningInstances []InstanceInfo
	for _, instance := range allInstances {
		if instance.Running() {
			runningInstances = append(runningInstances, instance)
		}
	}

	return runningInstances, nil
}

func getRuntime(conf config.Config) string {
	var runtime string

	switch conf.Runtime {
	case "docker", "containerd", "incus":
		runtime = conf.Runtime
	case "none":
		return "none"
	default:
		return ""
	}

	if conf.Kubernetes.Enabled {
		runtime += "+k3s"
	}
	return runtime
}
