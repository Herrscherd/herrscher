package approvalview

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

func TestEveryDenialIsToldToTheAgentInItsLanguage(t *testing.T) {
	for _, tt := range []struct {
		name   string
		denial approvaldesk.Denial
		want   string
	}{
		{name: "policy", denial: approvaldesk.Denial{Cause: approvaldesk.ByPolicy}, want: "herrscher : Bash(git push) a été refusé par la politique"},
		{name: "plan mode", denial: approvaldesk.Denial{Cause: approvaldesk.ByPlanMode}, want: "herrscher : Bash(git push) a été refusé : cette session est en mode plan, qui ne fait que lire ; écrivez le plan, l'opérateur le valide avant toute écriture"},
		{name: "person", denial: approvaldesk.Denial{Cause: approvaldesk.ByPerson}, want: "herrscher : Bash(git push) a été refusé par l'opérateur"},
		{name: "person with a reason", denial: approvaldesk.Denial{Cause: approvaldesk.ByPerson, Reason: "utilise make clean"}, want: "herrscher : Bash(git push) a été refusé par l'opérateur : utilise make clean"},
		{name: "timeout", denial: approvaldesk.Denial{Cause: approvaldesk.ByTimeout, Wait: 50 * time.Millisecond}, want: "herrscher : personne n'a répondu dans 50ms, donc Bash(git push) est refusé"},
		{name: "end of turn", denial: approvaldesk.Denial{Cause: approvaldesk.ByEndOfTurn}, want: "herrscher : l'attente d'approbation a pris fin, donc Bash(git push) est refusé"},
		{name: "full desk", denial: approvaldesk.Denial{Cause: approvaldesk.ByFullDesk, Limit: 40}, want: "herrscher : Bash(git push) a été refusé : 40 appels d'outils de la flotte sont déjà en attente d'un humain, c'est la limite ; chaque réponse libère une place"},
		{name: "full session", denial: approvaldesk.Denial{Cause: approvaldesk.ByFullSession, Session: "s1", Limit: 8}, want: "herrscher : Bash(git push) a été refusé : la session « s1 » a déjà 8 appels d'outils qui sont en attente d'un humain, c'est la limite ; attendez leurs réponses, et demandez moins de choses à la fois"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := DenialText(clitext.NewMessages(), i18n.French, tt.denial, "Bash(git push)"); got != tt.want {
				t.Fatalf("denial = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEveryTroubleIsWarnedInTheOperatorsLanguage(t *testing.T) {
	boom := errors.New("boom")
	rule := approval.Rule{Decision: approval.Allow, Tool: "Bash", Pattern: "git push"}
	for _, tt := range []struct {
		name    string
		trouble approvaldesk.Trouble
		want    string
	}{
		{name: "no judge", trouble: approvaldesk.Trouble{Problem: approvaldesk.NoJudge}, want: "approbations : le mode smart n'a pas de modèle pour évaluer Bash(git push), il est donc décidé comme en mode demande"},
		{name: "judge failed", trouble: approvaldesk.Trouble{Problem: approvaldesk.JudgeFailed, Err: boom}, want: "approbations : le mode smart n'a pas pu évaluer Bash(git push), il est donc décidé comme en mode demande : boom"},
		{name: "session stopped", trouble: approvaldesk.Trouble{Problem: approvaldesk.SessionStopped, Session: "s1"}, want: "approbations : Bash(git push) a été autorisé une fois : la session « s1 » ne tourne pas, elle ne peut donc pas retenir la réponse"},
		{name: "inexact subject", trouble: approvaldesk.Trouble{Problem: approvaldesk.SubjectInexact}, want: "approbations : Bash(git push) a été autorisé une fois : il n'a pas de sujet exact qu'une règle puisse nommer sans couvrir plus que cette demande"},
		{name: "wait shortened", trouble: approvaldesk.Trouble{Problem: approvaldesk.WaitShortened, Wait: time.Hour, Bound: 9 * time.Minute}, want: "herrscher : l'attente d'approbation de 1h0m0s dépasse l'appel qui la demande, elle est donc coupée à 9m0s"},
		{name: "grant not counted", trouble: approvaldesk.Trouble{Problem: approvaldesk.GrantNotCounted, Err: boom}, want: "approbations : la réponse a été remise mais le compte des accords du jour n'a pas pu être enregistré : boom"},
		{name: "hidden subject", trouble: approvaldesk.Trouble{Problem: approvaldesk.SubjectHidden}, want: "approbations : Bash(git push) a été autorisé une fois : son sujet est affiché masqué, donc aucune règle n'est écrite, car une règle ne doit ni garder la partie cachée ni accepter n'importe quelle valeur à sa place"},
		{name: "rule not kept", trouble: approvaldesk.Trouble{Problem: approvaldesk.RuleNotKept, Rule: rule, Err: boom}, want: "approbations : Bash(git push) a été autorisé une fois : la règle « " + rule.String() + " » n'a pas été enregistrée : boom"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.trouble.Request = approval.Request{Tool: "Bash", Subject: "git push"}
			if got := TroubleText(clitext.NewMessages(), i18n.French, tt.trouble); got != tt.want {
				t.Fatalf("warning = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAWaitIsWrittenForAHuman(t *testing.T) {
	cases := []struct {
		wait time.Duration
		want string
	}{
		{0, "0ms"},
		{50 * time.Millisecond, "50ms"},
		{999 * time.Millisecond, "999ms"},
		{time.Second, "1s"},
		{1100 * time.Millisecond, "1s"},
		{1500 * time.Millisecond, "2s"},
		{59 * time.Second, "59s"},
		{59*time.Second + 600*time.Millisecond, "1m"},
		{90 * time.Second, "1m30s"},
		{810 * time.Second, "13m30s"},
		{59*time.Minute + 59*time.Second, "59m59s"},
		{59*time.Minute + 59*time.Second + 600*time.Millisecond, "1h"},
		{time.Hour, "1h"},
		{90 * time.Minute, "1h30m"},
		{2*time.Hour + 5*time.Second, "2h5s"},
		{3*time.Hour + 2*time.Minute + time.Second, "3h2m1s"},
	}
	for _, c := range cases {
		if got := humanWait(c.wait); got != c.want {
			t.Errorf("humanWait(%v) = %q, want %q", c.wait, got, c.want)
		}
	}
}
