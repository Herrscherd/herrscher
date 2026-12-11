package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestProjectChangesEmitsTheEventOnTheSocketAndTellsTheGateways(t *testing.T) {
	notices := &sessionNotices{}
	var events []contracts.Event
	notices.bind(func(_ string, event contracts.Event) { events = append(events, event) })
	var told []contracts.Notice
	changes := projectChanges{notices: notices, tell: func(_ string, notice contracts.Notice) { told = append(told, notice) }}
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet, Args: []contracts.Arg{contracts.Text("Name", "demo"), contracts.Text("Project", "lib")}}

	changes.ProjectChanged("demo", "lib", notice)

	if len(events) != 1 || events[0].T != eventwire.EventProject || events[0].Project != "lib" {
		t.Fatalf("socket events = %+v, want one project event for lib", events)
	}
	if events[0].Notice == nil || events[0].Notice.Code != contracts.CodeSessionProjectSet {
		t.Fatalf("project event notice = %+v, want CodeSessionProjectSet", events[0].Notice)
	}
	if len(told) != 1 || told[0].Code != contracts.CodeSessionProjectSet {
		t.Fatalf("gateway notices = %+v, want one CodeSessionProjectSet", told)
	}
}

func TestProjectChangesWithoutASocketStillTellsTheGateways(t *testing.T) {
	var told int
	changes := projectChanges{notices: &sessionNotices{}, tell: func(string, contracts.Notice) { told++ }}
	changes.ProjectChanged("demo", "lib", contracts.Notice{Code: contracts.CodeSessionProjectSet})
	if told != 1 {
		t.Fatalf("gateways told %d times, want once", told)
	}
}
