package approvaldesk_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

func TestADenyRuleIsAnsweredWithoutAPerson(t *testing.T) {
	for _, denied := range []struct {
		mode  approval.Mode
		cause approvaldesk.Cause
	}{{approval.ModeAsk, approvaldesk.ByPolicy}, {approval.ModePlan, approvaldesk.ByPlanMode}} {
		o := openOffice()
		question := asking("review", push())
		question.Mode, question.Policy = denied.mode, approval.Policy{{Decision: approval.Deny, Tool: "Bash"}}
		decision, denial := o.desk.Decide(t.Context(), question)
		if decision != approval.Deny || denial.Cause != denied.cause {
			t.Errorf("in %s, a denied call = %s with %+v, want cause %d", denied.mode, decision, denial, denied.cause)
		}
		if len(o.session.shown) != 0 {
			t.Errorf("in %s, a denied call was shown to a person", denied.mode)
		}
	}
}

type answeredRequest struct {
	answer  approvaldesk.Answer
	want    verdict
	outcome approvaldesk.Outcome
	grants  int
}

func TestTheAnswerOfAPersonDecides(t *testing.T) {
	for _, answered := range []answeredRequest{
		{approvaldesk.Answer{Scope: approvaldesk.Once}, verdict{decision: approval.Allow}, approvaldesk.Allowed, 1},
		{approvaldesk.Answer{Scope: approvaldesk.ForSession}, verdict{decision: approval.Allow}, approvaldesk.Allowed, 1},
		{approvaldesk.Answer{Scope: approvaldesk.Always}, verdict{decision: approval.Allow}, approvaldesk.Allowed, 1},
		{
			approvaldesk.Answer{Scope: approvaldesk.Refused, Reason: "test first"},
			verdict{decision: approval.Deny, denial: approvaldesk.Denial{Cause: approvaldesk.ByPerson, Reason: "test first"}},
			approvaldesk.Denied, 0,
		},
	} {
		synctest.Test(t, func(t *testing.T) { decideWith(t, answered) })
	}
}

func decideWith(t *testing.T, answered answeredRequest) {
	t.Helper()
	o := openOffice()
	decided := o.submit(t.Context(), asking("review", push()))
	if !o.desk.Settle(o.onlyWaiting(t).ID, answered.answer) {
		t.Fatal("the answer was not taken")
	}
	if got := <-decided; got != answered.want {
		t.Errorf("answer %+v = %+v, want %+v", answered.answer, got, answered.want)
	}
	if !slices.Equal(o.session.outcomes, []approvaldesk.Outcome{answered.outcome}) {
		t.Errorf("answer %+v closed the request with %v, want %d", answered.answer, o.session.outcomes, answered.outcome)
	}
	if o.ledger.grants != answered.grants {
		t.Errorf("answer %+v counted %d grants, want %d", answered.answer, o.ledger.grants, answered.grants)
	}
	if len(o.desk.Waiting()) != 0 {
		t.Errorf("answer %+v left the request waiting", answered.answer)
	}
}

func TestARequestIsShownWithItsDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		asked := time.Now()
		decided := o.submit(t.Context(), asking("review", push()))
		want := approvaldesk.Waiting{ID: "request-1", Session: "review", Request: push(), Asked: asked, Deadline: asked.Add(time.Minute)}
		if !slices.Equal(o.session.shown, []approvaldesk.Waiting{want}) {
			t.Errorf("shown = %+v, want %+v", o.session.shown, want)
		}
		if found, known := o.desk.Find(want.ID); !known || found != want {
			t.Errorf("found %+v, %t, want %+v", found, known, want)
		}
		o.desk.Settle(want.ID, approvaldesk.Answer{Scope: approvaldesk.Refused})
		<-decided
		if _, known := o.desk.Find(want.ID); known {
			t.Error("an answered request is still found")
		}
	})
}

func TestARequestNobodyAnswersIsDenied(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		decision, denial := o.desk.Decide(t.Context(), asking("review", push()))
		if want := (approvaldesk.Denial{Cause: approvaldesk.ByTimeout, Wait: time.Minute}); decision != approval.Deny || denial != want {
			t.Errorf("decision = %s, %+v, want deny, %+v", decision, denial, want)
		}
		if !slices.Equal(o.session.outcomes, []approvaldesk.Outcome{approvaldesk.Expired}) {
			t.Errorf("closed with %v, want expired", o.session.outcomes)
		}
		if o.desk.Settle("request-1", approvaldesk.Answer{Scope: approvaldesk.ForSession}) || len(o.session.agreed) != 0 {
			t.Error("a late answer was taken")
		}
	})
}

func TestATurnThatStopsEndsItsRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		turn, stop := context.WithCancel(t.Context())
		decided := o.submit(turn, asking("review", push()))
		stop()
		if got := <-decided; got.denial.Cause != approvaldesk.ByEndOfTurn {
			t.Errorf("denial = %+v, want the end of the turn", got.denial)
		}
		if !slices.Equal(o.session.outcomes, []approvaldesk.Outcome{approvaldesk.Ended}) {
			t.Errorf("closed with %v, want ended", o.session.outcomes)
		}
	})
}

func TestAnAnswerAtTheDeadlineIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		decided := o.submit(t.Context(), asking("review", push()))
		time.Sleep(time.Minute)
		if o.desk.Settle("request-1", approvaldesk.Answer{Scope: approvaldesk.ForSession}) {
			t.Error("an answer at the deadline was taken")
		}
		if got := <-decided; got.decision != approval.Deny {
			t.Errorf("decision = %s, want deny", got.decision)
		}
		if o.ledger.grants != 0 || len(o.session.agreed) != 0 {
			t.Errorf("a refused answer left %d grants and %v agreed", o.ledger.grants, o.session.agreed)
		}
	})
}

func TestOnlyTheFirstAnswerIsTaken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		if o.desk.Settle("nobody", approvaldesk.Answer{Scope: approvaldesk.Once}) {
			t.Error("an answer to an unknown request was taken")
		}
		decided := o.submit(t.Context(), asking("review", push()))
		first := o.desk.Settle("request-1", approvaldesk.Answer{Scope: approvaldesk.Refused})
		second := o.desk.Settle("request-1", approvaldesk.Answer{Scope: approvaldesk.Once})
		if !first || second {
			t.Errorf("answers taken = %t, %t, want only the first", first, second)
		}
		if got := <-decided; got.decision != approval.Deny || o.ledger.grants != 0 {
			t.Errorf("decision = %s with %d grants, want deny with none", got.decision, o.ledger.grants)
		}
	})
}

func TestASessionThatWaitsTooMuchIsDenied(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		for range perSession {
			o.submit(t.Context(), asking("review", push()))
		}
		_, denial := o.desk.Decide(t.Context(), asking("review", push()))
		if want := (approvaldesk.Denial{Cause: approvaldesk.ByFullSession, Session: "review", Limit: perSession}); denial != want {
			t.Errorf("denial = %+v, want %+v", denial, want)
		}
		o.submit(t.Context(), asking("neighbour", push()))
		if waiting := len(o.desk.Waiting()); waiting != perSession+1 {
			t.Errorf("%d requests wait, want %d: another session keeps its places", waiting, perSession+1)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if waiting := len(o.desk.Waiting()); waiting != 0 {
			t.Errorf("%d requests wait after their deadline, want none", waiting)
		}
	})
}

func TestAFullDeskDeniesEverySession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		for index := range perDesk {
			o.submit(t.Context(), asking("session-"+string(rune('a'+index/perSession)), push()))
		}
		_, denial := o.desk.Decide(t.Context(), asking("review", push()))
		if want := (approvaldesk.Denial{Cause: approvaldesk.ByFullDesk, Limit: perDesk}); denial != want {
			t.Errorf("denial = %+v, want %+v", denial, want)
		}
		if len(o.session.shown) != 0 {
			t.Error("a request without a place was shown")
		}
		time.Sleep(time.Minute)
		synctest.Wait()
	})
}

func TestAWaitIsCutToWhatTheCallerCanStand(t *testing.T) {
	for _, bounded := range []struct {
		bound, waited time.Duration
		problems      []approvaldesk.Problem
	}{
		{0, time.Minute, nil},
		{time.Hour, time.Minute, nil},
		{time.Minute, time.Minute, nil},
		{time.Second, time.Second, []approvaldesk.Problem{approvaldesk.WaitShortened}},
	} {
		synctest.Test(t, func(t *testing.T) {
			o := openOffice()
			question := asking("review", push())
			question.Bound = bounded.bound
			started := time.Now()
			_, denial := o.desk.Decide(t.Context(), question)
			if elapsed := time.Since(started); elapsed != bounded.waited || denial.Wait != bounded.waited {
				t.Errorf("a bound of %s waited %s and said %s, want %s", bounded.bound, elapsed, denial.Wait, bounded.waited)
			}
			if !slices.Equal(o.problems(), bounded.problems) {
				t.Errorf("a bound of %s reported %+v, want %v", bounded.bound, o.troubles, bounded.problems)
			}
		})
	}
}

