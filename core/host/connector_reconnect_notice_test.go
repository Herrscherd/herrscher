package host

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

type toldOperator struct {
	session string
	key     string
	params  map[string]any
}

func operatorRecording(told *[]toldOperator) *noticeSlot {
	notices := &noticeSlot{}
	notices.bindOperator(operatorChannel{tell: func(_ context.Context, session, key string, params map[string]any) {
		*told = append(*told, toldOperator{session: session, key: key, params: params})
	}})
	return notices
}

func TestARefusedRenewalTellsTheOperatorToReconnectThatInstance(t *testing.T) {
	var told []toldOperator
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), operatorRecording(&told), connectorstest.New(t, "drive").Connector())
	caller := connectors.Caller{Session: "s1", Incarnation: "inc_s1"}

	if err := verbs.runFailure(t.Context(), caller, "gdrive", oauthflow.ErrReconnect); err == nil {
		t.Fatal("a refused renewal returned no error to the caller")
	}

	if len(told) != 1 {
		t.Fatalf("the operator was told %d time(s) for a refused renewal, want 1", len(told))
	}
	if told[0].session != "s1" || told[0].key != noticeConnectorReconnect {
		t.Fatalf("notice = %q to %q, want %q to s1", told[0].key, told[0].session, noticeConnectorReconnect)
	}
	if instance := told[0].params[noticeParamInstance]; instance != "gdrive" {
		t.Fatalf("notice names instance %v, want gdrive only", instance)
	}
}

func TestAFailureThatIsNotARefusedRenewalTellsTheOperatorNothing(t *testing.T) {
	var told []toldOperator
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), operatorRecording(&told), connectorstest.New(t, "drive").Connector())

	if err := verbs.runFailure(t.Context(), connectors.Caller{Session: "s1"}, "gdrive", errors.New("network down")); err == nil {
		t.Fatal("an ordinary failure returned no error to the caller")
	}

	if len(told) != 0 {
		t.Fatalf("the operator was told %v for an ordinary failure, want nothing", told)
	}
}
