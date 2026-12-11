//go:build windows

package agentlookup

import (
	"os"
	"os/exec"
	"syscall"
)

func ownSession(cmd *exec.Cmd) {}

func registryPath() []string { return nil }

func shortName(path string) string {
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	long, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	size, err := syscall.GetShortPathName(long, nil, 0)
	if err != nil || size == 0 {
		return ""
	}
	buf := make([]uint16, size)
	n, err := syscall.GetShortPathName(long, &buf[0], size)
	if err != nil || n == 0 || n > size {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}
