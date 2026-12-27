package limautil

import (
	"net"
	"strings"

	"github.com/abiosoft/colima/config"
)

// network interface for shared network in the virtual machine.
const NetInterface = "col0"

// network metric for the route
const NetMetric uint32 = 300
const NetMetricPreferred uint32 = 100

// IPAddress returns the ip address for profile.
// It returns the PTP address if networking is enabled or falls back to 127.0.0.1.
// It is guaranteed to return a value.
func IPAddress(profileID string) string {
	instance, err := getInstance(profileID)
	if err != nil {
		return fallbackIPAddress
	}
	return instance.ReachableIPAddress()
}

const fallbackIPAddress = "127.0.0.1"

// ReachableIPAddress is like IPAddress for an already retrieved instance.
func (i InstanceInfo) ReachableIPAddress() string {
	for _, n := range i.Network {
		if n.Interface == NetInterface {
			return getIPAddress(config.ProfileFromName(i.Name).ID, n.Interface)
		}
	}
	return fallbackIPAddress
}

// InternalIPAddress returns the internal IP address for the profile.
func InternalIPAddress(profileID string) string {
	return getIPAddress(profileID, "eth0")
}

func getIPAddress(profileID, interfaceName string) string {
	// TODO: this should be less hacky
	out, _ := limactlQuery("shell", profileID, "sh", "-c",
		`ip -4 addr show `+interfaceName+` | grep inet | awk -F' ' '{print $2 }' | cut -d/ -f1`)
	return strings.TrimSpace(string(out))
}

type LimaNetworkConfig struct {
	Mode    string `yaml:"mode"`
	Gateway net.IP `yaml:"gateway"`
	Netmask string `yaml:"netmask"`
}

type LimaNetwork struct {
	Networks struct {
		UserV2 LimaNetworkConfig `yaml:"user-v2"`
	} `yaml:"networks"`
}
