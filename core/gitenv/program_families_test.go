package gitenv_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func threeCommitRepo(t *testing.T) string {
	t.Helper()
	repo := gitenvtest.NewRepo(t, "main")
	for _, content := range []string{"one\n", "two\n", "tre\n"} {
		writeFixture(t, filepath.Join(repo, "f.txt"), content)
		gitenvtest.Git(t, repo, "add", ".")
		gitenvtest.Git(t, repo, "commit", "-q", "-m", content)
	}
	return repo
}

func shortAttached(option string) spelling {
	return spelling{name: option + " attached", option: option, argv: func(script string) []string { return []string{option + script} }}
}

func TestRebaseRefusesTheExecOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	for _, sp := range []spelling{attached("--exec"), separate("--exec"), shortAttached("-x"), separate("-x")} {
		t.Run(sp.name, func(t *testing.T) {
			repo := threeCommitRepo(t)
			marker := filepath.Join(t.TempDir(), "fired")
			args := append([]string{"rebase", "--force-rebase"}, sp.argv(firingScript(t, marker))...)
			args = append(args, "HEAD~2")
			requireProgramOptionRefused(t, repo, marker, sp, args...)
		})
	}
}

func TestDifftoolRefusesTheExtcmdOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	for _, sp := range []spelling{attached("--extcmd"), separate("--extcmd"), shortAttached("-x"), separate("-x")} {
		t.Run(sp.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "fired")
			args := append([]string{"difftool", "--no-prompt"}, sp.argv(firingScript(t, marker))...)
			args = append(args, "--", "f.txt")
			requireProgramOptionRefused(t, repo, marker, sp, args...)
		})
	}
}

func TestConfigEditRefusesTheEditorOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	for _, sp := range []spelling{{name: "--edit", option: "--edit"}, {name: "-e", option: "-e"}} {
		t.Run(sp.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "fired")
			t.Setenv("GIT_EDITOR", firingScript(t, marker))
			requireProgramOptionRefused(t, repo, marker, sp, "config", sp.option)
		})
	}
}

func TestMaintenanceRefusesTheConfigFileOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	for _, sp := range []spelling{attached("--config-file"), separate("--config-file")} {
		t.Run(sp.name, func(t *testing.T) {
			repo := threeCommitRepo(t)
			marker := filepath.Join(t.TempDir(), "fired")
			args := append([]string{"maintenance", "run"}, sp.argv(firingScript(t, marker))...)
			requireProgramOptionRefusal(t, repo, marker, sp, args...)
		})
	}
}

func TestBisectRunIsRefused(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	for _, control := range []bool{true, false} {
		name := "hardened"
		if control {
			name = "control"
		}
		t.Run(name, func(t *testing.T) {
			repo := threeCommitRepo(t)
			gitenvtest.Git(t, repo, "bisect", "start", "HEAD", "HEAD~2")
			marker := filepath.Join(t.TempDir(), "fired")
			script := firingScript(t, marker)
			if control {
				requireRawFires(t, repo, marker, "bisect", "run", script)
				return
			}
			sp := spelling{name: "bisect run", option: "bisect run"}
			requireProgramOptionRefusal(t, repo, marker, sp, "bisect", "run", script)
		})
	}
}

func TestRetiredVerbsAreUnknown(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := threeCommitRepo(t)
	for _, verb := range []string{"for-each-repo", "fsmonitor--daemon", "remote-ext", "remote-fd", "upload-pack"} {
		t.Run(verb, func(t *testing.T) {
			err := gitenv.Command(t.Context(), "-C", repo, verb).Run()
			requireRefusedCommand(t, err, refusedCommand{unknown: true, verb: verb})
		})
	}
}

func TestExtendRefusesEveryProgramEnvironmentVariable(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	variables := []string{
		"GIT_EDITOR", "GIT_SEQUENCE_EDITOR", "GIT_PAGER", "GIT_EXTERNAL_DIFF", "GIT_ASKPASS",
		"GIT_SSH", "GIT_SSH_COMMAND", "GIT_SSH_VARIANT", "GIT_PROXY_COMMAND", "GIT_TEMPLATE_DIR", "GIT_EXEC_PATH",
	}
	for _, name := range variables {
		t.Run(name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "fired")
			cmd := gitenv.Command(t.Context(), "-C", repo, "status", "--porcelain")
			gitenv.Extend(cmd, []string{name + "=" + trapScript(t, marker)})
			var refusal gitenv.EnvironmentConfigRefusalError
			if err := cmd.Run(); !errors.As(err, &refusal) || refusal.Key != name {
				t.Fatalf("Run = %v, want an EnvironmentConfigRefusalError for %s", err, name)
			}
			requireNoRun(t, marker, name)
		})
	}
}
