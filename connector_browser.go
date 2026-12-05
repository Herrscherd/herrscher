package main

import (
	"context"
	"errors"
	"net/url"
	"os/exec"
	"runtime"
)

var errLinkNotHTTPS = errors.New("the sign in link is not an https address with a host")

func openBrowser(ctx context.Context, raw string) {
	link, err := httpsLink(raw)
	if err != nil {
		return
	}
	command := browserCommand(context.WithoutCancel(ctx), runtime.GOOS, link)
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

func browserCommand(ctx context.Context, goos string, link *url.URL) *exec.Cmd {
	switch goos {
	case "darwin":
		return exec.CommandContext(ctx, "open", link.String())
	case "windows":
		return exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", link.String())
	case "linux", "freebsd", "netbsd", "openbsd":
		return exec.CommandContext(ctx, "xdg-open", link.String())
	}
	return nil
}
