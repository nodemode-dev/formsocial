//go:build windows

package agentlookup

import "os/exec"

func ownSession(cmd *exec.Cmd) {}

func registryPath() []string { return nil }
