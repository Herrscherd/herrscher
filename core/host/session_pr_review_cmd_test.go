package host

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type reviewVerb struct {
	name string
	args []string
}

func reviewVerbs() []reviewVerb {
	return []reviewVerb{
		{name: "ready", args: []string{verbPRReady, "--name", "alpha"}},
		{name: "resolve", args: []string{verbPRResolve, "--name", "alpha", "--thread", "t"}},
		{name: "comment-line", args: []string{verbPRCommentLine, "--name", "alpha", "--path", "a.go", "--line", "3", "--body", "b"}},
	}
}

func commentLineArgs(extra ...string) []string {
	args := []string{verbPRCommentLine, "--name", "alpha", "--path", "a.go", "--line", "3", "--body", "b"}
	return append(args, extra...)
}

func reviewRegistry(t *testing.T, client contracts.Forge, gate repositoryGate, opened *int) *cli.Registry {
	t.Helper()
	return newPRRegistryWithGate(t, verdictSession(t, verdictRecordedHead), gate, countingOpener(client, opened))
}

func TestReviewVerbsReachTheForgeAndReportTheirOutcome(t *testing.T) {
	fake := reviewFake(t)
	opened := 0
	gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
	reg := reviewRegistry(t, fake, gate, &opened)
	number := clitext.Params{clitext.ParamNumber: forgefake.Number}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{verbPRReady, "--name", "alpha"}, endText(t, clitext.SessionPRMarkedReady, number)},
		{[]string{verbPRResolve, "--name", "alpha", "--thread", "t"}, endText(t, clitext.SessionPRThreadResolved, number)},
		{commentLineArgs(), endText(t, clitext.SessionPRLineCommented, clitext.Params{clitext.ParamNumber: forgefake.Number, clitext.ParamPath: "a.go", clitext.ParamLine: 3})},
	}
	for _, tc := range cases {
		out, err := runPR(t, reg, tc.args...)
		if err != nil || out != tc.want {
			t.Fatalf("%v = %q, %v, want %q", tc.args, out, err, tc.want)
		}
	}
	if len(fake.marked) != 1 || fake.marked[0].Number() != forgefake.Number {
		t.Fatalf("marked = %v, want pull request #%d once", fake.marked, forgefake.Number)
	}
	if len(fake.resolved) != 1 || fake.resolved[0].ID() != "t" {
		t.Fatalf("resolved = %v, want thread t once", fake.resolved)
	}
	if len(fake.commented) != 1 || fake.commented[0].Body() != "b" || fake.commented[0].Path() != "a.go" || fake.commented[0].Line() != 3 {
		t.Fatalf("commented = %+v, want a.go:3 with body b once", fake.commented)
	}
	if len(gate.calls) != 3 {
		t.Fatalf("gate asked %d times, want once per verb", len(gate.calls))
	}
	for _, call := range gate.calls {
		requireSingleGateCall(t, []gateCall{call}, contracts.EffectWrite)
	}
}

func TestCommentLineDefaultsToTheRightSideAndTakesTheLeftOnRequest(t *testing.T) {
	fake := reviewFake(t)
	opened := 0
	reg := reviewRegistry(t, fake, coveringGate(t, prFixtureRepository), &opened)
	if _, err := runPR(t, reg, commentLineArgs()...); err != nil {
		t.Fatal(err)
	}
	if _, err := runPR(t, reg, commentLineArgs("--side", sideLeft)...); err != nil {
		t.Fatal(err)
	}
	if len(fake.commented) != 2 || fake.commented[0].Side() != contracts.DiffSideRight || fake.commented[1].Side() != contracts.DiffSideLeft {
		t.Fatalf("sides = %+v, want right then left", fake.commented)
	}
}

func TestReviewVerbsRefuseARedirectedOriginBeforeAskingIt(t *testing.T) {
	for _, verb := range reviewVerbs() {
		for _, tc := range redirectCases() {
			t.Run(verb.name+"/"+tc.name, func(t *testing.T) {
				requireRedirectRefused(t, verb, tc.setup)
			})
		}
	}
}

