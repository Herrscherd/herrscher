package fleet

import (
	"fmt"
	"strings"
)

const unameFieldCount = 2

type platform struct {
	goos   string
	goarch string
}

type platformUnreadableError struct {
	output string
}

func (e *platformUnreadableError) Error() string {
	return fmt.Sprintf("cannot read the host platform from %q", e.output)
}

type unsupportedOSError struct {
	system string
}

func (e *unsupportedOSError) Error() string {
	return fmt.Sprintf("unsupported remote OS %q (linux and darwin only)", e.system)
}

type unsupportedArchError struct {
	arch string
}

func (e *unsupportedArchError) Error() string {
	return fmt.Sprintf("unsupported remote architecture %q (x86_64 and aarch64 only)", e.arch)
}

func parsePlatform(uname string) (platform, error) {
	fields := strings.Fields(uname)
	if len(fields) != unameFieldCount {
		return platform{}, &platformUnreadableError{output: strings.TrimSpace(uname)}
	}
	var found platform
	switch strings.ToLower(fields[0]) {
	case "linux":
		found.goos = "linux"
	case "darwin":
		found.goos = "darwin"
	default:
		return platform{}, &unsupportedOSError{system: fields[0]}
	}
	switch strings.ToLower(fields[1]) {
	case "x86_64", "amd64":
		found.goarch = "amd64"
	case "aarch64", "arm64":
		found.goarch = "arm64"
	default:
		return platform{}, &unsupportedArchError{arch: fields[1]}
	}
	return found, nil
}
