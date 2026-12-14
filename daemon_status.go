package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/host"
)

const (
	daemonStartTimeout = 15 * time.Second
	daemonPollInterval = 100 * time.Millisecond
	daemonLogFile      = "serve.log"
	daemonServeVerb    = "serve"
)

var errDaemonExited = errors.New("the daemon process exited before taking the state lock")

func runDaemonStatus(ctx context.Context, messages *clitext.Messages, hostMessages *host.Messages, mayStart bool) error {
	lang := config.ClientLanguage()
	statePath := host.DefaultStatePath()
	running, err := daemonRunning(hostMessages, statePath)
	if err != nil {
		return hostMessages.Localize(messages, lang, err)
	}
	key := clitext.Key(clitext.BareDaemonRunning)
	if !running {
		if !mayStart {
			return usageExit(messages)
		}
		if startErr := startDaemon(ctx, messages, hostMessages, lang, statePath); startErr != nil {
			return startErr
		}
		key = clitext.Key(clitext.BareDaemonStarted)
	}
	_, err = fmt.Fprintln(os.Stdout, render(messages, lang, key, clitext.Params{clitext.ParamCommand: helpCommand()}))
	return err
}

func usageExit(messages *clitext.Messages) error {
	if err := usage(messages, config.ClientLanguage()); err != nil {
		return err
	}
	return exitStatusError{code: exitUsage}
}

func daemonRunning(hostMessages *host.Messages, statePath string) (bool, error) {
	unlock, err := host.LockState(hostMessages, statePath)
	if err == nil {
		unlock()
		return false, nil
	}
	if host.IsStateLockHeld(err) {
		return true, nil
	}
	return false, err
}

func startDaemon(ctx context.Context, messages *clitext.Messages, hostMessages *host.Messages, lang i18n.Language, statePath string) error {
	logPath := filepath.Join(filepath.Dir(statePath), daemonLogFile)
	failure := clitext.Params{clitext.ParamPath: logPath}
	logFile, err := os.OpenFile(filepath.Clean(logPath), os.O_CREATE|os.O_WRONLY|os.O_APPEND, modeSecret)
	if err != nil {
		failure[clitext.ParamErr] = err.Error()
		return renderError(messages, lang, err, clitext.BareDaemonStartFailed, failure)
	}
	exited, err := launchDaemon(ctx, logFile)
	closeErr := logFile.Close()
	if err != nil {
		failure[clitext.ParamErr] = err.Error()
		return renderError(messages, lang, errors.Join(err, closeErr), clitext.BareDaemonStartFailed, failure)
	}
	return awaitDaemon(ctx, messages, hostMessages, lang, statePath, logPath, exited)
}

func launchDaemon(ctx context.Context, logFile *os.File) (<-chan error, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(context.WithoutCancel(ctx), executable, daemonServeVerb)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.Env = append(os.Environ(), daemonLogEnv+"=1")
	cmd.SysProcAttr = detachedProcess()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		if err == nil {
			err = errDaemonExited
		}
		exited <- err
	}()
	return exited, nil
}

func awaitDaemon(ctx context.Context, messages *clitext.Messages, hostMessages *host.Messages, lang i18n.Language, statePath, logPath string, exited <-chan error) error {
	deadline := time.NewTimer(daemonStartTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(daemonPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-exited:
			return renderError(messages, lang, err, clitext.BareDaemonStartFailed, clitext.Params{clitext.ParamErr: err.Error(), clitext.ParamPath: logPath})
		case <-deadline.C:
			return renderError(messages, lang, errDaemonExited, clitext.BareDaemonStartTimeout, clitext.Params{clitext.ParamWait: daemonStartTimeout.String(), clitext.ParamPath: logPath})
		case <-ticker.C:
			running, err := daemonRunning(hostMessages, statePath)
			if err != nil {
				return hostMessages.Localize(messages, lang, err)
			}
			if running {
				return nil
			}
		}
	}
}

func helpCommand() string {
	return commandName() + " --help"
}