func requireRedirectRefused(t *testing.T, verb reviewVerb, setup func(t *testing.T, dir, bare, decoy string)) {
	t.Helper()
	dir, bare, decoy := redirectFixture(t)
	setup(t, dir, bare, decoy)
	trace := traceGit(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, HeadSHA: verdictRecordedHead}); err != nil {
		t.Fatal(err)
	}
	gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
	opened := 0
	_, err := runPR(t, redirectRegistry(t, st, gate, &opened), verb.args...)
	if want := endText(t, clitext.SessionPRRedirected, nil); err == nil || err.Error() != want {
		t.Fatalf("%s through a redirected origin = %v, want %q", verb.name, err, want)
	}
	if len(gate.calls) != 0 || opened != 0 {
		t.Fatalf("%s through a redirected origin asked the gate %d times and opened the forge %d times, want 0 and 0", verb.name, len(gate.calls), opened)
	}
	requireNoContact(t, trace)
}

func TestReviewVerbsSayTheHeadMovedInsteadOfRetrying(t *testing.T) {
	fake := reviewFake(t)
	fake.writeErr = fmt.Errorf("%w: moved on the forge", contracts.ErrHeadMoved)
	opened := 0
	reg := reviewRegistry(t, fake, coveringGate(t, prFixtureRepository), &opened)
	_, err := runPR(t, reg, commentLineArgs()...)
	want := endText(t, clitext.SessionPRHeadMoved, clitext.Params{clitext.ParamNumber: forgefake.Number, clitext.ParamHead: verdictRecordedHead})
	if err == nil || err.Error() != want {
		t.Fatalf("comment-line on a moved head = %v, want %q", err, want)
	}
	if fake.attempts != 1 {
		t.Fatalf("the forge was written %d times, want once: a moved head is never retried", fake.attempts)
	}
}

func TestCommentLineRefusesAnUnrecordedHeadBeforeAnyGate(t *testing.T) {
	fake := reviewFake(t)
	st := verdictSession(t, "not-a-sha")
	gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
	opened := 0
	reg := newPRRegistryWithGate(t, st, gate, countingOpener(fake, &opened))
	_, err := runPR(t, reg, commentLineArgs()...)
	want := endText(t, clitext.SessionPRHeadUnrecorded, clitext.Params{clitext.ParamNumber: forgefake.Number})
	if err == nil || err.Error() != want {
		t.Fatalf("comment-line on an unrecorded head = %v, want %q", err, want)
	}
	if len(gate.calls) != 0 || opened != 0 || fake.attempts != 0 {
		t.Fatalf("gate %d, opened %d, writes %d, want 0, 0, 0", len(gate.calls), opened, fake.attempts)
	}
}

func TestReviewVerbsRefuseAForgeWithoutReviewSupport(t *testing.T) {
	plain := &forgefake.Fake{Pull: forgefake.OpenPull(t)}
	opened := 0
	reg := reviewRegistry(t, plain, coveringGate(t, prFixtureRepository), &opened)
	want := endText(t, clitext.SessionPRReviewUnsupported, clitext.Params{clitext.ParamForge: forgeport.Name()})
	for _, verb := range reviewVerbs() {
		if _, err := runPR(t, reg, verb.args...); err == nil || err.Error() != want {
			t.Fatalf("%s on a forge without review = %v, want %q", verb.name, err, want)
		}
	}
}