func TestAReminderIsSentOnce(t *testing.T) {
	for _, reminded := range []struct {
		after time.Duration
		want  []string
	}{{0, nil}, {time.Second, []string{"request-1"}}, {time.Hour, nil}} {
		synctest.Test(t, func(t *testing.T) {
			o := openOffice()
			o.reminderAfter = reminded.after
			o.desk.Decide(t.Context(), asking("review", push()))
			if !slices.Equal(o.session.reminded, reminded.want) {
				t.Errorf("a delay of %s reminded %v, want %v", reminded.after, o.session.reminded, reminded.want)
			}
		})
	}
}

func TestACallAgreedForItsSessionIsNotAskedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		decided := o.submit(t.Context(), asking("review", push()))
		o.desk.Settle("request-1", approvaldesk.Answer{Scope: approvaldesk.ForSession})
		<-decided
		if decision, _ := o.desk.Decide(t.Context(), asking("review", push())); decision != approval.Allow || len(o.session.shown) != 1 {
			t.Errorf("the same call = %s after %d questions, want allow after 1", decision, len(o.session.shown))
		}
		if decision, _ := o.desk.Decide(t.Context(), asking("neighbour", push())); decision != approval.Deny {
			t.Errorf("another session inherited the answer: %s", decision)
		}
	})
}

func TestAPersonDecidesWhatIsReservedToPeople(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		reserved := approval.Request{Tool: "Bash", Subject: "herrscher device approve ABCDE-FGHJK"}
		o.session.agreed = append(o.session.agreed, reserved)
		question := asking("review", reserved)
		question.Policy, question.Mode = approval.Policy{{Decision: approval.Allow, Tool: "Bash"}}, approval.ModeBypass
		decided := o.submit(t.Context(), question)
		if !o.desk.Settle(o.onlyWaiting(t).ID, approvaldesk.Answer{Scope: approvaldesk.Refused}) {
			t.Fatal("the answer was not taken")
		}
		if got := <-decided; got.decision != approval.Deny {
			t.Errorf("decision = %s: no rule, mode or earlier answer replaces the person", got.decision)
		}
	})
}

func TestSmartModeFollowsTheRatedRisk(t *testing.T) {
	failure := errors.New("no reply")
	for _, rated := range []struct {
		name     string
		risk     approval.Risk
		err      error
		asked    int
		problems []approvaldesk.Problem
	}{
		{"low", approval.RiskLow, nil, 0, nil},
		{"medium", approval.RiskMedium, nil, 1, nil},
		{"high", approval.RiskHigh, nil, 1, nil},
		{"no judge", 0, approvaldesk.ErrNoJudge, 0, []approvaldesk.Problem{approvaldesk.NoJudge}},
		{"failure", 0, failure, 0, []approvaldesk.Problem{approvaldesk.JudgeFailed}},
	} {
		t.Run(rated.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o := openOffice()
				o.judge = func() (approval.Risk, error) { return rated.risk, rated.err }
				question := asking("review", push())
				question.Mode, question.Policy = approval.ModeSmart, nil
				o.desk.Decide(t.Context(), question)
				if len(o.session.shown) != rated.asked || !slices.Equal(o.problems(), rated.problems) {
					t.Errorf("%d questions and troubles %+v, want %d and %v", len(o.session.shown), o.troubles, rated.asked, rated.problems)
				}
			})
		})
	}
}

func TestSmartModeRatesACallOncePerSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		o.judge = func() (approval.Risk, error) { return approval.RiskMedium, nil }
		question := asking("review", push())
		question.Mode, question.Policy = approval.ModeSmart, nil
		o.desk.Decide(t.Context(), question)
		o.desk.Decide(t.Context(), question)
		if o.judged != 1 || len(o.session.shown) != 2 {
			t.Errorf("%d ratings for %d questions, want 1 for 2", o.judged, len(o.session.shown))
		}
	})
}

