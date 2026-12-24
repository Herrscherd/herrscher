package host

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestBackstageHiddenIsABooleanWhateverTheNumberOfHiddenSessions(t *testing.T) {
	st := newBackstageStore(t)
	partDir := t.TempDir()
	mustAddSessions(
		t, st,
		state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c-lead"},
		state.Session{Person: authz.LocalPersonID, Name: "w1", ChannelID: "c-w1", Parent: "lead"},
		state.Session{Person: authz.LocalPersonID, Name: "w2", ChannelID: "c-w2", Parent: "lead"},
		state.Session{Person: authz.LocalPersonID, Name: "w3", ChannelID: "c-w3", Parent: "lead"},
	)
	sessions := &sessionTable{readAdmission: func(_ context.Context, session string) error {
		if session == "lead" {
			return nil
		}
		return &accessDeniedError{Reason: session}
	}}

	view, err := backstageFor(context.Background(), st, partDir, sessions, "lead", 10)
	if err != nil {
		t.Fatalf("backstageFor: %v", err)
	}
	if !view.Hidden {
		t.Fatalf("hidden = false with three hidden sessions, want true (view %+v)", view)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal view: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal view: %v", err)
	}
	if hidden, ok := fields["hidden"].(bool); !ok || !hidden {
		t.Fatalf("json hidden = %v (%T), want the boolean true in %s", fields["hidden"], fields["hidden"], raw)
	}
}
