package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/attach"
	"github.com/Herrscherd/herrscher/core/host"
)

func runAttached(ctx context.Context, frontend attach.Frontend, req attach.Request, statePath string) error {
	req.Captured = func(run func() error) error {
		return withClientLog(req.Log, clientLogPath(statePath), run)
	}
	req.Launch = func(ctx context.Context, name string) []string {
		return attachedLaunch(ctx, statePath, name)
	}
	return frontend.Attach(ctx, req)
}

func clientLogPath(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), "client.log")
}

const maxLogFileBytes = 1 << 20

func withClientLog(log *slog.Logger, path string, run func() error) error {
	if err := rotateClientLog(path); err != nil {
		log.Warn("client log rotation failed, appending to the current file", "path", path, "err", err)
	}
	restore, err := redirectStderrCapped(path, maxLogFileBytes)
	if err != nil {
		log.Warn("client log unavailable, stderr stays on the terminal", "path", path, "err", err)
		return run()
	}
	return errors.Join(run(), restore())
}

func rotateClientLog(path string) error {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Size() <= maxLogFileBytes {
		return nil
	}
	return os.Rename(path, path+".1")
}

func attachedLaunch(ctx context.Context, statePath, name string) []string {
	argv := append(createTaskSession(ctx, name), "--shared")
	dir, err := os.Getwd()
	if err != nil {
		return argv
	}
	if project := host.LaunchProject(ctx, statePath, dir); project != "" {
		argv = append(argv, "--project", project)
	}
	return argv
}
