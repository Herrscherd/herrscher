package gitenv_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

type strategyForm struct {
	name   string
	option string
	args   []string
}

func strategyProgramForms() []strategyForm {
	return []strategyForm{
		{name: "-sevil attached", option: "-s", args: []string{"-sevil"}},
		{name: "-s evil", option: "-s", args: []string{"-s", "evil"}},
		{name: "--strategy=evil", option: "--strategy", args: []string{"--strategy=evil"}},
		{name: "--strategy evil", option: "--strategy", args: []string{"--strategy", "evil"}},
	}
}

func cherryPickStrategyProgramForms() []strategyForm {
	return []strategyForm{
		{name: "--strategy=evil", option: "--strategy", args: []string{"--strategy=evil"}},
		{name: "--strategy evil", option: "--strategy", args: []string{"--strategy", "evil"}},
	}
}

func strategyOptionForms() []strategyForm {
	return []strategyForm{
		{name: "-Xours attached", option: "-X", args: []string{"-Xours"}},
		{name: "-X ours", option: "-X", args: []string{"-X", "ours"}},
		{name: "--strategy-option=ours", option: "--strategy-option", args: []string{"--strategy-option=ours"}},
		{name: "--strategy-option ours", option: "--strategy-option", args: []string{"--strategy-option", "ours"}},
	}
}

func divergedRepo(t *testing.T) string {
	t.Helper()
	repo := gitenvtest.NewRepo(t, "main")
	writeFixture(t, filepath.Join(repo, "base.txt"), "base\n")
	gitenvtest.Git(t, repo, "add", ".")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "base")
	gitenvtest.Git(t, repo, "checkout", "-q", "-b", "side")
	writeFixture(t, filepath.Join(repo, "side.txt"), "side\n")
	gitenvtest.Git(t, repo, "add", ".")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "side")
	gitenvtest.Git(t, repo, "checkout", "-q", "main")
	writeFixture(t, filepath.Join(repo, "main.txt"), "main\n")
	gitenvtest.Git(t, repo, "add", ".")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "main")
	return repo
}

func strategyCommand(verb []string, form strategyForm, trail []string) []string {
	args := append([]string{}, verb...)
	args = append(args, form.args...)
	return append(args, trail...)
}

func TestStrategyProgramIsRefusedBeforeGitRunsIt(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	cases := []struct {
		name  string
		verb  []string
		trail []string
		forms []strategyForm
	}{
		{"merge", []string{"merge", "--no-edit"}, []string{"side"}, strategyProgramForms()},
		{"pull", []string{"pull", "--no-rebase"}, []string{".", "side"}, strategyProgramForms()},
		{"rebase", []string{"rebase"}, []string{"side"}, strategyProgramForms()},
		{"cherry-pick", []string{"cherry-pick"}, []string{"side"}, cherryPickStrategyProgramForms()},
	}
	for _, tc := range cases {
		for _, form := range tc.forms {
			t.Run(tc.name+" "+form.name, func(t *testing.T) {
				repo := divergedRepo(t)
				marker := filepath.Join(t.TempDir(), "fired")
				prependPath(t, helperNamed(t, "git-merge-evil", marker))
				args := strategyCommand(tc.verb, form, tc.trail)
				requireRawFires(t, repo, marker, args...)
				requireProgramOptionRefusal(t, repo, marker, spelling{name: form.name, option: form.option}, args...)
			})
		}
	}
}

func TestStrategyOptionIsRefusedForEveryMergeFamilyVerb(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	cases := []struct {
		name  string
		verb  []string
		trail []string
	}{
		{"merge", []string{"merge", "--no-edit"}, []string{"side"}},
		{"pull", []string{"pull", "--no-rebase"}, []string{".", "side"}},
		{"rebase", []string{"rebase"}, []string{"side"}},
		{"cherry-pick", []string{"cherry-pick"}, []string{"side"}},
	}
	for _, tc := range cases {
		for _, form := range strategyOptionForms() {
			t.Run(tc.name+" "+form.name, func(t *testing.T) {
				repo := divergedRepo(t)
				marker := filepath.Join(t.TempDir(), "fired")
				args := strategyCommand(tc.verb, form, tc.trail)
				requireProgramOptionRefusal(t, repo, marker, spelling{name: form.name, option: form.option}, args...)
			})
		}
	}
}

func TestAbbreviatedStrategyOptionIsRefused(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	for _, sp := range []spelling{abbreviated("--strategy-o"), abbreviated("--strategy-op")} {
		t.Run(sp.name, func(t *testing.T) {
			repo := divergedRepo(t)
			marker := filepath.Join(t.TempDir(), "fired")
			requireProgramOptionRefusal(t, repo, marker, sp, "merge", "--no-edit", sp.option+"=ours", "side")
		})
	}
}

func TestShortValueLettersAreNotReadAsStrategyFlags(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := divergedRepo(t)
	var refusal gitenv.ProgramOptionRefusalError
	err := gitenv.Command(t.Context(), "-C", repo, "merge", "--no-commit", "-Sours", "side").Run()
	if errors.As(err, &refusal) {
		t.Fatalf("merge -Sours = %v, want the gpg key ours not read as the strategy flag -s", err)
	}
}
