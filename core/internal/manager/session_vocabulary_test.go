package manager

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestEveryPauseReasonTheDaemonKeepsIsASessionPauseReason(t *testing.T) {
	reasons := pause.Reasons()
	if len(reasons) != len(protocol.SessionPauseReasons()) {
		t.Fatalf("the daemon has %d pause reasons, the session list names %v", len(reasons), protocol.SessionPauseReasons())
	}
	for _, reason := range reasons {
		if !slices.Contains(protocol.SessionPauseReasons(), protocol.SessionPauseReason(reason.String())) {
			t.Fatalf("pause reason %q is not a session pause reason the protocol carries: %v", reason, protocol.SessionPauseReasons())
		}
	}
}

func TestEveryClosedAgentStatusIsASessionAgentStatus(t *testing.T) {
	statuses := transcripts.Outcomes()
	if len(statuses) != len(protocol.SessionAgentStatuses()) {
		t.Fatalf("the daemon has %d closed agent statuses, the session list names %v", len(statuses), protocol.SessionAgentStatuses())
	}
	for _, status := range statuses {
		if !slices.Contains(protocol.SessionAgentStatuses(), protocol.SessionAgentStatus(status)) {
			t.Fatalf("closed agent status %q is not carried by the protocol: %v", status, protocol.SessionAgentStatuses())
		}
	}
}
