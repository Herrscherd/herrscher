package gitenv_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

type spelling struct {
	name   string
	option string
	argv   func(script string) []string
}

func attached(option string) spelling {
	return spelling{name: option + "=", option: option, argv: func(script string) []string { return []string{option + "=" + script} }}
}

func separate(option string) spelling {
	return spelling{name: option + " SEP", option: option, argv: func(script string) []string { return []string{option, script} }}
}

func abbreviated(typed string) spelling {
	return spelling{name: typed + "=", option: typed, argv: func(script string) []string { return []string{typed + "=" + script} }}
}

func requireProgramOptionRefused(t *testing.T, repo, marker string, sp spelling, args ...string) {
	t.Helper()
	requireRawFires(t, repo, marker, args...)
	requireProgramOptionRefusal(t, repo, marker, sp, args...)
}

func requireProgramOptionRefusal(t *testing.T, repo, marker string, sp spelling, args ...string) {
	t.Helper()
	var refusal gitenv.ProgramOptionRefusalError
	err := gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...).Run()
	if !errors.As(err, &refusal) || refusal.Option != sp.option {
		t.Fatalf("git %s = %v, want a ProgramOptionRefusalError for %s", strings.Join(args, " "), err, sp.option)
	}
	if fired(marker) {
		t.Fatalf("git %s ran the program named by the option", strings.Join(args, " "))
	}
}

func TestArchiveRefusesTheExecOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	for _, sp := range []spelling{attached("--exec"), separate("--exec")} {
		t.Run(sp.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "fired")
			args := append([]string{"archive", "--remote=origin"}, sp.argv(firingScript(t, marker))...)
			args = append(args, "--format=tar", "HEAD")
			requireProgramOptionRefused(t, clone, marker, sp, args...)
		})
	}
}

func TestFetchPackRefusesTheUploadPackOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	sp := attached("--upload-pack")
	t.Run(sp.name, func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "fired")
		args := append([]string{"fetch-pack"}, sp.argv(firingScript(t, marker))...)
		args = append(args, "origin")
		requireProgramOptionRefused(t, clone, marker, sp, args...)
	})
}

func TestFetchPackRefusesTheExecOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	sp := attached("--exec")
	t.Run(sp.name, func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "fired")
		args := append([]string{"fetch-pack"}, sp.argv(firingScript(t, marker))...)
		args = append(args, "origin")
		requireProgramOptionRefused(t, clone, marker, sp, args...)
	})
}

func TestSendPackRefusesTheReceivePackOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	for _, sp := range []spelling{attached("--receive-pack"), separate("--receive-pack"), attached("--rec"), separate("--rec")} {
		t.Run(sp.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "fired")
			args := append([]string{"send-pack"}, sp.argv(firingScript(t, marker))...)
			args = append(args, origin)
			requireProgramOptionRefused(t, clone, marker, sp, args...)
		})
	}
}

func TestSendPackRefusesTheExecOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	for _, sp := range []spelling{attached("--exec"), separate("--exec")} {
		t.Run(sp.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "fired")
			args := append([]string{"send-pack"}, sp.argv(firingScript(t, marker))...)
			args = append(args, origin)
			requireProgramOptionRefused(t, clone, marker, sp, args...)
		})
	}
}

func TestAbbreviatedProgramOptionsAreRefusedByGitenv(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	cases := []struct {
		verb []string
		sp   spelling
	}{
		{[]string{"archive", "--remote=origin"}, abbreviated("--exe")},
		{[]string{"archive", "--remote=origin"}, abbreviated("--ex")},
		{[]string{"send-pack"}, abbreviated("--ex")},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.verb, " ")+" "+tc.sp.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "fired")
			args := append([]string{}, tc.verb...)
			args = append(args, tc.sp.argv(firingScript(t, marker))...)
			if tc.verb[0] == "send-pack" {
				args = append(args, origin)
			} else {
				args = append(args, "--format=tar", "HEAD")
			}
			requireProgramOptionRefusal(t, clone, marker, tc.sp, args...)
		})
	}
}

func TestUploadArchiveConfigOnTheCommandLineIsRefused(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	script := firingScript(t, marker)
	cmd := gitenv.Command(t.Context(), "-C", clone, "-c", "remote.origin.uploadarchive="+script, "archive", "--remote=origin", "--format=tar", "HEAD")
	requireRefusal(t, cmd, "remote.origin.uploadarchive")
	if fired(marker) {
		t.Fatal("archive ran the uploadarchive program of the command line")
	}
}

func TestUploadArchiveOfTheRepoIsRefused(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	script := firingScript(t, marker)
	gitenvtest.Git(t, clone, "config", "remote.origin.uploadarchive", script)
	requireRefusal(t, gitenv.Command(t.Context(), "-C", clone, "archive", "--remote=origin", "--format=tar", "HEAD"), "uploadarchive")
	if fired(marker) {
		t.Fatal("archive ran the uploadarchive program of the repo")
	}
}

func TestArchiveRemoteWithoutProgramOptionStillWorks(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "archive", "--remote=origin", "--format=tar", "HEAD"), "")
}

func TestSendPackDryRunWithoutProgramOptionStillWorks(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "send-pack", "--dry-run", "--all", origin), "")
}

func TestExecPathGlobalOptionIsRefusedForEveryVerb(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	sp := spelling{name: "--exec-path=", option: "--exec-path"}
	cases := []struct {
		name   string
		helper string
		verb   []string
		raw    bool
	}{
		{name: "archive", helper: "git-upload-archive", verb: []string{"archive", "--remote=origin", "--format=tar", "HEAD"}, raw: true},
		{name: "fetch-pack", helper: "git-upload-pack", verb: []string{"fetch-pack", origin}, raw: true},
		{name: "status", helper: "git-upload-pack", verb: []string{"status"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "fired")
			execPath := execPathWithHelper(t, tc.helper, marker)
			args := append([]string{"--exec-path=" + execPath}, tc.verb...)
			if tc.raw {
				requireRawFires(t, clone, marker, args...)
			}
			requireProgramOptionRefusal(t, clone, marker, sp, args...)
		})
	}
}

func execPathWithHelper(t *testing.T, helper, marker string) string {
	t.Helper()
	dir := t.TempDir()
	writeExecutable(t, filepath.Join(dir, helper), "#!/bin/sh\necho fired >> '"+marker+"'\nexit 1\n")
	return dir
}
