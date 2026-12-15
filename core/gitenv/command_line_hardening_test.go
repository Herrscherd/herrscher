package gitenv_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func configSpellings(pair string) [][]string {
	return [][]string{
		{"-c", pair},
		{"-c" + pair},
		{"--config=" + pair},
		{"--config", pair},
		{"--confi", pair},
	}
}

func TestTransportVerbsRefuseATransportKeyOnTheCommandLine(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	verbs := [][]string{{"fetch"}, {"pull"}, {"ls-remote", "origin"}, {"push", "origin", "main"}}
	keys := []string{"remote.origin.uploadpack", "REMOTE.ORIGIN.UPLOADPACK", "core.gitProxy", "core.sshCommand", "core.hooksPath", "protocol.file.allow"}
	for _, verb := range verbs {
		for _, key := range keys {
			for _, spelling := range configSpellings(key + "=x") {
				t.Run(verb[0]+" "+strings.Join(spelling, " "), func(t *testing.T) {
					argv := append([]string{"-C", clone}, spelling...)
					argv = append(argv, verb...)
					requireRefusal(t, gitenv.Command(t.Context(), argv...), key)
				})
			}
		}
	}
}

func TestTransportVerbsSeeThroughGlobalOptionsThatTakeASeparateValue(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	globals := [][]string{
		{"--attr-source", "config"},
		{"--config-env", "a=ENV"},
		{"--shallow-file", "config"},
	}
	for _, global := range globals {
		t.Run(global[0], func(t *testing.T) {
			argv := append([]string{"-C", clone}, global...)
			argv = append(argv, "-c", "remote.origin.uploadpack=x", "fetch", "origin")
			requireRefusal(t, gitenv.Command(t.Context(), argv...), "remote.origin.uploadpack")
		})
	}
}

func TestCommandRefusesAGlobalOptionItDoesNotKnow(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	var unknown gitenv.UnknownGlobalOptionError
	err := gitenv.Command(t.Context(), "-C", clone, "--future-opt", "config", "-c", "remote.origin.uploadpack=x", "fetch", "origin").Run()
	if !errors.As(err, &unknown) || unknown.Option != "--future-opt" {
		t.Fatalf("Run = %v, want an UnknownGlobalOptionError for --future-opt", err)
	}
}

func TestCommandRefusesAnAttachedShortConfigOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	for _, option := range []string{"-c=remote.origin.uploadpack=x", "-cremote.origin.uploadpack=x"} {
		var unknown gitenv.UnknownGlobalOptionError
		err := gitenv.Command(t.Context(), "-C", clone, option, "fetch", "origin").Run()
		if !errors.As(err, &unknown) || unknown.Option != option {
			t.Fatalf("Run with %s = %v, want an UnknownGlobalOptionError", option, err)
		}
	}
}

func TestCloneRefusesAnAttachedShortConfigOptionAfterTheVerb(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, _ := originAndClone(t)
	requireRefusal(t, gitenv.Command(t.Context(), "clone", "-c=core.hooksPath=/hooks", origin, filepath.Join(t.TempDir(), "dest")), "core.hooksPath")
}

func TestPushRefusesTheReceivePackKeyOnTheCommandLineOnly(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	for _, spelling := range configSpellings("remote.origin.receivepack=x") {
		argv := append([]string{"-C", clone}, spelling...)
		requireRefusal(t, gitenv.Command(t.Context(), append(argv, "push", "origin", "main")...), "remote.origin.receivepack")
	}
	output, err := gitenv.Command(t.Context(), "-C", clone, "-c", "remote.origin.receivepack=x", "fetch").CombinedOutput()
	if err != nil {
		t.Fatalf("fetch failed: %v: %s", err, output)
	}
	if strings.Contains(string(output), "refused") {
		t.Fatalf("fetch refused a receivepack key it never runs: %s", output)
	}
}

func TestTransportVerbKeepsACommandLineOptionThatSetsNoTransportKey(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	advanceOrigin(t, origin, "two")
	requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "-c", "user.name=fixture", "fetch"), "")
}

func TestTransportVerbsRefuseAProgramOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	cases := []struct {
		verb   []string
		option []string
		key    string
	}{
		{[]string{"fetch"}, []string{"--upload-pack=x"}, "--upload-pack"},
		{[]string{"fetch"}, []string{"--upload-pack", "x"}, "--upload-pack"},
		{[]string{"fetch"}, []string{"--upl=x"}, "--upl"},
		{[]string{"fetch"}, []string{"--receive-pack=x"}, "--receive-pack"},
		{[]string{"pull"}, []string{"--upload-pack=x"}, "--upload-pack"},
		{[]string{"ls-remote", "origin"}, []string{"--upload-pack=x"}, "--upload-pack"},
		{[]string{"ls-remote", "origin"}, []string{"--receive-pack", "x"}, "--receive-pack"},
		{[]string{"push", "origin", "main"}, []string{"--receive-pack=x"}, "--receive-pack"},
		{[]string{"push", "origin", "main"}, []string{"--exec=x"}, "--exec"},
		{[]string{"push", "origin", "main"}, []string{"--upload-pack=x"}, "--upload-pack"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(append(tc.verb, tc.option...), " "), func(t *testing.T) {
			argv := append([]string{"-C", clone}, tc.verb...)
			requireRefusal(t, gitenv.Command(t.Context(), append(argv, tc.option...)...), tc.key)
		})
	}
}

func TestCloneRefusesATemplateOrAnUploadPackOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	missing := filepath.Join(t.TempDir(), "missing")
	cases := []struct {
		name   string
		option []string
		key    string
	}{
		{"template joined", []string{"--template=" + missing}, "--template"},
		{"template apart", []string{"--template", missing}, "--template"},
		{"template abbreviated", []string{"--templ=" + missing}, "--templ"},
		{"upload-pack joined", []string{"--upload-pack=x"}, "--upload-pack"},
		{"upload-pack apart", []string{"--upload-pack", "x"}, "--upload-pack"},
		{"upload-pack abbreviated", []string{"--upl=x"}, "--upl"},
		{"short u apart", []string{"-u", "x"}, "-u"},
		{"short u attached", []string{"-ux"}, "-u"},
		{"short u clustered", []string{"-qux"}, "-u"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argv := append([]string{"clone"}, tc.option...)
			argv = append(argv, origin, filepath.Join(t.TempDir(), "clone"))
			requireRefusal(t, gitenv.Command(t.Context(), argv...), tc.key)
		})
	}
}

func TestCloneKeepsAShortOptionThatIsNotUploadPack(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	requireOutcome(t, gitenv.Command(t.Context(), "clone", "-q", "-b", "main", origin, filepath.Join(t.TempDir(), "clone")), "")
}

func TestInheritedTransportEnvironmentDoesNotSteerTransport(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	script := filepath.Join(t.TempDir(), "upload.sh")
	writeExecutable(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\nexec git-upload-pack \"$@\"\n")
	cases := []struct {
		name string
		set  func(t *testing.T)
	}{
		{"GIT_CONFIG_PARAMETERS", func(t *testing.T) {
			t.Helper()
			t.Setenv("GIT_CONFIG_PARAMETERS", "'remote.origin.uploadpack'='"+script+"'")
		}},
		{"GIT_CONFIG_COUNT", func(t *testing.T) {
			t.Helper()
			t.Setenv("GIT_CONFIG_COUNT", "1")
			t.Setenv("GIT_CONFIG_KEY_0", "remote.origin.uploadpack")
			t.Setenv("GIT_CONFIG_VALUE_0", script)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.set(t)
			advanceOrigin(t, origin, "two")
			rawGit(t, clone, "fetch")
			if !fired(marker) {
				t.Fatal("control: raw git fetch did not run the upload-pack the environment sets")
			}
			removeMarker(t, marker)
			advanceOrigin(t, origin, "tre")
			requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "fetch"), "")
			if fired(marker) {
				t.Fatal("git fetch ran the upload-pack the inherited environment sets")
			}
		})
	}
}

func TestRefuseCloneOriginRefusesAnOriginThatIsAnOption(t *testing.T) {
	err := gitenv.RefuseCloneOrigin("-oProxyCommand=x")
	var refusal gitenv.OriginRefusalError
	if !errors.As(err, &refusal) || refusal.Origin != "-oProxyCommand=x" {
		t.Fatalf("RefuseCloneOrigin = %v, want an OriginRefusalError", err)
	}
	for _, origin := range []string{"/srv/repo", "ssh://host/repo", "host:repo", "file:///x", "repo-name"} {
		if err := gitenv.RefuseCloneOrigin(origin); err != nil {
			t.Fatalf("RefuseCloneOrigin(%q) = %v, want nil", origin, err)
		}
	}
}
