package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/startupsecret"
	"github.com/Herrscherd/herrscher/internal/errwriter"
	"github.com/Herrscherd/herrscher/internal/testsupport/vaultstate"
)

const (
	reexecMarker         = "HERRSCHER_TEST_REEXEC"
	reexecAnnounceKey    = "0123456789abcdef0123456789abcdef"
	testRuntimeRootKey   = "HERRSCHER_TEST_RUNTIME_ROOT"
	serveEnvFileKey      = "HERRSCHER_TEST_SERVE_ENV_FILE"
	serveInstanceFlagKey = "HERRSCHER_TEST_SERVE_INSTANCE_FLAG"
	reexecBridge         = "bridge"
	reexecPluginHost     = "plugin-host"
)

func TestMain(m *testing.M) {
	switch os.Getenv(reexecMarker) {
	case "1":
		os.Exit(runStartupProbe())
	case "serve":
		os.Exit(runServeChild())
	case reexecPluginHost:
		os.Exit(runPluginHostChild())
	case reexecBridge:
		os.Exit(0)
	}
	cleanup, err := vaultstate.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	if cleanupErr := cleanup(); cleanupErr != nil {
		fmt.Fprintln(os.Stderr, cleanupErr)
		code = 1
	}
	os.Exit(code)
}

func runServeChild() int {
	layout, err := host.RuntimeAt(os.Getenv(testRuntimeRootKey))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	os.Args = []string{"herrscher", "serve", "--env-file", os.Getenv(serveEnvFileKey)}
	if flagged := os.Getenv(serveInstanceFlagKey); flagged != "" {
		os.Args = append(os.Args, "-instance", flagged)
	}
	return runWith(layout)
}

func runStartupProbe() int {
	layout, err := host.RuntimeAt(os.Getenv(testRuntimeRootKey))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	os.Args = []string{"herrscher", "help"}
	code := runWith(layout)
	_, present := os.LookupEnv("HERRSCHER_ANNOUNCE_KEY")
	captured := startupsecret.AnnounceKey.Value(startupsecret.AnnounceKeyVar) == reexecAnnounceKey
	out := errwriter.New(os.Stdout)
	out.Printf("\nstartup probe present=%t captured=%t\n", present, captured)
	return code
}

func TestRunHidesTheAnnounceKeyFromTheEnvironmentAfterCapturingIt(t *testing.T) {
	layout := testRuntime(t)
	envFile := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(envFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(t.Context(), os.Args[0])
	child.Env = append(
		os.Environ(),
		reexecMarker+"=1",
		testRuntimeRootKey+"="+layout.Dir(),
		"HERRSCHER_ANNOUNCE_KEY="+reexecAnnounceKey,
		"HERRSCHER_ENV_FILE="+envFile,
	)

	out, err := child.CombinedOutput()
	if err != nil {
		t.Fatalf("probe child failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "startup probe present=false captured=true") {
		t.Fatalf("the announce key must leave the environment and stay captured after runWith():\n%s", out)
	}
}
