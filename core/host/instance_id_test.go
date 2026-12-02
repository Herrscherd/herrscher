package host

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/instanceid"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func discardAnnouncer() stateAnnouncer {
	return stateAnnouncer{cliMessages: clitext.NewMessages(), lang: i18n.English, log: slog.New(slog.DiscardHandler), out: io.Discard}
}

type chooseInstanceIDCase struct {
	name       string
	stored     string
	ids        idRequest
	wantID     string
	wantOrigin instanceOrigin
}

func TestChooseInstanceID(t *testing.T) {
	cases := []chooseInstanceIDCase{
		{name: "explicit id on a fresh state is configured", ids: idRequest{instance: IDSetting{Value: "alice"}}, wantID: "alice", wantOrigin: instanceConfigured},
		{name: "owner id on a fresh state derives the instance", ids: idRequest{owner: IDSetting{Value: "343535234303787009"}}, wantID: "u03787009", wantOrigin: instanceConfigured},
		{name: "stored id matching the request is kept", stored: "alice", ids: idRequest{instance: IDSetting{Value: "alice"}}, wantID: "alice", wantOrigin: instanceStored},
		{name: "stored id wins without a request", stored: "alice", wantID: "alice", wantOrigin: instanceStored},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			checkChooseInstanceID(t, tt)
		})
	}
}

func checkChooseInstanceID(t *testing.T, tt chooseInstanceIDCase) {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	st.InstanceID = tt.stored
	got, origin, err := chooseInstanceID(newHostMessages(), st, tt.ids)
	if err != nil {
		t.Fatalf("chooseInstanceID error = %v", err)
	}
	if origin != tt.wantOrigin {
		t.Fatalf("origin = %v, want %v", origin, tt.wantOrigin)
	}
	if got != tt.wantID {
		t.Fatalf("effective id = %q, want %q", got, tt.wantID)
	}
}

func TestChooseInstanceIDGeneratesAValidIDWhenNothingIsConfigured(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	got, origin, err := chooseInstanceID(newHostMessages(), st, idRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if origin != instanceGenerated {
		t.Fatalf("origin = %v, want instanceGenerated", origin)
	}
	if !instanceid.Validate(got) {
		t.Fatalf("generated id %q is not a valid instance id", got)
	}
}

func TestChooseInstanceIDRefuses(t *testing.T) {
	cases := []struct {
		name   string
		stored string
		ids    idRequest
	}{
		{name: "stored id differing from the request", stored: "alice", ids: idRequest{instance: IDSetting{Value: "bob"}}},
		{name: "invalid requested id", ids: idRequest{instance: IDSetting{Value: "Bad!"}}},
		{name: "invalid stored id", stored: "Bad!"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
			st.InstanceID = tt.stored
			if _, _, err := chooseInstanceID(newHostMessages(), st, tt.ids); err == nil {
				t.Fatal("chooseInstanceID accepted the id, want a refusal")
			}
		})
	}
}

func TestPersistInstanceIDFreezesAGeneratedIDAndAnnouncesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	var out bytes.Buffer
	announcer := discardAnnouncer()
	announcer.out = &out
	id := instanceid.Generate()
	if err := persistInstanceID(newHostMessages(), announcer, st, id, instanceGenerated); err != nil {
		t.Fatal(err)
	}
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.InstanceID != id {
		t.Fatalf("frozen id = %q, want the generated %q", reloaded.InstanceID, id)
	}
	if !bytes.Contains(out.Bytes(), []byte(id)) {
		t.Fatalf("serve output %q does not announce the generated id %q", out.String(), id)
	}
}

func TestAnOperatorWithoutTheStateRefusesToInventAnInstanceID(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	_, err := operatorInstanceID(newHostMessages(), discardAnnouncer(), st, Options{})
	if _, ok := errors.AsType[*instanceUnsetError](err); !ok {
		t.Fatalf("operator instance id with nothing configured = %v, want an instanceUnsetError", err)
	}
}

func TestAnOperatorAdoptsTheConfiguredIDWithoutWritingTheState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	options := Options{Instance: IDSetting{Value: "alice", From: IDFromFlag}}
	got, err := operatorInstanceID(newHostMessages(), discardAnnouncer(), st, options)
	if err != nil {
		t.Fatal(err)
	}
	if got != "alice" || st.InstanceID != "alice" {
		t.Fatalf("operator instance id = %q with state id %q, want alice in both", got, st.InstanceID)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an operator that does not own the state wrote %s", path)
	}
}
