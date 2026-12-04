package main

import (
	"os/exec"
	"runtime"
)

func openBrowser(link string) {
	name, args, ok := browserCommand(runtime.GOOS, link)
	if !ok {
		return
	}
	command := exec.Command(name, args...)
	if err := command.Start(); err != nil {
		return
	}
	if err := command.Process.Release(); err != nil {
		return
	}
}

func browserCommand(goos, link string) (string, []string, bool) {
	switch goos {
	case "darwin":
		return "open", []string{link}, true
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", link}, true
	case "linux", "freebsd", "netbsd", "openbsd":
		return "xdg-open", []string{link}, true
	}
	return "", nil, false
}
