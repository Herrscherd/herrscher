//go:build e2e && linux

package e2e_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/e2e/vendortest"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"claude": func() {
			os.Exit(vendortest.Claude(os.Args[1:], vendortest.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}, vendortest.FilesFrom(os.Getenv)))
		},
		"agent": func() {
			os.Exit(vendortest.Cursor(os.Args[1:], vendortest.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}, vendortest.FilesFrom(os.Getenv)))
		},
		"agy": func() {
			os.Exit(vendortest.Antigravity(os.Args[1:], vendortest.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}, vendortest.FilesFrom(os.Getenv)))
		},
		"codex": func() {
			os.Exit(vendortest.Codex(os.Args[1:], vendortest.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}, vendortest.FilesFrom(os.Getenv)))
		},
		"grok": func() {
			os.Exit(vendortest.Grok(os.Args[1:], vendortest.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}, vendortest.FilesFrom(os.Getenv)))
		},
	})
}

func TestScenarios(t *testing.T) {
	binDir := buildHerrscher(t)
	testscript.Run(t, testscript.Params{
		Dir:                 filepath.Join("testdata", "scenarios"),
		RequireExplicitExec: true,
		Setup: func(env *testscript.Env) error {
			return isolate(env, binDir)
		},
		Cmds: map[string]func(*testscript.TestScript, bool, []string){
			"waitdaemon":     waitDaemon,
			"waitlog":        waitLog,
			"waitapproval":   waitApproval,
			"descendantgone": descendantGone,
			"instancegone":   instanceGone,
			"sessionrunning": sessionRunning,
			"sessionstopped": sessionStopped,
			"sessionsocket":  sessionSocket,
		},
	})
}

func buildHerrscher(tb testing.TB) string {
	tb.Helper()
	binDir := tb.TempDir()
	binary := filepath.Join(binDir, herrscherBinary)
	build := exec.CommandContext(tb.Context(), "go", "build", "-tags", "e2e", "-o", binary, ".")
	build.Dir = ".."
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		tb.Fatalf("go build herrscher: %v\n%s", err, out)
	}
	if err := writeShim(binDir); err != nil {
		tb.Fatal(err)
	}
	return binDir
}

func writeShim(dir string) error {
	script := fmt.Sprintf("#!/usr/bin/env bash\nexec \"$(dirname \"$0\")/%s-$%s/herrscher\" \"$@\"\n", instanceDirPrefix, instanceEnv)
	return os.WriteFile(filepath.Join(dir, "herrscher"), []byte(script), 0o700)
}

func placeInstanceBinary(dir, instance, target string) error {
	instanceDir := filepath.Join(dir, instanceDirPrefix+"-"+instance)
	if err := os.MkdirAll(instanceDir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(instanceDir, "herrscher")
	if linkErr := os.Link(target, path); linkErr == nil {
		return nil
	}
	content, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o700)
}

const (
	herrscherBinary   = "herrscher-bin"
	instanceEnv       = "HERRSCHER_INSTANCE_ID"
	instanceDirPrefix = "e2e-instance"
)

func isolate(env *testscript.Env, binDir string) error {
	instance, err := newInstanceID()
	if err != nil {
		return err
	}
	if placeErr := placeInstanceBinary(binDir, instance, filepath.Join(binDir, herrscherBinary)); placeErr != nil {
		return placeErr
	}
	root, err := scenarioRuntimeRoot(env)
	if err != nil {
		return err
	}
	home := filepath.Join(env.WorkDir, "home")
	repo := filepath.Join(env.WorkDir, "repo")
	for _, dir := range []string{home, repo} {
		if mkErr := os.MkdirAll(dir, 0o700); mkErr != nil {
			return mkErr
		}
	}
	files := vendortest.Files{
		Script: filepath.Join(env.WorkDir, "claude.script"),
		Log:    filepath.Join(env.WorkDir, "claude.log"),
		Turns:  filepath.Join(env.WorkDir, "claude.turns"),
	}
	vars := append([]string{
		"HOME=" + home,
		"PATH=" + binDir + string(os.PathListSeparator) + env.Getenv("PATH"),
		"LANG=C.UTF-8",
		instanceEnv + "=" + instance,
		"HERRSCHER_MODELS_DISCOVER=none",
		"HERRSCHER_BACKEND=claude",
		"GIT_AUTHOR_NAME=e2e", "GIT_AUTHOR_EMAIL=e2e@example.invalid",
		"GIT_COMMITTER_NAME=e2e", "GIT_COMMITTER_EMAIL=e2e@example.invalid",
		"INSTANCE=" + instance,
		"REPO=" + repo,
		runtimeRootEnv + "=" + root,
	}, files.Environ()...)
	proxy, listener, err := startUsageProxy(env.WorkDir)
	if err != nil {
		return fmt.Errorf("start the usage proxy: %w", err)
	}
	stopUsageProxy(env, proxy, listener)
	vars = append(vars, usageProxyEnv(proxy)...)
	for _, pair := range vars {
		name, value, _ := strings.Cut(pair, "=")
		env.Setenv(name, value)
	}
	if out, err := gitenv.Command(context.Background(), "init", "-q", repo).CombinedOutput(); err != nil {
		return fmt.Errorf("git init: %w: %s", err, out)
	}
	env.Cd = repo
	before, snapshotErr := hashedEntries(root)
	if snapshotErr != nil {
		return snapshotErr
	}
	env.Defer(func() {
		if err := settle(root, instance, before); err != nil {
			env.T().Fatal(err)
		}
	})
	return nil
}

func scenarioRuntimeRoot(env *testscript.Env) (string, error) {
	root := filepath.Join(env.WorkDir, "run")
	if _, err := host.RuntimeAt(herrscherDir(root)); err != nil {
		short, mkErr := os.MkdirTemp("", "hsr")
		if mkErr != nil {
			return "", mkErr
		}
		env.Defer(func() {
			if rmErr := os.RemoveAll(short); rmErr != nil {
				env.T().Fatal(rmErr)
			}
		})
		root = short
	}
	if err := os.MkdirAll(userDirOf(root), 0o700); err != nil {
		return "", err
	}
	return root, nil
}

func userDirOf(root string) string {
	return filepath.Join(root, strconv.Itoa(os.Getuid()))
}

func herrscherDir(root string) string {
	return filepath.Join(userDirOf(root), "herrscher")
}