func TestSmartModeRatesNeitherAReadNorACallThatARuleNames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		read := asking("review", approval.Request{Tool: "Read", Subject: "/work/a.go"})
		read.Mode, read.Policy = approval.ModeSmart, nil
		if decision, _ := o.desk.Decide(t.Context(), read); decision != approval.Allow {
			t.Errorf("a read = %s, want allow", decision)
		}
		named := asking("review", push())
		named.Mode = approval.ModeSmart
		o.desk.Decide(t.Context(), named)
		if o.judged != 0 || len(o.troubles) != 0 {
			t.Errorf("%d ratings and troubles %+v, want none", o.judged, o.troubles)
		}
	})
}

func TestAnAnswerForEverySessionKeepsAnExactRule(t *testing.T) {
	for _, kept := range []struct {
		name     string
		request  approval.Request
		err      error
		rules    []string
		problems []approvaldesk.Problem
	}{
		{"exact", push(), nil, []string{"allow Bash(git push origin main)"}, nil},
		{"wildcard", approval.Request{Tool: "Bash", Subject: "rm -rf *"}, nil, nil, []approvaldesk.Problem{approvaldesk.SubjectInexact}},
		{"hidden", approval.Request{Tool: "Herrscher", Subject: "env set K hunter2", Shown: "env set K …"}, nil, nil, []approvaldesk.Problem{approvaldesk.SubjectHidden}},
		{"not stored", push(), io.ErrShortWrite, nil, []approvaldesk.Problem{approvaldesk.RuleNotKept}},
	} {
		t.Run(kept.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o := openOffice()
				o.rules.err = kept.err
				decided := o.submit(t.Context(), asking("review", kept.request))
				o.desk.Settle("request-1", approvaldesk.Answer{Scope: approvaldesk.Always})
				if got := <-decided; got.decision != approval.Allow {
					t.Errorf("decision = %s, want allow whatever happens to the rule", got.decision)
				}
				var rules []string
				for _, rule := range o.rules.rules {
					rules = append(rules, rule.String())
				}
				if !slices.Equal(rules, kept.rules) || !slices.Equal(o.problems(), kept.problems) {
					t.Errorf("rules %v and troubles %+v, want %v and %v", rules, o.troubles, kept.rules, kept.problems)
				}
			})
		})
	}
}

func TestAnAnswerForAStoppedSessionAllowsOnceAndSaysSo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		decided := o.submit(t.Context(), asking("stopped", push()))
		o.desk.Settle("request-1", approvaldesk.Answer{Scope: approvaldesk.ForSession})
		if got := <-decided; got.decision != approval.Allow {
			t.Errorf("decision = %s, want allow", got.decision)
		}
		if want := (approvaldesk.Trouble{Problem: approvaldesk.SessionStopped, Request: push(), Session: "stopped"}); len(o.troubles) != 1 || !sameTrouble(o.troubles[0], want) {
			t.Errorf("troubles = %+v, want %+v", o.troubles, want)
		}
	})
}

func sameTrouble(left, right approvaldesk.Trouble) bool {
	return left.Problem == right.Problem && left.Request == right.Request && left.Session == right.Session
}

func TestAGrantThatCannotBeCountedIsStillGiven(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice()
		o.ledger.err = io.ErrShortWrite
		decided := o.submit(t.Context(), asking("review", push()))
		if !o.desk.Settle("request-1", approvaldesk.Answer{Scope: approvaldesk.Once}) {
			t.Fatal("the answer was not taken")
		}
		if got := <-decided; got.decision != approval.Allow {
			t.Errorf("decision = %s, want allow", got.decision)
		}
		if len(o.troubles) != 1 || o.troubles[0].Problem != approvaldesk.GrantNotCounted || !errors.Is(o.troubles[0].Err, io.ErrShortWrite) {
			t.Errorf("troubles = %+v, want the failed count", o.troubles)
		}
	})
}

func TestAnAllowAnsweredFromRemoteIsCountedAsRemote(t *testing.T) {
	for origin, want := range map[string]int{"remote": 1, "local": 0} {
		synctest.Test(t, func(t *testing.T) {
			o := openOffice()
			decided := o.submit(t.Context(), asking("review", push()))
			answer := approvaldesk.Answer{Scope: approvaldesk.Once, Remote: origin == "remote"}
			if !o.desk.Settle(o.onlyWaiting(t).ID, answer) {
				t.Fatal("the answer was not taken")
			}
			<-decided
			if o.ledger.grants != 1 || o.ledger.remote != want {
				t.Errorf("origin %s counted %d grants and %d remote, want 1 and %d", origin, o.ledger.grants, o.ledger.remote, want)
			}
		})
	}
}
