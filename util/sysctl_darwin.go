package util

import "syscall"

func sysctl(name string) (string, error) { return syscall.Sysctl(name) }
