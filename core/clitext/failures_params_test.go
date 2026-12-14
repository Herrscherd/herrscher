package clitext

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestParamFailuresRenderTheirParamsInBothLanguages(t *testing.T) {
	messages := NewMessages()
	failures := []*MessageError{
		CloneUnsupportedFailure("alpha"),
		AccountVendorFailure("perso"),
		AccountRemoteFailure("perso"),
		AccountHostFailure("perso", "alpha"),
		AgentHasBotFailure("bot"),
		WorkspaceTakenFailure("beta", "alpha", "/work/alpha"),
		WorkspaceSharedFailure("beta", "alpha", "/work/alpha", "/work/main", "state.json"),
		SessionLimitFailure(3),
		SessionCloseUnsavedFailure("beta", "disk full"),
		SessionWorkdirGoneFailure("beta"),
	}
	for _, failure := range failures {
		if failure.Error() == string(failure.Key()) {
			t.Errorf("failure %s renders its raw key in English", failure.Key())
		}
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			text, err := messages.Text(lang, failure.Key(), failure.Params())
			if err != nil {
				t.Errorf("failure %s in %s: %v", failure.Key(), lang, err)
			}
			if text == string(failure.Key()) {
				t.Errorf("failure %s renders its raw key in %s", failure.Key(), lang)
			}
		}
	}
}

func TestKeyErrorFindsEveryFailureOfItsKey(t *testing.T) {
	failure := AccountHostFailure("perso", "alpha")
	if !errors.Is(failure, MatchKey(HostErrAccountHost)) {
		t.Fatal("a failure must match the KeyError of its key")
	}
	if errors.Is(failure, MatchKey(HostErrAccountRemote)) {
		t.Fatal("a failure must not match the KeyError of another key")
	}
}
