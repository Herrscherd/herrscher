package sessioncmd

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
)

type askedBudgets struct {
	err    error
	alone  []string
	cohort []string
	change budget.Change
}

func (b *askedBudgets) Set(name string, change budget.Change) error {
	b.alone, b.change = append(b.alone, name), change
	return b.err
}

func (b *askedBudgets) SetCohort(name string, change budget.Change) (int, error) {
	b.cohort, b.change = append(b.cohort, name), change
	return 3, b.err
}

func setBudget(t *testing.T, budgets Budgets, lang i18n.Language, args ...string) (string, error) {
	t.Helper()
	return run(t, func(messages *clitext.Messages, name func(verb string) contracts.Name) contracts.LeafNode {
		return SetBudget(name, BudgetNeeds{Messages: messages, Language: func() i18n.Language { return lang }, Budgets: budgets})
	}, lang, append([]string{"set-budget"}, args...)...)
}

func TestSetBudgetReadsEveryCap(t *testing.T) {
	budgets := &askedBudgets{}
	reply, err := setBudget(t, budgets, i18n.French, "--name", "alpha", "--cost-cap", "4.5", "--token-cap", "100", "--cohort-cost-cap", "9", "--cohort-token-cap", "0")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "budget mis à jour pour 1 session") {
		t.Fatalf("reply = %q, want one session told in French", reply)
	}
	asked := budgets.change
	if asked.Cost == nil || asked.Tokens == nil || asked.CohortCost == nil || asked.CohortTokens == nil {
		t.Fatalf("change = %+v, want the four caps", asked)
	}
	if *asked.Cost != 4.5 || *asked.Tokens != 100 || *asked.CohortCost != 9 || *asked.CohortTokens != 0 {
		t.Fatalf("change = %v, %v, %v, %v", *asked.Cost, *asked.Tokens, *asked.CohortCost, *asked.CohortTokens)
	}
	if len(budgets.alone) != 1 || budgets.alone[0] != "alpha" || len(budgets.cohort) != 0 {
		t.Fatalf("asked alone %v, tree %v, want alpha alone", budgets.alone, budgets.cohort)
	}
}

func TestSetBudgetLeavesTheCapsItIsNotGiven(t *testing.T) {
	budgets := &askedBudgets{}
	if _, err := setBudget(t, budgets, i18n.English, "--name", "alpha", "--token-cap", "100"); err != nil {
		t.Fatal(err)
	}
	if budgets.change.Tokens == nil || budgets.change.Cost != nil || budgets.change.CohortCost != nil || budgets.change.CohortTokens != nil {
		t.Fatalf("change = %+v, want the token cap alone", budgets.change)
	}
}

func TestSetBudgetReachesTheWholeTree(t *testing.T) {
	budgets := &askedBudgets{}
	reply, err := setBudget(t, budgets, i18n.English, "--name", "alpha", "--cost-cap", "4", "--scope", "cohort")
	if err != nil || !strings.Contains(reply, "3 sessions") {
		t.Fatalf("reply = %q, err = %v, want the three sessions counted", reply, err)
	}
	if len(budgets.cohort) != 1 || budgets.cohort[0] != "alpha" || len(budgets.alone) != 0 {
		t.Fatalf("asked alone %v, tree %v, want the tree of alpha", budgets.alone, budgets.cohort)
	}
}

func TestSetBudgetRefusesACapItCannotRead(t *testing.T) {
	for flag, value := range map[string]string{
		"--cost-cap":         "beaucoup",
		"--token-cap":        "-1",
		"--cohort-cost-cap":  "5€",
		"--cohort-token-cap": "1.5",
	} {
		budgets := &askedBudgets{}
		_, err := setBudget(t, budgets, i18n.English, "--name", "alpha", flag+"="+value)
		if err == nil || !strings.Contains(err.Error(), value) {
			t.Errorf("%s %s: err = %v, want the value refused", flag, value, err)
		}
		if len(budgets.alone) != 0 {
			t.Errorf("%s %s: still changed %v", flag, value, budgets.alone)
		}
	}
}

func TestSetBudgetTellsWhyItFailed(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want []string
	}{
		{"an unknown session", &roster.NotFoundError{Name: "ghost"}, []string{"ghost"}},
		{"a budget not recorded", &budget.SaveError{Session: "alpha", Cause: errors.New("disk full")}, []string{"persist budget for alpha", "disk full"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := setBudget(t, &askedBudgets{err: tc.err}, i18n.English, "--name", "alpha", "--cost-cap", "1")
			if err == nil {
				t.Fatal("the failure was not told")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("err = %q, want %q told", err, want)
				}
			}
		})
	}
}
