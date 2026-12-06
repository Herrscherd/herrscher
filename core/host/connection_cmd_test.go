package host

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func connectionTestState(t *testing.T) *state.State {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddPerson(state.Person{ID: state.LocalPersonID, Name: state.LocalPersonID}); err != nil {
		t.Fatal(err)
	}
	return st
}

func connectionInput(args map[string]string) contracts.Input {
	return contracts.Input{Args: args}
}

func addTestConnection(t *testing.T, st *state.State, args map[string]string) error {
	t.Helper()
	_, err := addConnection(clitext.NewMessages(), i18n.English, st, newHostMessages(), connectionInput(args))
	return err
}

func TestConnectionAddThenListShowsTheRow(t *testing.T) {
	st := connectionTestState(t)
	if err := addTestConnection(t, st, map[string]string{connRefParam: "claude:max-1"}); err != nil {
		t.Fatal(err)
	}
	text, err := listConnections(clitext.NewMessages(), i18n.English, st, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "claude:max-1") || !strings.Contains(text, "local") {
		t.Fatalf("list = %q, want the claude:max-1 row owned by local", text)
	}
}

func TestConnectionAddDefaultsTheNameToTheOwner(t *testing.T) {
	st := connectionTestState(t)
	if err := st.AddPerson(state.Person{ID: "sam", Name: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := addTestConnection(t, st, map[string]string{connRefParam: "github", connOwnerParam: "sam"}); err != nil {
		t.Fatal(err)
	}
	if got, ok := st.FindConnection("github:sam"); !ok || got.Owner != "sam" {
		t.Fatalf("connection = %+v, ok=%v, want github:sam owned by sam", got, ok)
	}
}

func TestConnectionAddRefusesAnIdentifierAlreadyRegistered(t *testing.T) {
	st := connectionTestState(t)
	args := map[string]string{connRefParam: "claude:max-1"}
	if err := addTestConnection(t, st, args); err != nil {
		t.Fatal(err)
	}
	err := addTestConnection(t, st, args)
	if !errors.Is(err, state.ErrConnectionExists) {
		t.Fatalf("a second add gave %v, want ErrConnectionExists", err)
	}
	if !strings.Contains(err.Error(), "claude:max-1") {
		t.Fatalf("the refusal %q does not name the connection", err)
	}
}

func TestConnectionAddRefusesAnUnknownOwner(t *testing.T) {
	st := connectionTestState(t)
	err := addTestConnection(t, st, map[string]string{connRefParam: "github:x", connOwnerParam: "fantome"})
	if !errors.Is(err, state.ErrUnknownPerson) {
		t.Fatalf("an unknown owner gave %v, want ErrUnknownPerson", err)
	}
}

func TestConnectionRefRejectsAnEmptyOrMalformedName(t *testing.T) {
	st := connectionTestState(t)
	if err := addTestConnection(t, st, nil); !errors.Is(err, errConnectionRefMissing) {
		t.Fatalf("no reference gave %v, want errConnectionRefMissing", err)
	}
	if err := addTestConnection(t, st, map[string]string{connRefParam: "claude:max 1"}); !errors.Is(err, errConnectionRefInvalid) {
		t.Fatalf("a name with a space gave %v, want errConnectionRefInvalid", err)
	}
}

func TestConnectionDefaultMovesTheMarkAndAnotherTypeKeepsItsOwn(t *testing.T) {
	st := connectionTestState(t)
	for _, ref := range []string{"claude:max-1", "claude:max-2", "github:perso"} {
		if err := addTestConnection(t, st, map[string]string{connRefParam: ref}); err != nil {
			t.Fatal(err)
		}
	}
	for _, ref := range []string{"claude:max-1", "claude:max-2", "github:perso"} {
		if _, err := defaultConnection(clitext.NewMessages(), i18n.English, st, newHostMessages(), connectionInput(map[string]string{connRefParam: ref})); err != nil {
			t.Fatal(err)
		}
	}
	defaults := make(map[string]bool)
	for _, connection := range st.SnapshotConnections() {
		if connection.Default {
			defaults[connection.ID] = true
		}
	}
	if len(defaults) != 2 || !defaults["claude:max-2"] || !defaults["github:perso"] {
		t.Fatalf("defaults = %v, want one claude and one github", defaults)
	}
}

func TestConnectionRemoveRefusesOneALiveSessionUses(t *testing.T) {
	st := connectionTestState(t)
	if err := addTestConnection(t, st, map[string]string{connRefParam: "claude:max-1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Name: "revue", Connection: "claude:max-1"}); err != nil {
		t.Fatal(err)
	}
	_, err := removeConnection(clitext.NewMessages(), i18n.English, st, newHostMessages(), connectionInput(map[string]string{connRefParam: "claude:max-1"}))
	if !errors.Is(err, state.ErrConnectionInUse) {
		t.Fatalf("removal gave %v, want ErrConnectionInUse", err)
	}
	if !strings.Contains(err.Error(), "close that session") {
		t.Fatalf("the refusal %q gives no remedy on its line", err)
	}
}

func TestConnectionRemoveOfAnUnknownConnectionIsRefused(t *testing.T) {
	st := connectionTestState(t)
	_, err := removeConnection(clitext.NewMessages(), i18n.English, st, newHostMessages(), connectionInput(map[string]string{connRefParam: "claude:fantome"}))
	if !errors.Is(err, state.ErrConnectionUnknown) {
		t.Fatalf("err = %v, want ErrConnectionUnknown", err)
	}
}

func TestConnectionListCarriesNoSecretField(t *testing.T) {
	st := connectionTestState(t)
	if err := addTestConnection(t, st, map[string]string{connRefParam: "claude:max-1"}); err != nil {
		t.Fatal(err)
	}
	text, err := listConnections(clitext.NewMessages(), i18n.English, st, true)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(text), &rows); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{"id": true, "type": true, "owner": true, "default": true, "lastUsed": true}
	for _, row := range rows {
		for key := range row {
			if !allowed[key] {
				t.Fatalf("list exposes %q, which is not a connection field that may be listed", key)
			}
		}
	}
}

func TestConnectionRepliesRenderInFrenchAndEnglish(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		text := replyText(clitext.NewMessages(), lang).Text(clitext.HostConnectionAdded, clitext.Params{clitext.ParamID: "claude:max-1", clitext.ParamOwner: "local"})
		if !strings.Contains(text, "claude:max-1") {
			t.Fatalf("%v reply %q does not carry the identifier", lang, text)
		}
	}
}
