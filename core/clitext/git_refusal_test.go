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
			english, local, found := messages.GitRefusal(lang, wrapped)
			if !found {
				t.Fatalf("%T in %s: not found", refusal, lang)
			}
			if english != refusal.Error() {
				t.Fatalf("%T english = %q, want %q", refusal, english, refusal.Error())
			}
			if local == "" || strings.Contains(local, "%!") || strings.Contains(local, "{{") {
				t.Fatalf("%T in %s: rendered %q", refusal, lang, local)
			}
		}
		_, french, _ := messages.GitRefusal(i18n.French, wrapped)
		if strings.HasPrefix(french, "refused:") {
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
		_, english, found := messages.GitRefusal(i18n.English, refusal)
		if !found || english != refusal.Error() {
			t.Fatalf("%T english catalog = %q, Error() = %q", refusal, english, refusal.Error())
		}
	}
}

func TestGitRefusalIgnoresAnErrorThatIsNotARefusal(t *testing.T) {
	if _, _, found := NewMessages().GitRefusal(i18n.French, errors.New("plain")); found {
		t.Fatal("a plain error was taken for a git refusal")
	}
}
