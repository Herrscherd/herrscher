package bridge

import (
	"context"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	frenchFloorRefusal  = "Le budget du menu des compétences (1 jetons) est inférieur aux"
	englishFloorRefusal = "The skills menu budget (1 tokens) is below the"
)

func sequenceBudget(budgets ...SkillBudget) func() (SkillBudget, error) {
	calls := 0
	return func() (SkillBudget, error) {
		budget := budgets[min(calls, len(budgets)-1)]
		calls++
		return budget, nil
	}
}

func menuFloorFor(eng SkillEngine, messages *bridgeMessages) int {
	return max(
		eng.MenuFloor(newSkillNotices(i18n.English, messages).MenuMore),
		eng.MenuFloor(newSkillNotices(i18n.French, messages).MenuMore),
	)
}

func refusedReplies(events []contracts.Event) []string {
	var texts []string
	for i := range events {
		if events[i].Outcome == contracts.TurnFailed {
			texts = append(texts, events[i].Text)
		}
	}
	return texts
}

func TestMenuFloorIsCheckedAgainstTheBudgetOfEveryTurn(t *testing.T) {
	cases := []struct {
		language string
		want     string
	}{
		{language: "en", want: englishFloorRefusal},
		{language: "fr", want: frenchFloorRefusal},
	}
	for _, tc := range cases {
		t.Run(tc.language, func(t *testing.T) {
			isolateBridgeConfig(t, fmt.Sprintf(`{"language":%q}`, tc.language))
			workspace := t.TempDir()
			writeDemoSkill(t, workspace, "DEMO BODY\n")
			floor := menuFloorFor(skills.NewEngine(skills.Roots(workspace, nil)), newBridgeMessages(testLogger()))
			session := budgetedSkillSession(plainBackend{}, workspace, sequenceBudget(SkillBudget{Menu: floor}, SkillBudget{Menu: 1}))

			in := make(chan contracts.Event, 3)
			in <- contracts.Event{T: eventwire.EventLanguage, Value: tc.language}
			in <- contracts.Event{T: eventwire.EventInput, Text: "first turn"}
			in <- contracts.Event{T: eventwire.EventInput, Text: "second turn"}
			close(in)
			sink := &recordSink{}
			runHubTurnsCtl(context.Background(), in, sink, plainBackend{}, nil, &turnController{}, sessionAffordances(session), nil)

			refusals := refusedReplies(sink.events)
			if len(refusals) != 1 {
				t.Fatalf("refused turns = %d, want exactly the second turn refused: %q", len(refusals), refusals)
			}
			if !strings.Contains(refusals[0], tc.want) {
				t.Fatalf("refusal must be rendered in %s as %q, got %q", tc.language, tc.want, refusals[0])
			}
		})
	}
}

func sessionAffordances(session *skillSession) affordances {
	return affordances{log: testLogger(), skillSess: session, messages: session.messages}
}