func TestReviewVerbsRefuseInvalidInputBeforeAnyGate(t *testing.T) {
	cases := []struct {
		name string
		args []string
		key  clitext.Key
		want clitext.Params
	}{
		{"empty body", commentLineArgs("--body", "   "), clitext.SessionPRCommentEmpty, nil},
		{"absolute path", commentLineArgs("--path", "/etc/passwd"), clitext.SessionPRDiffPathInvalid, clitext.Params{clitext.ParamValue: "/etc/passwd"}},
		{"parent path", commentLineArgs("--path", "src/../../x.go"), clitext.SessionPRDiffPathInvalid, clitext.Params{clitext.ParamValue: "src/../../x.go"}},
		{"double slash path", commentLineArgs("--path", "a//b"), clitext.SessionPRDiffPathInvalid, clitext.Params{clitext.ParamValue: "a//b"}},
		{"dot segment path", commentLineArgs("--path", "a/./b"), clitext.SessionPRDiffPathInvalid, clitext.Params{clitext.ParamValue: "a/./b"}},
		{"backslash path", commentLineArgs("--path", `a\b`), clitext.SessionPRDiffPathInvalid, clitext.Params{clitext.ParamValue: `a\b`}},
		{"zero line", commentLineArgs("--line", "0"), clitext.SessionPRDiffLineInvalid, clitext.Params{clitext.ParamValue: "0"}},
		{"overflowing line", commentLineArgs("--line", "99999999999999999999"), clitext.SessionPRDiffLineInvalid, clitext.Params{clitext.ParamValue: "99999999999999999999"}},
		{"text line", commentLineArgs("--line", "x"), clitext.SessionPRDiffLineInvalid, clitext.Params{clitext.ParamValue: "x"}},
		{"unknown side", commentLineArgs("--side", "up"), clitext.SessionPRDiffSideInvalid, clitext.Params{clitext.ParamValue: "up"}},
		{"blank thread", []string{verbPRResolve, "--name", "alpha", "--thread", "  "}, clitext.SessionPRRefInvalid, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := reviewFake(t)
			gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
			opened := 0
			reg := reviewRegistry(t, fake, gate, &opened)
			_, err := runPR(t, reg, tc.args...)
			if want := endText(t, tc.key, tc.want); err == nil || err.Error() != want {
				t.Fatalf("%s = %v, want %q", tc.name, err, want)
			}
			if len(gate.calls) != 0 || opened != 0 || fake.attempts != 0 {
				t.Fatalf("%s asked the gate %d times, opened the forge %d times and wrote %d times, want 0, 0 and 0", tc.name, len(gate.calls), opened, fake.attempts)
			}
		})
	}
}

func TestReviewVerbsEscapeTheValuesTheyRefuse(t *testing.T) {
	const control = "\x1b[2J"
	cases := []struct {
		name  string
		args  []string
		key   clitext.Key
		value string
	}{
		{"side", commentLineArgs("--side", "up"+control), clitext.SessionPRDiffSideInvalid, "up" + control},
		{"path", commentLineArgs("--path", "docs/"+control+"readme.md"), clitext.SessionPRDiffPathInvalid, "docs/" + control + "readme.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if escapeLine(tc.value) == tc.value {
				t.Fatal("the value has no control character to check")
			}
			fake := reviewFake(t)
			gate := &recordingGate{inner: coveringGate(t, prFixtureRepository)}
			opened := 0
			reg := reviewRegistry(t, fake, gate, &opened)
			_, err := runPR(t, reg, tc.args...)
			want := endText(t, tc.key, clitext.Params{clitext.ParamValue: escapeLine(tc.value)})
			if err == nil || err.Error() != want {
				t.Fatalf("comment-line with control characters in %s = %v, want %q", tc.name, err, want)
			}
			if strings.Contains(err.Error(), "\x1b") {
				t.Fatalf("the refusal echoes the control character of the %s unescaped: %q", tc.name, err.Error())
			}
			if len(gate.calls) != 0 || opened != 0 || fake.attempts != 0 {
				t.Fatalf("%s asked the gate %d times, opened the forge %d times and wrote %d times, want 0, 0 and 0", tc.name, len(gate.calls), opened, fake.attempts)
			}
		})
	}
}

func TestReviewVerbsReachAnAgentOnItsOwnSessionOnly(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "release"}}, nil)
	reviews := [][]string{
		{"session", "pr", "ready"},
		{"session", "pr", "resolve", "--thread", "t"},
		{"session", "pr", "comment-line", "--path", "p", "--line", "1", "--body", "b"},
	}
	h := authzHubOver(t, st, productionRegistry(t))
	ctx := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("revue"))
	for _, verb := range reviews {
		own := append(append([]string{}, verb...), "--name", "revue")
		if _, err := h.authorize(ctx, own); err != nil {
			t.Fatalf("an agent was refused %v on its own pull request, although the agent role reaches it as it reaches a reply: %v", verb, err)
		}
		other := append(append([]string{}, verb...), "--name", "release")
		if _, err := h.authorize(ctx, other); err == nil {
			t.Fatalf("a session was admitted to %v on another session", verb)
		}
		if _, err := h.authorize(WithLocalOperator(t.Context()), other); err != nil {
			t.Fatalf("the operator socket was refused %v: %v", verb, err)
		}
	}
}
