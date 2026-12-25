package approvalhook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/echotest"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func TestTheHookPutsTheCallToTheDaemonAsItsSession(t *testing.T) {
	for _, tt := range []struct {
		name string
		in   string
	}{
		{name: "a tool under its own name", in: bashPayload},
		{name: "a tool under the name its backend declares", in: `{"hookEventName":"pre_tool_use","hook_event_name":"PreToolUse","tool_name":"` + backendfixture.ShellTool + `","tool_input":{"command":"git push","description":"push"}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var asked Call
			got := answerOf(t.Context(), t, tt.in, func(needs *Needs) {
				needs.Ask = func(_ context.Context, call Call) (string, bool, error) {
					asked = call
					return `{"decision":"deny","reason":"herrscher: no"}`, true, nil
				}
			})
			want := Call{Session: "s1", Token: "token-s1", Request: approval.Request{Tool: "Bash", Subject: "git push"}}
			if asked != want {
				t.Fatalf("asked %+v, want %+v", asked, want)
			}
			if got.decision != "deny" || got.reason != "herrscher: no" {
				t.Fatalf("got %q/%q, want deny/herrscher: no", got.decision, got.reason)
			}
		})
	}
}

func TestTheHookRefusesACallThatBelongsToNoSession(t *testing.T) {
	for _, tt := range []struct {
		name    string
		missing string
	}{
		{name: "no session", missing: envx.SessionVar},
		{name: "no token", missing: envx.SessionTokenVar},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := answerOf(t.Context(), t, bashPayload, func(needs *Needs) {
				needs.Getenv = func(name string) string {
					if name == tt.missing {
						return ""
					}
					return inSession(name)
				}
			})
			if got.decision != "deny" || !strings.Contains(got.reason, tt.missing) {
				t.Fatalf("got %q/%q, want a refusal naming %s", got.decision, got.reason, tt.missing)
			}
			if got.warned != got.reason {
				t.Fatalf("the warning is %q, want the refusal %q", got.warned, got.reason)
			}
		})
	}
}

func TestTheHookAllowsAnotherEventWithoutLookingForADaemon(t *testing.T) {
	got := answerOf(t.Context(), t, `{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"ls"}}`, func(needs *Needs) {
		needs.Socket = func() string {
			t.Error("the socket was resolved for a call that asks nobody")
			return testSocket
		}
	})
	if got.decision != "allow" {
		t.Fatalf("got %q, want allow", got.decision)
	}
	if !strings.Contains(got.warned, "PostToolUse") {
		t.Fatalf("the warning is %q, want the event it was handed", got.warned)
	}
}

func TestTheHookRefusesWhenNoDaemonListens(t *testing.T) {
	got := answerOf(t.Context(), t, bashPayload, withoutDaemon)
	if got.decision != "deny" || !strings.Contains(got.reason, testSocket) || !strings.Contains(got.warned, testSocket) {
		t.Fatalf("got %+v, want a refusal naming the socket it dialled", got)
	}
}

func TestTheHookSpeaksTheOperatorsLanguage(t *testing.T) {
	got := answerOf(t.Context(), t, bashPayload, withoutDaemon, inFrench)
	if !strings.Contains(got.reason, "aucun démon") || !strings.Contains(got.warned, "aucun démon") {
		t.Fatalf("got %+v, want the french refusal", got)
	}
}

func TestTheHookRefusesACallItCannotRead(t *testing.T) {
	const valid = `{"tool_name":"Bash"}`
	for _, tt := range []struct {
		name string
		in   string
		want string
	}{
		{name: "not json", in: "{not json", want: "could not read the hook payload"},
		{name: "no tool", in: `{"hook_event_name":"PreToolUse"}`, want: "names no tool"},
		{name: "over the limit", in: `{"tool_name":"Bash","tool_input":{"command":"` + strings.Repeat("a", maxInput) + `"}}`, want: "limit"},
		{name: "one byte over the limit", in: valid + strings.Repeat(" ", maxInput+1-len(valid)), want: "limit"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := answerOf(t.Context(), t, tt.in)
			if got.decision != "deny" || !strings.Contains(got.warned, tt.want) {
				t.Fatalf("got %q warned %q, want a refusal saying %q", got.decision, got.warned, tt.want)
			}
		})
	}
}

func TestTheHookRefusesAnAnswerItCannotRead(t *testing.T) {
	const want = "herrscher: could not read the daemon's answer, so this tool call is refused"
	for _, answer := range []string{"maybe", `{"decision":"ask"}`, echotest.Probe} {
		t.Run(answer, func(t *testing.T) {
			assertRefused(t, answerOf(t.Context(), t, bashPayload, answering(answer)), want)
		})
	}
}

func TestTheHookNeverEchoesWhatItCouldNotUse(t *testing.T) {
	for _, tt := range []struct {
		name   string
		in     string
		change func(*Needs)
		want   string
	}{
		{name: "the daemon's answer", in: bashPayload, change: answering(echotest.Probe), want: "herrscher: could not read the daemon's answer, so this tool call is refused"},
		{name: "the daemon's error", in: bashPayload, change: failing(fmt.Errorf("dispatch failed on %s", echotest.Probe)), want: "herrscher: the daemon could not answer, so this tool call is refused"},
		{name: "the call", in: echotest.Probe, change: func(*Needs) {}, want: "herrscher: could not read the hook payload, so this tool call is refused"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := answerOf(t.Context(), t, tt.in, tt.change)
			assertRefused(t, got, tt.want)
			echotest.RequireNoSecretFragment(t, got.raw, echotest.Probe)
		})
	}
}

func TestTheHookBoundsItsAsk(t *testing.T) {
	var left time.Duration
	answerOf(t.Context(), t, bashPayload, func(needs *Needs) {
		needs.Ask = func(ctx context.Context, _ Call) (string, bool, error) {
			deadline, bounded := ctx.Deadline()
			if !bounded {
				t.Error("the hook put no bound on its ask, so the CLI cuts it at its own wait with the tool call run")
			}
			left = time.Until(deadline)
			return `{"decision":"allow"}`, true, nil
		}
	})
	if left > time.Minute {
		t.Fatalf("the ask has %s left, more than its one minute wait", left)
	}
}

func TestTheHookTellsAnUnansweredCallFromACancelledOne(t *testing.T) {
	untilCut := func(needs *Needs) {
		needs.AnswerWait = time.Millisecond
		needs.Ask = func(ctx context.Context, _ Call) (string, bool, error) {
			<-ctx.Done()
			return "", true, ctx.Err()
		}
	}
	for _, tt := range []struct {
		name      string
		cancelled bool
		want      string
	}{
		{name: "nobody answered in time", want: "1ms"},
		{name: "the call was cancelled", cancelled: true, want: "cancelled"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.cancelled {
				cancel()
			}
			got := answerOf(ctx, t, bashPayload, untilCut)
			if got.decision != "deny" || !strings.Contains(got.warned, tt.want) {
				t.Fatalf("got %q warned %q, want a refusal saying %q", got.decision, got.warned, tt.want)
			}
			if strings.Contains(got.warned, "could not answer") || strings.Contains(got.warned, "no daemon is listening") {
				t.Fatalf("the warning %q blames the daemon", got.warned)
			}
		})
	}
}

func TestTheHookAppliesAnAnswerThatArrivesAfterCancellation(t *testing.T) {
	for _, decision := range []string{"deny", "allow"} {
		t.Run(decision, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			got := answerOf(ctx, t, bashPayload, func(needs *Needs) {
				needs.Ask = func(context.Context, Call) (string, bool, error) {
					cancel()
					return `{"decision":"` + decision + `","reason":"herrscher: answered"}`, true, nil
				}
			})
			if got.decision != decision || got.reason != "herrscher: answered" {
				t.Fatalf("got %q/%q, want %q: a delivered answer must not be replaced by the cancellation", got.decision, got.reason, decision)
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("stdout is closed")
}

func TestTheHookReportsADecisionItCannotWrite(t *testing.T) {
	var warn bytes.Buffer
	needs := testNeeds(t, answering(`{"decision":"allow"}`))
	needs.Out, needs.Warn = failingWriter{}, &warn
	if err := New(needs).Answer(t.Context(), strings.NewReader(bashPayload)); err == nil {
		t.Fatal("a decision that could not be written was reported as delivered")
	}
	const want = "herrscher: could not write the allow decision\n"
	if warn.String() != want {
		t.Fatalf("the warning is %q, want %q", warn.String(), want)
	}
}

func TestOnlyAnAllowedShellCommandIsRewritten(t *testing.T) {
	const reading = `{"tool_name":"Read","tool_input":{"command":"git push"}}`
	for _, tt := range []struct {
		name    string
		in      string
		answer  string
		rewrite func(string) (string, bool)
		want    string
	}{
		{name: "an allowed command", in: bashPayload, answer: "allow", rewrite: condensing, want: "condensed git push"},
		{name: "a denied command", in: bashPayload, answer: "deny", rewrite: condensing},
		{name: "another tool", in: reading, answer: "allow", rewrite: condensing},
		{name: "a command left as written", in: bashPayload, answer: "allow", rewrite: func(string) (string, bool) { return "", false }},
		{name: "a hook that rewrites nothing", in: bashPayload, answer: "allow"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := answerOf(t.Context(), t, tt.in, answering(`{"decision":"`+tt.answer+`"}`), func(needs *Needs) { needs.Rewrite = tt.rewrite })
			if got.decision != tt.answer {
				t.Fatalf("decision = %q, want %q", got.decision, tt.answer)
			}
			if tt.want == "" {
				if got.input != nil {
					t.Fatalf("the call was rewritten: %v", got.input)
				}
				return
			}
			if got.input[shellCommand] != tt.want {
				t.Fatalf("the call runs %v, want %q", got.input, tt.want)
			}
		})
	}
}

func TestARewrittenCommandKeepsTheOtherInputs(t *testing.T) {
	got := answerOf(t.Context(), t, `{"tool_name":"Bash","tool_input":{"command":"rg foo","description":"look"}}`, answering(`{"decision":"allow"}`), func(needs *Needs) { needs.Rewrite = condensing })
	if got.input["description"] != "look" || got.input[shellCommand] != "condensed rg foo" {
		t.Fatalf("the call runs with %v, want the description kept", got.input)
	}
}

func TestAnUnansweredCallIsNeverRewritten(t *testing.T) {
	if got := answerOf(t.Context(), t, bashPayload, withoutDaemon, func(needs *Needs) { needs.Rewrite = condensing }); got.input != nil {
		t.Fatalf("a call without an answer was rewritten: %v", got.input)
	}
}

func TestAReasonFromOutsideRefusesTheCall(t *testing.T) {
	var out, warn bytes.Buffer
	needs := testNeeds(t)
	needs.Out, needs.Warn = &out, &warn
	if err := New(needs).Refuse("the state file is unreadable"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"deny"`) || !strings.Contains(out.String(), "the state file is unreadable") {
		t.Fatalf("the decision is %s, want a refusal with its reason", out.String())
	}
	if warn.String() != "the state file is unreadable\n" {
		t.Fatalf("the warning is %q", warn.String())
	}
}

func TestACallThatCannotBeReadToItsEndIsRefused(t *testing.T) {
	var out bytes.Buffer
	needs := testNeeds(t)
	needs.Out, needs.Warn = &out, io.Discard
	broken := io.MultiReader(strings.NewReader(bashPayload), brokenReader{})
	if err := New(needs).Answer(t.Context(), broken); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"deny"`) {
		t.Fatalf("the decision is %s, want deny", out.String())
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("stdin is closed") }

func condensing(command string) (string, bool) { return "condensed " + command, true }
