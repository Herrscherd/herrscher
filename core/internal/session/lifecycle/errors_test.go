package lifecycle

import (
	"errors"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAFailureKeepsEveryCause(t *testing.T) {
	messages := clitext.NewMessages()
	causes := errors.Join(ErrInTurn, ErrSessionLimit)
	params := clitext.Params{clitext.ParamName: "alpha"}
	err := failed(causes, clitext.SessionSwitchRestartLost, params)
	if !errors.Is(err, ErrInTurn) || !errors.Is(err, ErrSessionLimit) {
		t.Fatal("a failure must expose every cause to errors.Is")
	}
	english := messages.For(i18n.English).Text(clitext.SessionSwitchRestartLost, params) + messages.CauseDetail(i18n.English, causes)
	if got := err.Error(); got != english {
		t.Fatalf("Error() = %q, want the English text %q", got, english)
	}
	french := messages.For(i18n.French).Text(clitext.SessionSwitchRestartLost, params) + messages.CauseDetail(i18n.French, causes)
	if got, _ := messages.ErrorText(i18n.French, err); got != french || got == english {
		t.Fatalf("fr = %q, want %q", got, french)
	}
}

func TestAFailureReadsInTheLanguageOfItsReader(t *testing.T) {
	cause := errors.New("disk full")
	err := failed(cause, clitext.HostErrWorktree, nil)
	if err.Error() != "worktree: disk full" {
		t.Fatalf("Error() = %q, want the English text", err.Error())
	}
	if !errors.Is(err, cause) {
		t.Fatal("the cause must stay reachable through errors.Is")
	}
	messages := clitext.NewMessages()
	want := messages.For(i18n.French).Text(clitext.HostErrWorktree, nil) + messages.CauseDetail(i18n.French, cause)
	if got, translated := messages.ErrorText(i18n.French, err); !translated || got != want {
		t.Fatalf("fr = %q (translated %v), want %q", got, translated, want)
	}
	if want == err.Error() {
		t.Fatalf("the French text must differ from the English one: %q", want)
	}
}

func TestAFailureStillTellsItsCausesWhenTheCatalogueIsBroken(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(collidingCatalogPlugin())
	messages := clitext.NewMessages()
	if messages.Err() == nil {
		t.Fatal("a plugin declaring a host key did not break the catalogue")
	}
	causes := errors.Join(errors.New("agent exited"), errors.New("state file jammed"))
	err := failed(causes, clitext.SessionSwitchRestartLost, clitext.Params{clitext.ParamName: "s1"})
	const want = "cli.session.switch.restart_lost: agent exited; state file jammed"
	if got := err.Error(); got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	for lang, prefix := range map[i18n.Language]string{i18n.English: "unexpected error: ", i18n.French: "erreur inattendue : "} {
		if got := cli.Localize(messages, err, lang).Error(); got != prefix+want {
			t.Fatalf("%v: notice = %q, want %q", lang, got, prefix+want)
		}
	}
}

func collidingCatalogPlugin() contracts.Plugin {
	entry := []byte(`[{"id":"cli.session.switch.restart_lost","description":"","other":"rogue"}]`)
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "rogue", Category: contracts.CategorySkills},
		Catalog: fstest.MapFS{
			"en.json": {Data: entry},
			"fr.json": {Data: entry},
		},
	}
}
