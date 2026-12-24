package clitext

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/gitenv"
)

func TestGitRefusalIsRenderedInEveryDeclaredLanguage(t *testing.T) {
	messages := NewMessages()
	refusals := []error{
		gitenv.RecursionRefusalError{Option: "--recurse-submodules"},
		gitenv.UploadPackRefusalError{Key: "remote.origin.uploadpack"},
		gitenv.ConfigRefusalError{Key: "core.hooksPath"},
		gitenv.CommandConfigRefusalError{Verb: "fetch", Key: "remote.origin.uploadpack"},
		gitenv.ProgramOptionRefusalError{Option: "--upload-pack"},
		gitenv.OriginRefusalError{Origin: "-oProxyCommand=x"},
		gitenv.UnknownGlobalOptionError{Option: "--future-opt"},
		gitenv.GlobalRedirectRefusalError{Option: "--git-dir"},
		gitenv.SettingsError{Err: errors.New("boom")},
	}
	for _, refusal := range refusals {
		wrapped := fmt.Errorf("git commit: %w", refusal)
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			local, found := messages.ErrorText(lang, wrapped)
			if !found {
				t.Fatalf("%T in %s: not found", refusal, lang)
			}
			if !strings.HasPrefix(local, "git commit: ") {
				t.Fatalf("%T in %s lost the words around the refusal: %q", refusal, lang, local)
			}
			if local == "" || strings.Contains(local, "%!") || strings.Contains(local, "{{") {
				t.Fatalf("%T in %s: rendered %q", refusal, lang, local)
			}
		}
		french, _ := messages.ErrorText(i18n.French, wrapped)
		if strings.Contains(french, "refused:") {
			t.Fatalf("%T rendered in French still reads English: %q", refusal, french)
		}
	}
}

func TestGitRefusalEnglishCatalogReadsLikeTheErrorText(t *testing.T) {
	messages := NewMessages()
	for _, refusal := range []error{
		gitenv.RecursionRefusalError{Option: "--recurse-submodules"},
		gitenv.UploadPackRefusalError{Key: "remote.origin.uploadpack"},
		gitenv.ConfigRefusalError{Key: "core.hooksPath"},
		gitenv.CommandConfigRefusalError{Verb: "fetch", Key: "remote.origin.uploadpack"},
		gitenv.ProgramOptionRefusalError{Option: "--upload-pack"},
		gitenv.OriginRefusalError{Origin: "-oProxyCommand=x"},
		gitenv.UnknownGlobalOptionError{Option: "--future-opt"},
		gitenv.GlobalRedirectRefusalError{Option: "--git-dir"},
		gitenv.SettingsError{Err: errors.New("boom")},
	} {
		english, found := messages.ErrorText(i18n.English, refusal)
		if !found || english != refusal.Error() {
			t.Fatalf("%T english catalog = %q, Error() = %q", refusal, english, refusal.Error())
		}
	}
}

func TestGitRefusalIgnoresAnErrorThatIsNotARefusal(t *testing.T) {
	if _, found := NewMessages().ErrorText(i18n.French, errors.New("plain")); found {
		t.Fatal("a plain error was taken for a git refusal")
	}
}

func TestGitRefusalNamesTheKeyOfEachRefusalType(t *testing.T) {
	cases := []struct {
		refusal error
		key     Key
	}{
		{gitenv.UploadPackRefusalError{Key: "remote.origin.uploadpack"}, GitUploadPackRefused},
		{gitenv.ConfigRefusalError{Key: "core.hooksPath"}, GitConfigRefused},
		{gitenv.RecursionRefusalError{Option: "--recurse-submodules"}, GitRecursionRefused},
		{gitenv.CommandConfigRefusalError{Verb: "fetch", Key: "remote.origin.uploadpack"}, GitCommandConfigRefused},
		{gitenv.ProgramOptionRefusalError{Option: "--upload-pack"}, GitProgramOptionRefused},
		{gitenv.OriginRefusalError{Origin: "-oProxyCommand=x"}, GitOriginRefused},
		{gitenv.UnknownGlobalOptionError{Option: "--future-opt"}, GitGlobalOptionRefused},
		{gitenv.GlobalRedirectRefusalError{Option: "--git-dir"}, GitRedirectRefused},
		{gitenv.UnknownVerbError{Verb: "frobnicate"}, GitVerbRefused},
		{gitenv.EnvironmentConfigRefusalError{Key: "GIT_CONFIG_PARAMETERS"}, GitEnvironmentRefused},
		{gitenv.WorktreeRedirectError{}, GitWorktreeRefused},
		{gitenv.SettingsError{Err: errors.New("boom")}, GitSettingsUnreadable},
	}
	for _, c := range cases {
		found, ok := findGitRefusal(fmt.Errorf("git commit: %w", c.refusal))
		if !ok || found.key != c.key {
			t.Fatalf("%T key = %q, want %q", c.refusal, found.key, c.key)
		}
	}
}
