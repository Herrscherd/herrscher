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

const programKeyProbeVariable = "HERRSCHER_PROGRAM_KEY_PROBE"

func programKeys() []string {
	return []string{
		"core.fsmonitor", "core.sshCommand", "core.editor", "core.pager", "pager.log", "sequence.editor",
		"diff.external", "diff.probe.textconv", "diff.probe.command", "merge.probe.driver",
		"filter.probe.clean", "filter.probe.smudge", "filter.probe.process", "credential.helper",
		"core.askPass", "gpg.program", "gpg.ssh.program", "core.hooksPath", "uploadpack.packObjectsHook",
		"alias.probe", "browser.probe.cmd", "man.viewer", "man.probe.path", "web.browser", "help.browser",
		"help.format", "instaweb.browser", "difftool.probe.cmd", "mergetool.probe.cmd", "diff.tool",
		"merge.tool", "interactive.difffilter",
		"hook.probe.command", "gpg.x509.program", "gpg.ssh.defaultKeyCommand", "core.alternateRefsCommand",
		"sendemail.sendmailcmd", "sendemail.probe.sendmailcmd",
	}
}

func ordinaryVerbs() [][]string {
	return [][]string{
		{"status", "--porcelain"},
		{"diff"},
		{"log", "-1"},
		{"ls-files"},
		{"add", "--dry-run", "f.txt"},
		{"commit", "--allow-empty", "-m", "refused"},
		{"grep", "tre"},
	}
}

type configForm struct {
	name     string
	argv     []string
	attached bool
}

func configForms(key, value string) []configForm {
	pair := key + "=" + value
	variableSpec := key + "=" + programKeyProbeVariable
	return []configForm{
		{"-c separated", []string{"-c", pair}, false},
		{"-c attached", []string{"-c" + pair}, true},
		{"--config=", []string{"--config=" + pair}, false},
		{"--config separated", []string{"--config", pair}, false},
		{"--config-env=", []string{"--config-env=" + variableSpec}, false},
		{"--config-env separated", []string{"--config-env", variableSpec}, false},
	}
}

type programProbe struct {
	key    string
	value  string
	marker string
}

func newProgramProbe(t *testing.T, key string) programProbe {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "fired")
	value := programKeyValue(key, trapScript(t, marker))
	t.Setenv(programKeyProbeVariable, value)
	return programProbe{key: key, value: value, marker: marker}
}

func programKeyValue(key, program string) string {
	if strings.HasPrefix(strings.ToLower(key), "alias.") {
		return "!" + program
	}
	return program
}

func TestOrdinaryVerbsRefuseEveryProgramKeyOnTheCommandLine(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	for _, verb := range ordinaryVerbs() {
		for _, key := range programKeys() {
			probe := newProgramProbe(t, key)
			for _, form := range configForms(key, probe.value) {
				t.Run(verb[0]+" "+key+" "+form.name, func(t *testing.T) {
					requireOrdinaryVerbRefusal(t, repo, verb, form, probe)
				})
			}
		}
	}
}

func requireOrdinaryVerbRefusal(t *testing.T, repo string, verb []string, form configForm, probe programProbe) {
	t.Helper()
	argv := append([]string{"-C", repo}, form.argv...)
	err := gitenv.Command(t.Context(), append(argv, verb...)...).Run()
	if form.attached {
		requireUnknownGlobal(t, err, form.argv[0])
	} else {
		requireCommandConfigRefusal(t, err, probe.key, verb[0])
	}
	requireNoRun(t, probe.marker, verb[0])
}

