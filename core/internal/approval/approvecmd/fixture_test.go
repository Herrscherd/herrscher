package approvecmd_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

var (
	errOutOfReach     = errors.New("out of reach")
	errUnknownSession = errors.New("unknown session")
	errSessionScope   = errors.New("no session scope")
)

const lockedRule = "deny Bash(\x1b[2Jrm)"

type memorySettings struct {
	defaults      approval.ExecutionDefaults
	notifications approval.Notifications
	granted       int
	day           time.Time
}

func (m *memorySettings) ExecutionDefaults() approval.ExecutionDefaults { return m.defaults }

func (m *memorySettings) ChangeExecutionDefaults(change func(approval.ExecutionDefaults) (approval.ExecutionDefaults, error)) (approval.ExecutionDefaults, error) {
	next, err := change(m.defaults)
	if err == nil {
		m.defaults = next
	}
	return m.defaults, err
}

func (m *memorySettings) Notifications() approval.Notifications { return m.notifications }

func (m *memorySettings) ChangeNotifications(change func(approval.Notifications) (approval.Notifications, error)) (approval.Notifications, error) {
	next, err := change(m.notifications)
	if err == nil {
		m.notifications = next
	}
	return m.notifications, err
}

func (m *memorySettings) ApprovalsOn(day time.Time) int {
	m.day = day
	return m.granted
}

type heldQuestions struct {
	pending  []approvecmd.Pending
	answered map[string]approvaldesk.Scope
}

func (q *heldQuestions) Asked(id string) bool {
	for index := range q.pending {
		if q.pending[index].ID == id {
			return true
		}
	}
	return false
}

func (q *heldQuestions) Answer(_ context.Context, id string, scope approvaldesk.Scope) error {
	if scope == approvaldesk.ForSession {
		return errSessionScope
	}
	q.answered[id] = scope
	return nil
}

func (q *heldQuestions) Pending(context.Context, time.Time) []approvecmd.Pending { return q.pending }

type knownSessions struct {
	modes map[string]string
}

func (s *knownSessions) Authenticated(session, token string) bool { return token == session+"-token" }

func (s *knownSessions) Listed(ctx context.Context, session string) bool {
	return authz.PrincipalFrom(ctx).Session == session
}

func (s *knownSessions) CheckReach(caller, session string) error {
	if caller == session {
		return nil
	}
	return errOutOfReach
}

func (s *knownSessions) Language(string) i18n.Language { return i18n.French }

func (s *knownSessions) SetMode(session, mode string) error {
	s.modes[session] = mode
	return nil
}

func (s *knownSessions) Refreshed(_ context.Context, session string) string {
	return " (" + session + ")"
}

type writtenRules struct {
	standing []approval.StandingRule
	bound    map[string][]string
}

func (r *writtenRules) ApprovalRules() []approval.StandingRule { return r.standing }

func (r *writtenRules) AddApprovalRule(rule string, origin approval.Origin) error {
	r.standing = append(r.standing, approval.StandingRule{Rule: rule, Origin: origin})
	return nil
}

func (r *writtenRules) RemoveApprovalRule(rule string) (bool, error) {
	kept := slices.DeleteFunc(slices.Clone(r.standing), func(stood approval.StandingRule) bool { return stood.Rule == rule })
	removed := len(kept) < len(r.standing)
	r.standing = kept
	return removed, nil
}

func (r *writtenRules) SessionApprovalRules(session string) ([]string, bool) {
	rules, known := r.bound[session]
	return rules, known
}

func (r *writtenRules) AddSessionApprovalRule(session, rule string) (bool, error) {
	if _, known := r.bound[session]; !known {
		return false, nil
	}
	r.bound[session] = append(r.bound[session], rule)
	return true, nil
}

func (r *writtenRules) RemoveSessionApprovalRule(string, string) (bool, error) { return false, nil }

type rig struct {
	registry  *cli.Registry
	settings  *memorySettings
	questions *heldQuestions
	sessions  *knownSessions
	rules     *writtenRules
	resumed   int
}

