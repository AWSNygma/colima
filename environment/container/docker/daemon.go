package docker

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/url"
	"slices"
	"strings"
)

const daemonFile = "/etc/docker/daemon.json"
const hostGatewayIPKey = "host-gateway-ip"

func getHostGatewayIp(d dockerRuntime, conf map[string]any) (string, error) {
	// get host-gateway ip from the guest
	ip, err := d.guest.RunOutput("sh", "-c", "grep 'host.lima.internal' /etc/hosts | awk -F' ' '{print $1}'")
	if err != nil {
		return "", fmt.Errorf("error retrieving host gateway IP address: %w", err)
	}
	// if set by the user, use the user specified value
	if _, ok := conf[hostGatewayIPKey]; ok {
		if gip, ok := conf[hostGatewayIPKey].(string); ok {
			ip = gip
		}
	}
	if net.ParseIP(ip) == nil {
		return "", fmt.Errorf("invalid host gateway IP address: '%s'", ip)
	}

	return ip, nil
}

func resolveHostProxy(hostProxy, hostGateway string) string {
	u, err := url.Parse(hostProxy)
	if err != nil {
		return hostProxy
	}
	ips, err := net.LookupIP(u.Hostname())
	if err != nil {
		return hostProxy
	}
	for _, ip := range ips {
		if ip.IsLoopback() {
			newHost := hostGateway
			if u.Port() != "" {
				newHost = net.JoinHostPort(newHost, u.Port())
			}
			u.Host = newHost
			hostProxy = u.String()
			break
		}
	}
	return hostProxy
}

// withCgroupDriver adds the cgroupfs driver to the exec-opts, if a driver is not set.
func withCgroupDriver(execOpts any) any {
	const key = "native.cgroupdriver="
	const driver = key + "cgroupfs"

	var opts []any
	switch v := execOpts.(type) {
	case nil:
	case []any: // from the config file
		opts = slices.Clone(v)
	case []string:
		for _, opt := range v {
			opts = append(opts, opt)
		}
	default:
		// invalid value, leave for docker to report
		return execOpts
	}

	for _, opt := range opts {
		if s, ok := opt.(string); ok && strings.HasPrefix(s, key) {
			return opts
		}
	}
	return append(opts, driver)
}

func (d dockerRuntime) createDaemonFile(conf map[string]any, env map[string]string) error {
	userConf := conf
	// the user's config must not be modified, it is used afterwards.
	conf = map[string]any{}
	maps.Copy(conf, userConf)

	// enable buildkit (if not set by user)
	if _, ok := conf["features"]; !ok {
		conf["features"] = map[string]any{
			"buildkit":               true,
			"containerd-snapshotter": true,
		}
	}

	// enable cgroupfs for k3s (if not set by user)
	conf["exec-opts"] = withCgroupDriver(conf["exec-opts"])

	// remove host-gateway-ip if set by the user
	// to avoid clash with systemd configuration
	delete(conf, hostGatewayIPKey)

	// add proxy vars if set
	// according to https://docs.docker.com/config/daemon/systemd/#httphttps-proxy
	if vars := d.proxyEnvVars(env); !vars.empty() {
		proxyConf := map[string]any{}
		hostGatewayIP, err := getHostGatewayIp(d, userConf)
		if err != nil {
			return err
		}
		if vars.http != "" {
			proxyConf["http-proxy"] = resolveHostProxy(vars.http, hostGatewayIP)
		}
		if vars.https != "" {
			proxyConf["https-proxy"] = resolveHostProxy(vars.https, hostGatewayIP)
		}
		if vars.no != "" {
			proxyConf["no-proxy"] = vars.no
		}
		conf["proxies"] = proxyConf
	}

	b, err := json.MarshalIndent(conf, "", "  ")
	if err != nil {
		return fmt.Errorf("error marshaling daemon.json: %w", err)
	}
	return d.guest.Write(daemonFile, b)
}

func (d dockerRuntime) addHostGateway(conf map[string]any) error {
	// get host-gateway ip from the guest
	ip, err := getHostGatewayIp(d, conf)
	if err != nil {
		return err
	}

	// set host-gateway ip as systemd service file
	content := fmt.Sprintf(systemdUnitFileContent, ip)
	if err := d.guest.Write(systemdUnitFilename, []byte(content)); err != nil {
		return fmt.Errorf("error creating systemd unit file: %w", err)
	}

	return nil
}

func (d dockerRuntime) reloadAndRestartSystemdService() error {
	if err := d.systemctl.DaemonReload(); err != nil {
		return fmt.Errorf("error reloading systemd daemon: %w", err)
	}
	if err := d.systemctl.Restart("docker.service"); err != nil {
		return fmt.Errorf("error restarting docker: %w", err)
	}
	return nil
}

const systemdUnitFilename = "/etc/systemd/system/docker.service.d/docker.conf"
const systemdUnitFileContent string = `
[Service]
LimitNOFILE=infinity
ExecStart=
ExecStart=/usr/bin/dockerd -H fd:// --containerd=/run/containerd/containerd.sock --host-gateway-ip=%s
`