func TestCloneRefusesEveryProgramKeyBeforeAndAfterTheVerb(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	for _, key := range programKeys() {
		probe := newProgramProbe(t, key)
		for _, form := range configForms(key, probe.value) {
			t.Run("before "+key+" "+form.name, func(t *testing.T) {
				argv := append(append([]string{}, form.argv...), "clone", "origin", filepath.Join(t.TempDir(), "dest"))
				requireCloneRefusal(t, argv, form, probe)
			})
			t.Run("after "+key+" "+form.name, func(t *testing.T) {
				argv := append([]string{"clone"}, form.argv...)
				argv = append(argv, "origin", filepath.Join(t.TempDir(), "dest"))
				err := gitenv.Command(t.Context(), argv...).Run()
				requireConfigRefusal(t, err, probe.key)
				requireNoRun(t, probe.marker, "clone")
			})
		}
	}
}

func requireCloneRefusal(t *testing.T, argv []string, form configForm, probe programProbe) {
	t.Helper()
	err := gitenv.Command(t.Context(), argv...).Run()
	if form.attached {
		requireUnknownGlobal(t, err, form.argv[0])
	} else {
		requireConfigRefusal(t, err, probe.key)
	}
	requireNoRun(t, probe.marker, "clone")
}

func requireCommandConfigRefusal(t *testing.T, err error, key, verb string) {
	t.Helper()
	var refusal gitenv.CommandConfigRefusalError
	if !errors.As(err, &refusal) || refusal.Key != key || refusal.Verb != verb {
		t.Fatalf("Run = %v, want a CommandConfigRefusalError for %s on %s", err, key, verb)
	}
}

func requireUnknownGlobal(t *testing.T, err error, option string) {
	t.Helper()
	var unknown gitenv.UnknownGlobalOptionError
	if !errors.As(err, &unknown) || unknown.Option != option {
		t.Fatalf("Run = %v, want an UnknownGlobalOptionError for %s", err, option)
	}
}

func requireConfigRefusal(t *testing.T, err error, key string) {
	t.Helper()
	var refusal gitenv.ConfigRefusalError
	if !errors.As(err, &refusal) || refusal.Key != key {
		t.Fatalf("clone Run = %v, want a ConfigRefusalError for %s", err, key)
	}
}

func requireNoRun(t *testing.T, marker, verb string) {
	t.Helper()
	if fired(marker) {
		t.Fatalf("%s ran the program the refused key sets", verb)
	}
}

func TestRawGitRunsTheFsmonitorProgramOnStatus(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	marker := filepath.Join(t.TempDir(), "fired")
	rawGit(t, repo, "-c", "core.fsmonitor="+trapScript(t, marker), "status", "--porcelain")
	if !fired(marker) {
		t.Fatal("control: raw git did not run core.fsmonitor on status")
	}
}

func TestOrdinaryVerbsKeepAnOrdinaryCommandLineKey(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	t.Setenv("HERRSCHER_ORDINARY_KEY_PROBE", "fixture")
	for _, verb := range ordinaryVerbs() {
		for _, argv := range [][]string{
			{"-c", "user.name=fixture"},
			{"--config-env", "user.name=HERRSCHER_ORDINARY_KEY_PROBE"},
		} {
			full := append([]string{"-C", repo}, argv...)
			full = append(full, verb...)
			t.Run(verb[0]+" "+strings.Join(argv, " "), func(t *testing.T) {
				requireOutcome(t, gitenv.Command(t.Context(), full...), "")
			})
		}
	}
}

func TestConfiguredVerbsDoNotRunALocalHooksPath(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	marker := filepath.Join(t.TempDir(), "fired")
	hooks := t.TempDir()
	writeFixture(t, filepath.Join(hooks, "pre-commit"), "#!/bin/sh\necho fired >> '"+marker+"'\n")
	if err := os.Chmod(filepath.Join(hooks, "pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, repo, "config", "core.hooksPath", hooks)
	rawGit(t, repo, "commit", "-q", "--allow-empty", "-m", "control")
	if !fired(marker) {
		t.Fatal("control: raw git did not run the hook of core.hooksPath")
	}
	removeMarker(t, marker)
	runHardened(t, repo, marker, []string{"commit", "-q", "--allow-empty", "-m", "hardened"})
}
