package host

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestAHostRefusalGivesItsReasonInFrenchForEachKind(t *testing.T) {
	cases := []struct {
		name    string
		refusal authz.Refusal
		want    string
	}{
		{
			name:    "other session",
			refusal: authz.Refusal{Kind: authz.RefusalOtherSession, Verb: "approve rule", Session: "revue", OwnSession: "sien"},
			want:    "herrscher : `approve rule` désigne la session « revue », et vous êtes la session « sien ». Une session n'atteint qu'elle-même et les sessions qu'elle a déléguées, rien d'autre.",
		},
		{
			name:    "other person",
			refusal: authz.Refusal{Kind: authz.RefusalOtherPerson, Verb: "session send", Session: "revue", Owner: "sam", Principal: "chat:1", Person: "alex"},
			want:    "herrscher : `session send` désigne la session « revue », qui appartient à « sam », et chat:1 agit pour « alex ».",
		},
		{
			name:    "needs role",
			refusal: authz.Refusal{Kind: authz.RefusalNeedsRole, Verb: "approve allow", Principal: "chat:1", Held: authz.Human(authz.RoleViewer), Needed: authz.RoleOperator},
			want:    "herrscher : `approve allow` demande le rôle `operator`, et chat:1 a le rôle `viewer`.",
		},
		{
			name:    "no role",
			refusal: authz.Refusal{Kind: authz.RefusalNoRole, Verb: "x y"},
			want:    "herrscher : aucun rôle ne peut lancer `x y`.",
		},
		{
			name:    "never for a session",
			refusal: authz.Refusal{Kind: authz.RefusalNeverForSession, Verb: "role grant"},
			want:    "herrscher : `role grant` ne se lance jamais pour une session, même avec l'accord de l'opérateur : elle accorde des droits ou répond à une approbation.",
		},
		{
			name:    "session create",
			refusal: authz.Refusal{Kind: authz.RefusalSessionCreate, Verb: "session create"},
			want:    "herrscher : `session create` n'est pas une action qu'une session peut lancer. Pour déléguer, lancez `herrscher session delegate --agent <agent> --task <tâche>` depuis votre shell : le worker ouvert exécute un agent enregistré, donc il répond à une politique comme vous.",
		},
		{
			name:    "session unnamed",
			refusal: authz.Refusal{Kind: authz.RefusalSessionUnnamed, Verb: "session close"},
			want:    "herrscher : `session close` ne nomme aucune session. Une session nomme la session sur laquelle elle agit, pour que le démon distingue les siennes des autres.",
		},
		{
			name:    "no principal",
			refusal: authz.Refusal{Kind: authz.RefusalNoPrincipal, Verb: "session close"},
			want:    "herrscher : `session close` demande un appelant identifié : un appel sans identité ne lance aucun verbe qui modifie quoi que ce soit.",
		},
		{
			name:    "session alone",
			refusal: authz.Refusal{Kind: authz.RefusalSessionAlone, Verb: "approve rule"},
			want:    "herrscher : `approve rule` n'est pas une action qu'une session peut lancer seule. Elle est soumise à l'opérateur quand le démon peut demander, l'opérateur peut accorder à cette session le rôle `steward`, ou la lancer pour vous.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := &accessDeniedError{Refusal: tc.refusal}
			french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err)
			if french.Error() != tc.want {
				t.Fatalf("french = %q, want %q", french.Error(), tc.want)
			}
			if _, typed := errors.AsType[*accessDeniedError](french); !typed {
				t.Fatal("the localized refusal lost its access denied type, which the audit reads")
			}
		})
	}
}

func TestARefusedParameterKeptForTheOperatorIsFrenchAndNamesItsFlag(t *testing.T) {
	refused := fmt.Errorf("--author: %w", connectors.ErrOperatorOnlyParam)
	french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, refused).Error()
	if !strings.Contains(french, "--author") || !strings.Contains(french, "seul l'opérateur donne ce paramètre, jamais une session") {
		t.Fatalf("french = %q, want the flag and the reason in French", french)
	}
}

func TestAHostRefusalForAnEffectTheHostDoesNotKnowIsFrench(t *testing.T) {
	french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, connectors.ErrUnknownEffect).Error()
	if !strings.Contains(french, "le connecteur déclare un effet que cet hôte ne connaît pas") {
		t.Fatalf("french = %q, want the unknown effect reason in French", french)
	}
	if strings.Contains(french, connectors.ErrUnknownEffect.Error()) {
		t.Fatalf("french = %q, still carries the English sentence", french)
	}
	if _, signIn := OAuthSignInKey(connectors.ErrUnknownEffect); signIn {
		t.Fatal("an unknown effect is a refusal of access, not a failed browser sign in")
	}
}
