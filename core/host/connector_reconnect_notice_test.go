package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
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

func TestTheOperatorIsToldToReconnectThatInstance(t *testing.T) {
	var told []toldOperator
	operator := connectorOperator{family: "drive", notices: operatorRecording(&told)}
	operator.reconnect(t.Context(), "s1", connectors.Instance{Name: "gdrive", Kind: connectorstest.KindLinked})
	if len(told) != 1 || told[0].session != "s1" || told[0].notice.Code != contracts.CodeConnectorReconnect {
		t.Fatalf("the operator was told %+v, want one %v beside s1", told, contracts.CodeConnectorReconnect)
	}
	for name, want := range map[string]string{noticeParamFamily: "drive", noticeParamInstance: "gdrive", noticeParamKind: connectorstest.KindLinked} {
		if got := argValue(told[0].notice, name); got != want {
			t.Errorf("the notice gives %v for %s, want %q", got, name, want)
		}
	}
}
