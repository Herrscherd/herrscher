package gitenv_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

type refusedCommand struct {
	name    string
	argv    func(repo, trap string) []string
	unknown bool
	key     string
	verb    string
}

func TestAliasKeysAndUnknownVerbsAreRefused(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	gitenvtest.Git(t, repo, "config", "alias.repofx", "fetch")
	cases := []refusedCommand{
		{
			name: "alias passed as an upload-pack option of fetch",
			argv: func(repo, trap string) []string {
				return []string{"-C", repo, "-c", "alias.fx=fetch", "fx", "--upload-pack=" + trap, "origin"}
			},
			key: "alias.fx", verb: "fx",
		},
		{
			name: "alias of push with a receive-pack key",
			argv: func(repo, trap string) []string {
				return []string{"-C", repo, "-c", "alias.psx=push", "-c", "remote.origin.receivepack=" + trap, "psx", "origin"}
			},
			key: "alias.psx", verb: "psx",
		},
		{
			name: "alias of clone with a hooks path",
			argv: func(repo, trap string) []string {
				return []string{"-C", repo, "-c", "alias.clx=clone", "clx", "-c", "core.hooksPath=" + trap, repo, filepath.Join(repo, "..", "dst")}
			},
			key: "alias.clx", verb: "clx",
		},
		{
			name: "alias shadowing a built-in command",
			argv: func(repo, trap string) []string {
				return []string{"-C", repo, "-c", "alias.status=!" + trap, "status", "--short"}
			},
			key: "alias.status", verb: "status",
		},
		{
			name: "alias set in the repository configuration",
			argv: func(repo, _ string) []string {
				return []string{"-C", repo, "repofx", "origin"}
			},
			unknown: true, verb: "repofx",
		},
		{
			name: "command that is not a built-in git command",
			argv: func(repo, _ string) []string {
				return []string{"-C", repo, "lfs", "install"}
			},
			unknown: true, verb: "lfs",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "fired")
			err := gitenv.Command(t.Context(), tc.argv(repo, trapScript(t, marker))...).Run()
			requireRefusedCommand(t, err, tc)
			requireNoRun(t, marker, tc.verb)
		})
	}
}

func requireRefusedCommand(t *testing.T, err error, tc refusedCommand) {
	t.Helper()
	if tc.unknown {
		var refusal gitenv.UnknownVerbError
		if !errors.As(err, &refusal) || refusal.Verb != tc.verb {
			t.Fatalf("Run = %v, want an UnknownVerbError for %s", err, tc.verb)
		}
		return
	}
	requireCommandConfigRefusal(t, err, tc.key, tc.verb)
}

func TestGrepRefusesEveryOpenFilesInPagerForm(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	marker := filepath.Join(t.TempDir(), "fired")
	trap := trapScript(t, marker)
	forms := [][]string{
		{"-O" + trap, "tre"},
		{"-O", trap, "tre"},
		{"-nO" + trap, "tre"},
		{"--open-files-in-pager=" + trap, "tre"},
		{"--open-files-in-pager", trap, "tre"},
	}
	for _, form := range forms {
		t.Run(strings.Join(form, " "), func(t *testing.T) {
			err := gitenv.Command(t.Context(), append([]string{"-C", repo, "grep"}, form...)...).Run()
			var refusal gitenv.ProgramOptionRefusalError
			if !errors.As(err, &refusal) {
				t.Fatalf("Run = %v, want a ProgramOptionRefusalError", err)
			}
			requireNoRun(t, marker, "grep")
		})
	}
}

func TestRawGitRunsTheOpenFilesPagerOnGrep(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	marker := filepath.Join(t.TempDir(), "fired")
	rawGit(t, repo, "grep", "-O"+trapScript(t, marker), "tre")
	if !fired(marker) {
		t.Fatal("control: raw git did not run the program of grep -O")
	}
}

func TestCommandsDoNotRunTheDefaultHooksDirectory(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	marker := filepath.Join(t.TempDir(), "fired")
	hook := filepath.Join(repo, ".git", "hooks", "pre-commit")
	writeFixture(t, hook, "#!/bin/sh\necho fired >> '"+marker+"'\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	rawGit(t, repo, "commit", "-q", "--allow-empty", "-m", "control")
	if !fired(marker) {
		t.Fatal("control: raw git did not run the pre-commit hook of the default directory")
	}
	removeMarker(t, marker)
	runHardened(t, repo, marker, []string{"commit", "-q", "--allow-empty", "-m", "hardened"})
}

func TestExtendRefusesEnvironmentConfigThatRunsAProgram(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	for _, key := range programKeys() {
		probe := newProgramProbe(t, key)
		t.Run(key, func(t *testing.T) {
			cmd := gitenv.Command(t.Context(), "-C", repo, "status", "--porcelain")
			gitenv.Extend(cmd, []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=" + key, "GIT_CONFIG_VALUE_0=" + probe.value})
			err := cmd.Run()
			var refusal gitenv.EnvironmentConfigRefusalError
			if !errors.As(err, &refusal) || refusal.Key != key {
				t.Fatalf("Run = %v, want an EnvironmentConfigRefusalError for %s", err, key)
			}
			requireNoRun(t, probe.marker, key)
		})
	}
}

func TestExtendRefusesAConfigParametersVariable(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	cmd := gitenv.Command(t.Context(), "-C", repo, "status", "--porcelain")
	gitenv.Extend(cmd, []string{"GIT_CONFIG_PARAMETERS='core.pager=/bin/false'"})
	var refusal gitenv.EnvironmentConfigRefusalError
	if err := cmd.Run(); !errors.As(err, &refusal) || refusal.Key != "GIT_CONFIG_PARAMETERS" {
		t.Fatalf("Run = %v, want an EnvironmentConfigRefusalError for GIT_CONFIG_PARAMETERS", err)
	}
}

func TestExtendKeepsAnOrdinaryEnvironmentKey(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	cmd := gitenv.Command(t.Context(), "-C", repo, "status", "--porcelain")
	gitenv.Extend(cmd, []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=user.name", "GIT_CONFIG_VALUE_0=fixture"})
	requireOutcome(t, cmd, "")
}

func TestCloneRefusesTheUploadPackKeyOnTheCommandLine(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	marker := filepath.Join(t.TempDir(), "fired")
	dest := filepath.Join(t.TempDir(), "dst")
	err := gitenv.Command(t.Context(), "clone", "-q", "-c", "remote.origin.uploadpack="+trapScript(t, marker), repo, dest).Run()
	var refusal gitenv.ConfigRefusalError
	if !errors.As(err, &refusal) || refusal.Key != "remote.origin.uploadpack" {
		t.Fatalf("Run = %v, want a ConfigRefusalError for remote.origin.uploadpack", err)
	}
	requireNoRun(t, marker, "clone")
}
