package host

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestApproveDefaultsPersistsBoundedValues(t *testing.T) {
	reg, st := approveReg(t, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	argv := []string{"approve", "defaults", "--wait", "10m", "--mode", "accept-edits", "--session-cost", "12.5"}
	if _, err := reg.Dispatch(context.Background(), argv); err != nil {
		t.Fatalf("%v: %v", argv, err)
	}
	got := st.ExecutionDefaults()
	want := state.ExecutionDefaults{ApprovalWait: 10 * time.Minute, Mode: "accept-edits", SessionCost: 12.5}
	if got != want {
		t.Fatalf("defaults = %+v, want %+v", got, want)
	}
}

func TestApproveDefaultsJSONAnswersTheEffectiveDefaults(t *testing.T) {
	reg, _ := approveReg(t, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "defaults", "--json"}))
	if err != nil {
		t.Fatalf("approve defaults --json: %v", err)
	}
	want := `{"wait":"5m0s","mode":"ask","session_cost":0}`
	if out != want {
		t.Fatalf("answered %q, want %q", out, want)
	}
}

func TestApproveDefaultsRefusesOutOfBoundsValuesInFrench(t *testing.T) {
	reg, st := approveRegIn(t, i18n.French, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	refused := [][]string{
		{"approve", "defaults", "--wait", "2s"},
		{"approve", "defaults", "--wait", "90h"},
		{"approve", "defaults", "--wait", "soon"},
		{"approve", "defaults", "--session-cost", "-1"},
		{"approve", "defaults", "--session-cost", "NaN"},
		{"approve", "defaults", "--session-cost", "5000"},
	}
	for _, argv := range refused {
		_, err := reg.Dispatch(context.Background(), argv)
		if err == nil {
			t.Fatalf("%v must be refused", argv)
		}
		if !strings.Contains(err.Error(), "invalide") {
			t.Fatalf("%v refused with %q, want the French text", argv, err)
		}
	}
	if got := st.ExecutionDefaults(); got != (state.ExecutionDefaults{ApprovalWait: state.DefaultApprovalWait}) {
		t.Fatalf("a refused write changed the defaults: %+v", got)
	}
}

func TestApproveDefaultsIsRefusedToASession(t *testing.T) {
	reg, st := approveReg(t, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	ctx := withSessionPrincipal(context.Background(), "s1")
	if _, err := reg.Dispatch(ctx, []string{"approve", "defaults", "--session-cost", "3"}); err == nil {
		t.Fatal("a session must not change the daemon defaults")
	}
	if got := st.ExecutionDefaults().SessionCost; got != 0 {
		t.Fatalf("session cost = %v, want the default 0", got)
	}
}

func TestApproveDefaultsRefusesAnUnknownModeWithoutChangingIt(t *testing.T) {
	reg, st := approveReg(t, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "defaults", "--mode", "loose"}); err == nil {
		t.Fatal("an unknown mode must be refused")
	}
	if got := st.ExecutionDefaults().Mode; got != "" {
		t.Fatalf("mode = %q after a refused write, want none", got)
	}
}
