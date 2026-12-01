//go:build !linux

package supervisor

import "os/exec"

func tieRemoteToDaemon(*exec.Cmd) {}
