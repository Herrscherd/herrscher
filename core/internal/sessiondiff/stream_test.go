package sessiondiff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type inheritedVariableFixture struct {
	t       *testing.T
	session string
	other   string
	marker  string
}

type inheritedVariableCase struct {
	name  string
	args  []string
	setup func(f inheritedVariableFixture) map[string]string
}

func TestGitRawIgnoresInheritedRepositoryVariables(t *testing.T) {
	for _, tc := range inheritedVariableCases() {
		t.Run(tc.name, func(t *testing.T) {
			assertSessionReadIgnoresInheritedVariables(t, tc)
		})
	}
}

func assertSessionReadIgnoresInheritedVariables(t *testing.T, tc inheritedVariableCase) {
	t.Helper()
	f := newInheritedVariableFixture(t)
	variables := tc.setup(f)
	want := sessionGit(t, f.session, tc.args...)
	for name, value := range variables {
		t.Setenv(name, value)
	}

	got := sessionGit(t, f.session, tc.args...)
	if _, err := os.Stat(f.marker); err == nil {
		t.Fatal("an inherited git variable ran the fsmonitor hook in the session repository")
	}
	if got != want {
		t.Fatalf("git %v = %q, want the session repository's %q", tc.args, got, want)
	}
}

func newInheritedVariableFixture(t *testing.T) inheritedVariableFixture {
	t.Helper()
	other := newRepo(t)
	writeFile(t, filepath.Join(other, "b.txt"), "other\n")
	runGit(t, other, "add", "-A")
	runGit(t, other, "commit", "-q", "-m", "other")
	return inheritedVariableFixture{
		t:       t,
		session: newRepo(t),
		other:   other,
		marker:  filepath.Join(t.TempDir(), "hook-ran"),
	}
}

func sessionGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitRaw(t.Context(), dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func inheritedVariableCases() []inheritedVariableCase {
	return []inheritedVariableCase{
		{
			name: "GIT_DIR",
			args: []string{"rev-parse", "HEAD"},
			setup: func(f inheritedVariableFixture) map[string]string {
				return map[string]string{"GIT_DIR": filepath.Join(f.other, ".git")}
			},
		},
		{
			name: "GIT_WORK_TREE",
			args: []string{"status", "--porcelain"},
			setup: func(f inheritedVariableFixture) map[string]string {
				writeFile(f.t, filepath.Join(f.session, "a.txt"), "changed\n")
				return map[string]string{"GIT_WORK_TREE": f.other}
			},
		},
		{
			name: "GIT_INDEX_FILE",
			args: []string{"ls-files"},
			setup: func(f inheritedVariableFixture) map[string]string {
				return map[string]string{"GIT_INDEX_FILE": filepath.Join(f.other, ".git", "index")}
			},
		},
		{
			name: "GIT_REPLACE_REF_BASE",
			args: []string{"ls-tree", "--name-only", "HEAD"},
			setup: func(f inheritedVariableFixture) map[string]string {
				base := runGitTrimmed(f.t, f.session, "rev-parse", "HEAD")
				writeFile(f.t, filepath.Join(f.session, "b.txt"), "alternative\n")
				runGit(f.t, f.session, "add", "-A")
				runGit(f.t, f.session, "commit", "-q", "-m", "alternative")
				alternative := runGitTrimmed(f.t, f.session, "rev-parse", "HEAD")
				runGit(f.t, f.session, "update-ref", "refs/evil/"+base, alternative)
				runGit(f.t, f.session, "reset", "-q", "--hard", base)
				return map[string]string{"GIT_REPLACE_REF_BASE": "refs/evil/"}
			},
		},
		{
			name: "GIT_ATTR_SOURCE",
			args: []string{"diff", "--numstat", "HEAD", "--", "a.txt"},
			setup: func(f inheritedVariableFixture) map[string]string {
				base := runGitTrimmed(f.t, f.session, "rev-parse", "HEAD")
				writeFile(f.t, filepath.Join(f.session, ".gitattributes"), "a.txt binary\n")
				runGit(f.t, f.session, "add", "-A")
				runGit(f.t, f.session, "commit", "-q", "-m", "attributes")
				attributes := runGitTrimmed(f.t, f.session, "rev-parse", "HEAD")
				runGit(f.t, f.session, "reset", "-q", "--hard", base)
				writeFile(f.t, filepath.Join(f.session, "a.txt"), "one\ntwo\nthree\n")
				return map[string]string{"GIT_ATTR_SOURCE": attributes}
			},
		},
		{
			name: "GIT_CONFIG_COUNT",
			args: []string{"status", "--porcelain"},
			setup: func(f inheritedVariableFixture) map[string]string {
				return map[string]string{
					"GIT_CONFIG_COUNT":   "1",
					"GIT_CONFIG_KEY_0":   "core.fsmonitor",
					"GIT_CONFIG_VALUE_0": writeFsmonitorHook(f.t, f.marker),
				}
			},
		},
		{
			name: "GIT_CONFIG_PARAMETERS",
			args: []string{"status", "--porcelain"},
			setup: func(f inheritedVariableFixture) map[string]string {
				return map[string]string{"GIT_CONFIG_PARAMETERS": "'core.fsmonitor=" + writeFsmonitorHook(f.t, f.marker) + "'"}
			},
		},
	}
}

func writeFsmonitorHook(t *testing.T, marker string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fsmonitor.sh")
	script := "#!/bin/sh\n: > '" + marker + "'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func runGitTrimmed(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(runGit(t, dir, args...))
}
