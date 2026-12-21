package host

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestApproveQuietPersistsTheWindowAndTheReminder(t *testing.T) {
	reg, st := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	argv := []string{"approve", "quiet", "--from", "22:00", "--to", "07:00", "--remind", "90s"}
	if _, err := reg.Dispatch(context.Background(), argv); err != nil {
		t.Fatalf("%v: %v", argv, err)
	}
	want := state.Notifications{Quiet: state.QuietHours{From: 22 * 60, To: 7 * 60, Set: true}, Remind: 90 * time.Second}
	if got := st.Notifications(); got != want {
		t.Fatalf("settings = %+v, want %+v", got, want)
	}
}

func TestApproveQuietOffClearsTheWindow(t *testing.T) {
	reg, st := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "quiet", "--from", "22:00", "--to", "07:00"}); err != nil {
		t.Fatalf("set window: %v", err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "quiet", "--from", "off"}); err != nil {
		t.Fatalf("approve quiet --from off: %v", err)
	}
	if got := st.Notifications().Quiet; got.Set {
		t.Fatalf("after off the window is %+v, want none", got)
	}
}

func TestApproveQuietJSONAnswersTheSettingsInForce(t *testing.T) {
	reg, _ := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if _, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "quiet", "--from", "22:00", "--to", "07:00", "--remind", "90s"})); err != nil {
		t.Fatalf("approve quiet --from --to --remind: %v", err)
	}
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "quiet", "--json"}))
	if err != nil {
		t.Fatalf("approve quiet --json: %v", err)
	}
	var got notificationsJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("approve quiet --json is not JSON: %q: %v", out, err)
	}
	want := notificationsJSON{QuietFrom: "22:00", QuietTo: "07:00", ApprovalRemind: "1m30s", RemindMin: "10s", RemindMax: "13m30s"}
	if got.QuietFrom != want.QuietFrom || got.QuietTo != want.QuietTo || got.ApprovalRemind != want.ApprovalRemind || got.RemindMin != want.RemindMin || got.RemindMax != want.RemindMax {
		t.Fatalf("answered %+v, want %+v", got, want)
	}
}

func TestApproveQuietDefaultAnswerHasNoWindow(t *testing.T) {
	reg, _ := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "quiet", "--json"}))
	if err != nil {
		t.Fatalf("approve quiet --json: %v", err)
	}
	if !strings.Contains(out, `"quiet_from":""`) || !strings.Contains(out, `"approval_remind":"2m0s"`) {
		t.Fatalf("answered %q, want no window and the two-minute reminder", out)
	}
}

func TestApproveQuietRefusesBadSettingsInEachLanguage(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		word string
	}{
		{i18n.English, "invalid"},
		{i18n.French, "invalide"},
	}
	refused := [][]string{
		{"approve", "quiet", "--from", "22:00"},
		{"approve", "quiet", "--from", "25:00", "--to", "07:00"},
		{"approve", "quiet", "--from", "7:00", "--to", "07:00"},
		{"approve", "quiet", "--from", "07:00", "--to", "07:00"},
		{"approve", "quiet", "--remind", "1s"},
		{"approve", "quiet", "--remind", "2h"},
		{"approve", "quiet", "--remind", "soon"},
	}
	for _, c := range cases {
		reg, st := approveRegIn(t, c.lang, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
		before := st.Notifications()
		for _, argv := range refused {
			_, err := reg.Dispatch(context.Background(), argv)
			if err == nil {
				t.Fatalf("%v must be refused", argv)
			}
			if !strings.Contains(err.Error(), c.word) {
				t.Fatalf("%v refused with %q, want the %v text containing %q", argv, err, c.lang, c.word)
			}
		}
		if got := st.Notifications(); got != before {
			t.Fatalf("refused settings moved them to %+v", got)
		}
	}
}