func newRig(t *testing.T, lang i18n.Language, change ...func(*approvecmd.Needs)) *rig {
	t.Helper()
	built := &rig{
		registry:  cli.NewRegistry(clitext.NewMessages()),
		settings:  &memorySettings{},
		questions: &heldQuestions{answered: make(map[string]approvaldesk.Scope)},
		sessions:  &knownSessions{modes: make(map[string]string)},
		rules:     &writtenRules{bound: map[string][]string{"s1": nil}},
	}
	needs := approvecmd.Needs{
		Messages:       clitext.NewMessages(),
		Language:       func() i18n.Language { return lang },
		Desk:           approvaldesk.New(approvaldesk.Needs{}),
		Rules:          approval.NewRuleBook(built.rules, func() []string { return []string{lockedRule} }),
		Tree:           built.registry.Index(),
		Settings:       built.settings,
		Questions:      built.questions,
		Sessions:       built.sessions,
		Answerer:       func(context.Context) approval.Answerer { return approval.Answerer{} },
		RatesRisk:      func() bool { return false },
		LearnedSkills:  func() (string, string) { return "", "" },
		Shown:          func(request approval.Request) string { return request.Subject },
		UnknownSession: func(string) error { return errUnknownSession },
		Resume:         func() { built.resumed++ },
		Now:            func() time.Time { return time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC) },
		Log:            slog.New(slog.DiscardHandler),
		AskBound:       time.Minute,
		ModeBound:      time.Minute,
	}
	for _, apply := range change {
		apply(&needs)
	}
	if err := approvecmd.Mount(built.registry, needs); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	return built
}

func (r *rig) run(ctx context.Context, lang i18n.Language, argv ...string) (string, error) {
	argv = append([]string{approvecmd.FamilyName}, argv...)
	result, err := r.registry.Dispatch(ctx, argv)
	return cli.Render(clitext.NewMessages(), result, err, r.registry.WantsJSON(argv), lang)
}

func (r *rig) must(t *testing.T, lang i18n.Language, argv ...string) string {
	t.Helper()
	shown, err := r.run(t.Context(), lang, argv...)
	if err != nil {
		t.Fatalf("approve %v: %v", argv, err)
	}
	return shown
}

type quietSessions struct{}

func (quietSessions) Agreed(string, approval.Request) bool { return false }

func (quietSessions) Agree(string, approval.Request) bool { return true }

func (quietSessions) Risk(string, approval.Request) (approval.Risk, bool) {
	return approval.RiskHigh, true
}

func (quietSessions) RecordRisk(string, approval.Request, approval.Risk) {}

func (quietSessions) Audience(string) approvaldesk.Audience { return nobodyWatching{} }

type nobodyWatching struct{}

func (nobodyWatching) Show(context.Context, approvaldesk.Waiting) {}

func (nobodyWatching) Remind(context.Context, string) {}

func (nobodyWatching) Close(string, approvaldesk.Outcome) {}

type uncounted struct{}

func (uncounted) RecordApproval(time.Time) error { return nil }

func deskWithACallOf(t *testing.T, session string) *approvaldesk.Desk {
	t.Helper()
	desk := approvaldesk.New(approvaldesk.Needs{
		Sessions:      quietSessions{},
		Ledger:        uncounted{},
		Judge:         func(context.Context, approval.Request) (approval.Risk, error) { return approval.RiskHigh, nil },
		Hides:         func(approval.Request) bool { return false },
		ReminderAfter: func() time.Duration { return 0 },
		Report:        func(approvaldesk.Trouble) {},
		Now:           time.Now,
		NewID:         func() string { return "a1" },
	})
	ctx, cancel := context.WithCancel(t.Context())
	settled := make(chan struct{})
	go func() {
		defer close(settled)
		desk.Decide(ctx, approvaldesk.Question{Session: session, Request: approval.Request{Tool: "Bash", Subject: "make"}, Mode: approval.ModeAsk, Wait: time.Minute})
	}()
	t.Cleanup(func() {
		cancel()
		<-settled
	})
	for len(desk.Waiting()) == 0 {
		time.Sleep(time.Millisecond)
	}
	return desk
}
