package host

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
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
			refusal: authz.Refusal{Kind: authz.RefusalSessionCreate, Key: clitext.HostFaultRefusalSessionCreate, Verb: "session create"},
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
			err := &admission.DeniedError{Refusal: tc.refusal}
			french := errortext.Localize(clitext.NewMessages(), i18n.French, err)
			if french.Error() != tc.want {
				t.Fatalf("french = %q, want %q", french.Error(), tc.want)
			}
			if _, typed := errors.AsType[*admission.DeniedError](french); !typed {
				t.Fatal("the localized refusal lost its access denied type, which the audit reads")
			}
		})
	}
}

func TestAConnectorRefusalIsFrench(t *testing.T) {
	cases := map[string]struct {
		refusal error
		want    string
	}{
		"operator only":           {connectors.ErrOperatorOnly, "seul l'opérateur lance cette opération, jamais une session, même avec l'accord de l'opérateur"},
		"operator only parameter": {fmt.Errorf("--author: %w", connectors.ErrOperatorOnlyParam), "--author: seul l'opérateur donne ce paramètre, jamais une session"},
		"unknown effect":          {connectors.ErrUnknownEffect, "le connecteur déclare un effet que cet hôte ne connaît pas"},
		"no default host":         {connectors.ErrNoDefaultHost, "aucune connexion par navigateur de ce connecteur ne nomme d'hôte par défaut"},
		"outside folders":         {connectors.ErrOutsideFolders, "le chemin n'est dans aucun des dossiers que cette instance expose"},
		"operator journal":        {connectors.ErrOperatorJournal, "le journal de l'opérateur n'est jamais purgé"},
		"local path protected":    {connectors.ErrLocalPathProtected, "le chemin est sous .git ou désigne un fichier que herrscher écrit pour l'agent : un connecteur n'y écrit jamais et ne l'envoie jamais"},
		"local short name":        {connectors.ErrLocalShortName, "un segment contient ~ suivi d'un chiffre, la forme d'un nom court Windows, qui pourrait désigner un dossier protégé"},
		"local symlink":           {connectors.ErrLocalSymlink, "le chemin passe par un lien symbolique"},
		"not oauth kind":          {connectors.ErrNotOAuthKind, "le type de cette instance ne se connecte pas par navigateur"},
		"grant tokens":            {connectors.ErrGrantTokens, "la connexion a accordé des jetons qui ne correspondent pas au type de cette instance"},
		"repository refused":      {connectors.ErrRepositoryRefused, "aucune connexion de ce connecteur ne vous donne ce dépôt à ce niveau d'accès"},
		"repository malformed":    {connectors.ErrRepositoryMalformed, "le dépôt n'a pas la forme propriétaire/nom"},
		"no worktree":             {connectors.ErrNoWorktree, "la session n'a pas de worktree où placer le fichier"},
		"local path outside":      {connectors.ErrLocalPathOutside, "le chemin sort du worktree de la session, ou l'opérateur a donné un chemin qui n'est pas absolu"},
		"no directory":            {connectors.ErrNoDirectory, "seul le daemon, qui connaît ses sessions, purge le journal des sessions disparues"},
		"not regular file":        {connectors.ErrNotRegularFile, "la source n'est pas un fichier ordinaire"},
		"path required":           {connectors.ErrPathRequired, "nommez un chemin dans l'instance"},
		"undeclared secret":       {connectors.ErrUndeclaredSecret, "la connexion a renvoyé un secret que son type ne déclare pas"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			french := errortext.Localize(clitext.NewMessages(), i18n.French, test.refusal)
			if !strings.Contains(french.Error(), test.want) || strings.Contains(french.Error(), test.refusal.Error()) {
				t.Fatalf("french = %q, want %q and not the English sentence", french, test.want)
			}
			if !errors.Is(french, test.refusal) {
				t.Fatal("the localized refusal lost its sentinel, which the journal reads")
			}
			if _, signIn := connectors.SignInFailureKey(test.refusal); signIn {
				t.Fatal("a refusal of access is read as a failed browser sign in")
			}
		})
	}
}
