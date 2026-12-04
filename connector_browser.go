package main

import (
	"errors"
	"net/url"
	"os/exec"
	"runtime"
)

var errLinkNotHTTPS = errors.New("the sign in link is not an https address with a host")

func openBrowser(raw string) {
	link, err := httpsLink(raw)
	if err != nil {
		return
	}
	command := browserCommand(runtime.GOOS, link)
	if command == nil {
		return
	}
	if err := command.Start(); err != nil {
		return
	}
	if err := command.Process.Release(); err != nil {
		return
	}
}

func httpsLink(raw string) (*url.URL, error) {
	link, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if link.Scheme != "https" || link.Host == "" {
		return nil, errLinkNotHTTPS
	}
	return link, nil
}

func browserCommand(goos string, link *url.URL) *exec.Cmd {
	switch goos {
	case "darwin":
		return exec.Command("open", link.String())
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", link.String())
	case "linux", "freebsd", "netbsd", "openbsd":
		return exec.Command("xdg-open", link.String())
	}
	return nil
}
