package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

type toldOperator struct {
	session string
	notice  contracts.Notice
}

func argValue(notice contracts.Notice, name string) any {
	for _, arg := range notice.Args {
		if arg.Name() == name {
			return arg.Value()
		}
	}
	return nil
}

func operatorRecording(told *[]toldOperator) *noticeSlot {
	notices := &noticeSlot{}
	notices.bindOperator(operatorChannel{tell: func(_ context.Context, session string, notice contracts.Notice) {
		*told = append(*told, toldOperator{session: session, notice: notice})
	}})
	return notices
}

func TestARefusedRenewalTellsTheOperatorToReconnectThatInstance(t *testing.T) {
	var told []toldOperator
	verbs := newConnectorVerbs(clitext.NewMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), operatorRecording(&told), connectorstest.New(t, "drive").Connector())
	caller := connectors.Caller{Session: "s1", Incarnation: "inc_s1"}

	if err := verbs.runFailure(t.Context(), caller, "gdrive", oauthflow.ErrReconnect); err == nil {
		t.Fatal("a refused renewal returned no error to the caller")
	}

	if len(told) != 1 {
		t.Fatalf("the operator was told %d time(s) for a refused renewal, want 1", len(told))
	}
	if told[0].session != "s1" || told[0].notice.Code != contracts.CodeConnectorReconnect {
		t.Fatalf("notice = %v to %q, want %v to s1", told[0].notice.Code, told[0].session, contracts.CodeConnectorReconnect)
	}
	if instance := argValue(told[0].notice, noticeParamInstance); instance != "gdrive" {
		t.Fatalf("notice names instance %v, want gdrive only", instance)
	}
}

func TestAFailureThatIsNotARefusedRenewalTellsTheOperatorNothing(t *testing.T) {
	var told []toldOperator
	verbs := newConnectorVerbs(clitext.NewMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), operatorRecording(&told), connectorstest.New(t, "drive").Connector())

	if err := verbs.runFailure(t.Context(), connectors.Caller{Session: "s1"}, "gdrive", errors.New("network down")); err == nil {
		t.Fatal("an ordinary failure returned no error to the caller")
	}

	if len(told) != 0 {
		t.Fatalf("the operator was told %v for an ordinary failure, want nothing", told)
	}
}
