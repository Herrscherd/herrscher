//go:build !linux

package host

import "os/exec"

func tieToOwner(*exec.Cmd) {}
