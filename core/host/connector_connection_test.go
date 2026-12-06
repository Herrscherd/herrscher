package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAConnectorRegistersItsConnectionForItsLifetime(t *testing.T) {
	st := connectionTestState(t)
	verbs := &connectorVerbs{family: "github", store: st}
	instance := connectors.Instance{Name: "perso"}
	if err := verbs.withConnection(instance, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	got, ok := st.FindConnection("github:perso")
	if !ok || got.Type != "github" || got.Owner != state.LocalPersonID || got.Source != connectorSource {
		t.Fatalf("connection = %+v, ok=%v, want the github:perso connector connection of local", got, ok)
	}
}

func TestAFailedConnectorAddLeavesNoConnectionBehind(t *testing.T) {
	st := connectionTestState(t)
	verbs := &connectorVerbs{family: "github", store: st}
	failure := errors.New("the catalog refused")
	err := verbs.withConnection(connectors.Instance{Name: "perso"}, func() error { return failure })
	if !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the add failure", err)
	}
	if _, ok := st.FindConnection("github:perso"); ok {
		t.Fatal("a connector that failed to add still has its connection")
	}
}

func TestAConnectorConnectionCannotBeRemovedByTheConnectionVerb(t *testing.T) {
	st := connectionTestState(t)
	verbs := &connectorVerbs{family: "github", store: st}
	if err := verbs.withConnection(connectors.Instance{Name: "perso"}, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	_, err := removeConnection(clitext.NewMessages(), i18n.English, st, newHostMessages(), connectionInput(map[string]string{connRefParam: "github:perso"}))
	if !errors.Is(err, errConnectionManaged) {
		t.Fatalf("connection rm gave %v, want errConnectionManaged", err)
	}
	if _, ok := st.FindConnection("github:perso"); !ok {
		t.Fatal("the connector connection was removed by the connection verb")
	}
}
