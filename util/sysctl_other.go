//go:build !darwin

package util

import "errors"

func sysctl(string) (string, error) { return "", errors.New("sysctl not supported") }
