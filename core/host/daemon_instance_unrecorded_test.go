package host

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/control"
)

func TestADispatchWithoutARecordedIDSaysTheDaemonHasNoIDYetInsteadOfNamingASocket(t *testing.T) {
	t.Setenv(control.CommandSocketVar, "")
	_, err := DaemonDispatch(t.Context(), clitext.NewMessages(), isolatedRuntimeDir(t), "", []string{"session", "list"})
	if !IsDaemonNotRunning(err) || !errors.Is(err, errDaemonInstanceUnrecorded) {
		t.Fatalf("DaemonDispatch without an id = %v, want the unrecorded id error", err)
	}
	assertNoNamelessSocket(t, err)
}

func TestAnAttachWithoutARecordedIDSaysTheDaemonHasNoIDYetInsteadOfAnEmptySocket(t *testing.T) {
	_, err := SubscribeDaemonEvents(t.Context(), clitext.NewMessages(), isolatedRuntimeDir(t), "")
	if !errors.Is(err, errDaemonInstanceUnrecorded) {
		t.Fatalf("SubscribeDaemonEvents without an id = %v, want the unrecorded id error", err)
	}
	assertNoNamelessSocket(t, err)
}

func assertNoNamelessSocket(t *testing.T, err error) {
	t.Helper()
	wants := map[i18n.Language]string{
		i18n.English: "has recorded no instance id yet",
		i18n.French:  "n'a encore enregistré aucun identifiant d'instance",
	}
	for lang, want := range wants {
		text := LocalizeError(clitext.NewMessages(), lang, err).Error()
		if !strings.Contains(text, want) || strings.Contains(text, "herrscher-command-") || strings.Contains(text, "socket :") || strings.Contains(text, "socket: ") {
			t.Errorf("%s text = %q, want %q and no socket path", lang, text, want)
		}
	}
}
