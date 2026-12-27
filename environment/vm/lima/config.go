package lima

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/abiosoft/colima/environment"
)

const configFile = "/etc/colima/colima.json"

// getConf returns the settings stored in the VM.
// A missing settings file is not an error.
func (l limaVM) getConf() (map[string]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), environment.ProbeTimeout)
	defer cancel()

	obj := map[string]string{}
	b, err := l.WithContext(ctx).RunOutput("sudo", "sh", "-c", `if [ -f "$1" ]; then cat "$1"; fi`, "sh", configFile)
	if err != nil {
		return obj, fmt.Errorf("error reading config file: %w", err)
	}

	// we do not care if it fails
	_ = json.Unmarshal([]byte(b), &obj)

	return obj, nil
}

func (l limaVM) Get(key string) string {
	obj, err := l.getConf()
	if err != nil {
		l.Logger(context.Background()).Trace(err)
	}
	return obj[key]
}

func (l limaVM) Set(key, value string) error {
	obj, err := l.getConf()
	if err != nil {
		// do not proceed, other settings would be lost.
		return fmt.Errorf("error saving settings: %w", err)
	}
	if current, ok := obj[key]; ok && current == value {
		return nil
	}
	obj[key] = value

	b, err := json.Marshal(obj)
	if err != nil {
		return fmt.Errorf("error marshalling settings to json: %w", err)
	}

	if err := l.Write(configFile, b); err != nil {
		return fmt.Errorf("error saving settings: %w", err)
	}

	return nil
}
