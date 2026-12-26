package host

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type hostRestarts struct {
	hosts []string
}

func (r *hostRestarts) RestartWithin(sess supervisor.Session, _ time.Duration) error {
	r.hosts = append(r.hosts, sess.Host)
	return nil
}

func banyanOnBox() state.Session {
	return state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, ResumeToken: "tok", Worktree: "/wt/origin", Project: "demo", Repo: "demo"}
}

func moveState(t *testing.T, hosts ...fleet.Host) *state.State {
	t.Helper()
	st := state.NewState(t.TempDir() + "/s.json")
	for i := range hosts {
		if err := st.AddHost(pinnedForTest(hosts[i])); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddSessionInSlot(banyanOnBox(), nil); err != nil {
		t.Fatal(err)
	}
	return st
}

type unreadAccounts struct{}

func (unreadAccounts) AccountsOf(context.Context, string) (fleet.HostAccounts, error) {
	return fleet.HostAccounts{}, errors.New("the accounts of the hosts are not read in this test")
}

func moveRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	messages := clitext.NewMessages()
	mover := newSessionMover(t.Context(), moveAssembly{
		messages:   messages,
		lang:       testLanguage(),
		store:      st,
		sessions:   newSessionTable(messages, testLanguage(), st),
		supervisor: &hostRestarts{},
		placer:     placerOver(st, newPlacement(st, testHostDialer(noMultiplexingLayout()), unknownVersion)),
		accounts:   unreadAccounts{},
	})
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	leaf := sessionMoveCmd(name, messages, testLanguage(), st, mover)
	if err := errors.Join(failures...); err != nil {
		t.Fatal(err)
	}
	reg := newRegistry(messages)
	if err := mountSessionFamily(reg, leaf); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestTheMoveCommandRefusesWhatTheStateForbids(t *testing.T) {
	closed := provisioned("spare")
	closed.AllProjects, closed.Projects = false, []string{"other"}
	reg := moveRegistry(t, moveState(t, closed))
	for _, tc := range []struct {
		name    string
		session string
		host    string
		refused func(err error) bool
	}{
		{"a session that does not exist", "beta", "spare", func(err error) bool {
			missing, found := errors.AsType[*NotFoundError](err)
			return found && missing.Kind == kindSession && missing.Name == "beta"
		}},
		{"this machine by its name", "alpha", fleet.Local, func(err error) bool { return errors.Is(err, relocation.ErrSameHost) }},
		{"a host nobody registered", "alpha", "nowhere", func(err error) bool {
			missing, found := errors.AsType[*fleet.NotFoundError](err)
			return found && missing.Name == "nowhere"
		}},
		{"a host closed to the project", "alpha", "spare", func(err error) bool { return errors.Is(err, fleet.ErrProjectNotAllowed) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := dispatchText(WithLocalOperator(t.Context()), reg, []string{"session", "move", "--name", tc.session, "--host", tc.host})
			if !tc.refused(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestASettledSessionRestartsWhereItIsRecorded(t *testing.T) {
	st := moveState(t, provisioned("spare"))
	restarted := &hostRestarts{}
	seat := movingSessions{store: st, supervisor: restarted}
	if err := seat.Settle("alpha", relocation.Place{Host: "spare", Worktree: "/srv/work/moved", ResumeToken: "tok"}); err != nil {
		t.Fatal(err)
	}
	if err := seat.Restart("alpha"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(restarted.hosts, []string{"spare"}) {
		t.Fatalf("restarts = %v, want the host the session is recorded on", restarted.hosts)
	}
	moved, err := seat.Find("alpha")
	if err != nil {
		t.Fatal(err)
	}
	want := relocation.Session{Name: "alpha", Host: "spare", Project: "demo", Repo: "demo", Worktree: "/srv/work/moved", RunDir: "/srv/work/moved", Backend: backendfixture.Kind, ResumeToken: "tok"}
	if moved != want {
		t.Fatalf("session = %+v, want %+v", moved, want)
	}
}

func TestASessionThatVanishedIsNotRestarted(t *testing.T) {
	st := moveState(t)
	if _, err := st.RemoveSession("alpha"); err != nil {
		t.Fatal(err)
	}
	restarted := &hostRestarts{}
	err := movingSessions{store: st, supervisor: restarted}.Restart("alpha")
	if _, found := errors.AsType[*NotFoundError](err); !found {
		t.Fatalf("err = %v, want a *NotFoundError for the session that vanished", err)
	}
	if len(restarted.hosts) != 0 {
		t.Fatalf("restarts = %v, nothing may restart a session that is not there", restarted.hosts)
	}
}

func TestAPostponedMoveThatFailedIsToldToItsSession(t *testing.T) {
	var told []string
	seat := movingSessions{
		messages: clitext.NewMessages(),
		language: func(string) i18n.Language { return i18n.French },
		store:    moveState(t),
		courier: lifecycle.Courier{
			Seed: func(name, task string) bool {
				told = append(told, name+": "+task)
				return true
			},
			Refuse: func(string, string) {},
		},
	}
	seat.reportPostponed(t.Context(), relocation.Request{Session: "alpha", Host: "spare"}, relocation.ErrBusy)
	reason := LocalizeError(seat.messages, i18n.French, relocation.ErrBusy).Error()
	want := "alpha: le déplacement de alpha vers spare n'a pas eu lieu, la session reste sur son hôte d'origine : " + reason
	if len(told) != 1 || !strings.Contains(told[0], want) {
		t.Fatalf("told = %q, want one notice with %q", told, want)
	}
}

func TestTheMoveCheckPhrasesTheRefusalOfTheHost(t *testing.T) {
	closed := provisioned("spare")
	closed.AllProjects, closed.Projects = false, []string{"other"}
	reg := moveRegistry(t, moveState(t, closed))
	text, err := dispatchText(WithLocalOperator(t.Context()), reg, []string{"session", "move", "--name", "alpha", "--host", "spare", "--check"})
	want := `the project is not on the allowed list of the host: "demo" on host "spare"`
	if err != nil || text != want {
		t.Fatalf("text = %q, %v, want %q", text, err, want)
	}
}

func TestASessionAwaitsAnApprovalOnlyForItsOwnQuestion(t *testing.T) {
	approvals := testApprovals(t)
	askAndWait(t, approvals, "alpha", approval.Request{Tool: "Bash", Subject: "make"})
	awaiting := awaitingApproval(approvals)
	if !awaiting("alpha") || awaiting("beta") {
		t.Fatalf("alpha awaits %v, beta awaits %v, want only alpha", awaiting("alpha"), awaiting("beta"))
	}
	if awaitingApproval(nil)("alpha") {
		t.Fatal("a daemon without approvals reported one waiting")
	}
}
