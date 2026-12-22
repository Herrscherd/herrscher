package host

import (
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type frozenMessage struct {
	key    messageKey
	params map[string]any
	fr     string
	en     string
}

func TestHostMessageFamiliesAreFrozen(t *testing.T) {
	families := map[string][]frozenMessage{
		"fork": {
			{msgForkFailed, map[string]any{"Name": "alpha", "Detail": "boom"}, `bifurcation de "alpha" : boom`, `fork "alpha": boom`},
			{msgForkCheckpointNotApplied, map[string]any{"Name": "alpha", "Position": 3, "Detail": "boom"}, `bifurcation de "alpha" : point de contrôle 3 non appliqué : boom`, `fork "alpha": checkpoint 3 not applied: boom`},
			{msgForkNotResumed, map[string]any{"Name": "alpha", "Detail": "boom"}, `bifurcation de "alpha" : conversation non reprise : boom`, `fork "alpha": conversation not resumed: boom`},
		},
		"checkpoint": {
			{msgCheckpointRewindResume, map[string]any{"Name": "alpha", "Detail": "boom"}, "retour arrière de alpha : conversation non reprise : boom", "rewind alpha: conversation not resumed: boom"},
			{msgCheckpointIndex, map[string]any{"Detail": "boom", "Got": "x"}, `numéro de point de contrôle invalide, reçu "x" : boom`, `invalid checkpoint number, got "x": boom`},
		},
		"gateway": {
			{msgGatewayModel, map[string]any{"Model": "m1", "Detail": "boom"}, `le modèle "m1" exige une passerelle : boom`, `model "m1" needs a gateway: boom`},
			{msgGatewayBaseURL, map[string]any{"Detail": "boom"}, "URL de base de la passerelle : boom", "gateway base URL: boom"},
		},
		"coordination": {
			{msgCoordinationDelegateRefused, nil, "delegate refusé", "delegate refused"},
			{msgCoordinationOrphanNotice, map[string]any{"Name": "alpha-beta"}, `la session "alpha-beta" reste en marche : le semis a expiré et son retour en arrière a échoué. Fermez-la à la main avec herrscher session close alpha-beta`, `session "alpha-beta" is still running: its seeding timed out and its rollback failed. Close it by hand with herrscher session close alpha-beta`},
			{msgCoordinationOrphanReportRefused, map[string]any{"Name": "alpha-beta"}, `la session "alpha-beta" est orpheline d'un retour en arrière échoué et ne peut pas rapporter ; fermez-la avec herrscher session close alpha-beta`, `session "alpha-beta" is an orphan left by a failed rollback and cannot report; close it with herrscher session close alpha-beta`},
			{msgCoordinationSeedTimedOut, map[string]any{"Name": "alpha"}, `la session "alpha" a été créée, le semis a expiré : retour en arrière effectué`, `session "alpha" created but seeding timed out; rolled back`},
			{msgCoordinationReportRefused, nil, "report refusé", "report refused"},
			{msgCoordinationReportDelivered, map[string]any{"Parent": "lead"}, "rapport livré à lead", "report delivered to lead"},
			{msgCoordinationMergeRefused, nil, "fusion refusée", "merge refused"},
			{msgCoordinationRefused, map[string]any{"Detail": "boom"}, "coordination refusée : boom", "coordination refused: boom"},
		},
		"handoff": {
			{msgHandoffNotDelivered, map[string]any{"Name": "beta", "Detail": "boom"}, `la session "beta" a été créée mais le brief ne l'a pas atteinte : boom`, `session "beta" was created but the brief did not reach it: boom`},
			{msgHandoffBriefFrom, map[string]any{"Source": "alpha", "Detail": "boom"}, `le brief de "alpha" : boom`, `the brief from "alpha": boom`},
		},
		"mention": {
			{msgMentionEmpty, map[string]any{"Name": "worker"}, `écrivez un message après "@worker", ou joignez un fichier, pour l'envoyer à "worker"`, `write a message after "@worker", or attach a file, to send it to "worker"`},
			{msgMentionRouted, map[string]any{"Name": "worker"}, `message envoyé à "worker"`, `message sent to "worker"`},
			{msgMentionAmbiguous, map[string]any{"Name": "reviewer", "Sessions": `"alpha", "reviewer"`}, `le nom "reviewer" désigne plusieurs sessions enfants : "alpha", "reviewer" ; rien n'a été envoyé, écrivez le nom exact de celle que vous visez`, `the name "reviewer" matches several child sessions: "alpha", "reviewer"; nothing was sent, write the exact name of the one you mean`},
		},
		"turn": {
			{msgTurnBudgetRefused, map[string]any{"Reason": "daily"}, "tour refusé, plafond de budget atteint (daily) ; augmentez le plafond puis renvoyez le message", "turn refused, budget ceiling reached (daily); raise the ceiling, then resend the message"},
			{msgTurnMemberLeft, map[string]any{"Name": "revue"}, "session revue arrêtée : sa connexion appartient à une organisation que vous avez quittée, elle ne prend plus de tours ; demandez un accès à un admin de cette organisation, puis lancez une nouvelle session", "session revue stopped: its connection belongs to an organisation you have left, so it takes no more turns; ask an admin of that organisation for access, then start a new session"},
		},
		"models": {
			{msgModelsCacheRead, map[string]any{"Detail": "boom"}, "lecture du cache des modèles impossible : boom", "read model cache: boom"},
		},
		"remote": {
			{msgRemoteNoRemote, map[string]any{"Category": "gpu", "Detail": "boom"}, "résolveur : aucun distant gpu n'a annoncé son adresse : boom", "resolver: no remote gpu announced: boom"},
			{msgRemoteUnavailable, map[string]any{"Attempts": 3, "Category": "gpu", "Detail": "boom", "Elapsed": "2s"}, "résolveur : ressource distante gpu indisponible après 3 tentative(s) en 2s : boom", "resolver: remote gpu unavailable after 3 attempt(s) in 2s: boom"},
			{msgRemoteStageAgent, map[string]any{"Name": "scripter", "Detail": "boom"}, `préparation de l'agent "scripter" impossible : boom`, `stage agent "scripter": boom`},
			{msgRemoteExtractArchive, map[string]any{"Path": "/w", "Detail": "boom"}, "décompression de l'archive de l'agent dans /w impossible : boom", "cannot unpack the agent archive into /w: boom"},
			{msgRemoteExtractMember, map[string]any{"Member": "a.txt", "Detail": "boom"}, "extraction de a.txt impossible : boom", "cannot extract a.txt: boom"},
			{msgRemoteUnsafeMember, map[string]any{"Member": "../x", "Root": "/w"}, "élément d'archive refusé : ../x sortirait de /w", "refusing archive member ../x: it lands outside /w"},
		},
		"approval": {
			{msgApprovalPrompt, map[string]any{"Request": "Bash(ls)"}, "autoriser Bash(ls) ?", "allow Bash(ls)?"},
			{msgApprovalHint, map[string]any{"Command": "approve allow|deny id1", "Help": "approve allow --help"}, " (répondez avec `approve allow|deny id1`, voir `approve allow --help`)", " (answer with `approve allow|deny id1`, see `approve allow --help`)"},
			{msgApprovalTimeout, map[string]any{"Request": "Bash(ls)", "Wait": "5s"}, `herrscher : personne n'a répondu dans 5s, donc Bash(ls) est refusé`, "herrscher: nobody answered within 5s, so Bash(ls) was denied"},
			{msgApprovalEnded, map[string]any{"Request": "Bash(ls)"}, `herrscher : l'attente d'approbation a pris fin, donc Bash(ls) est refusé`, "herrscher: the wait for approval ended, so Bash(ls) was denied"},
			{msgApprovalDenied, map[string]any{"Request": "Bash(ls)"}, "herrscher : Bash(ls) a été refusé par l'opérateur", "herrscher: Bash(ls) was denied by the operator"},
			{msgApprovalPlanMode, map[string]any{"Request": "Bash(ls)"}, "herrscher : Bash(ls) a été refusé : cette session est en mode plan, qui ne fait que lire ; écrivez le plan, l'opérateur le valide avant toute écriture", "herrscher: Bash(ls) was refused: this session is in plan mode, which only reads; write the plan, and the operator validates it before anything is written"},
			{msgApprovalPolicyDenied, map[string]any{"Request": "Bash(ls)"}, "herrscher : Bash(ls) a été refusé par la politique", "herrscher: Bash(ls) was denied by policy"},
			{msgApprovalFleetFull, map[string]any{"Request": "Bash(ls)", "Limit": 8}, "herrscher : Bash(ls) a été refusé : 8 appels d'outils de la flotte sont déjà en attente d'un humain, c'est la limite ; chaque réponse libère une place", "herrscher: Bash(ls) was denied: 8 tool calls across the fleet are already waiting for a human, which is the limit; each one answered frees a slot"},
			{msgApprovalSessionFull, map[string]any{"Request": "Bash(ls)", "Session": "s1", "Limit": 3}, `herrscher : Bash(ls) a été refusé : la session « s1 » a déjà 3 appels d'outils qui sont en attente d'un humain, c'est la limite ; attendez leurs réponses, et demandez moins de choses à la fois`, `herrscher: Bash(ls) was denied: session "s1" already has 3 tool calls waiting for a human, which is the limit; wait for those to be answered, and ask about fewer things at once`},
			{msgApprovalOperatorRefused, map[string]any{"Detail": "use make clean instead"}, "herrscher : l'opérateur a refusé : use make clean instead", "herrscher: the operator refused: use make clean instead"},
			{msgApprovalSessionNotRunning, map[string]any{"Request": "Bash(ls)", "Session": "s1"}, "approbations : Bash(ls) a été autorisé une fois : la session « s1 » ne tourne pas, elle ne peut donc pas retenir la réponse", `approvals: Bash(ls) was allowed once: session "s1" is not running, so it cannot remember the answer`},
			{msgApprovalNoExactSubject, map[string]any{"Request": "Bash(ls)"}, "approbations : Bash(ls) a été autorisé une fois : il n'a pas de sujet exact qu'une règle puisse nommer sans couvrir plus que cette demande", "approvals: Bash(ls) was allowed once: it has no exact subject a rule could name without matching more"},
			{msgApprovalNoRuleStore, map[string]any{"Request": "Bash(ls)"}, "approbations : Bash(ls) a été autorisé une fois : aucun magasin de règles n'est attaché, donc aucune règle n'a été écrite", "approvals: Bash(ls) was allowed once: no rule store is attached, so no rule was written"},
			{msgApprovalRuleNotSaved, map[string]any{"Request": "Bash(ls)", "Rule": "Bash(ls)", "Detail": "boom"}, "approbations : Bash(ls) a été autorisé une fois : la règle « Bash(ls) » n'a pas été enregistrée : boom", `approvals: Bash(ls) was allowed once: the rule "Bash(ls)" was not saved: boom`},
			{msgApprovalSecretNotRuled, map[string]any{"Request": "Herrscher(env set --key K --value …)"}, "approbations : Herrscher(env set --key K --value …) a été autorisé une fois : son sujet est affiché masqué, donc aucune règle n'est écrite, car une règle ne doit ni garder la partie cachée ni accepter n'importe quelle valeur à sa place", "approvals: Herrscher(env set --key K --value …) was allowed once: its subject is shown masked, so no rule is written, since a rule must neither keep the hidden part nor match any value in its place"},
			{msgApprovalSmartNoModel, map[string]any{"Request": "Bash(ls)"}, "approbations : le mode smart n'a pas de modèle pour évaluer Bash(ls), il est donc décidé comme en mode demande", "approvals: smart mode has no model to rate Bash(ls), so it is decided as in ask mode"},
			{msgApprovalSmartRateFailed, map[string]any{"Request": "Bash(ls)", "Detail": "boom"}, "approbations : le mode smart n'a pas pu évaluer Bash(ls), il est donc décidé comme en mode demande : boom", "approvals: smart mode could not rate Bash(ls), so it is decided as in ask mode: boom"},
		},
		"provision": {
			{msgProvisionSmoke, map[string]any{"Host": "h", "Detail": "boom"}, "le binaire déposé sur h échoue à son test de fumée : boom", "the binary put on h fails its smoke test: boom"},
			{msgProvisionDeadline, map[string]any{"Limit": "5m0s", "Detail": "boom"}, "host provision a dépassé sa limite de 5m0s : boom", "host provision ran past its 5m0s limit: boom"},
		},
		"hosts": {
			{msgHostsClone, map[string]any{"Project": "p", "Host": "h", "Detail": "boom"}, "impossible de cloner p sur h : boom", "cannot clone p onto h: boom"},
		},
		"daemon": {
			{msgDaemonEventsSocket, map[string]any{"Path": "/p", "Detail": "boom"}, "socket d'événements /p : boom", "events socket /p: boom"},
		},
		"seed": {
			{msgSeedConsolidate, map[string]any{"Name": "alpha", "Elapsed": "1s", "Detail": "boom"}, `herrscher : session "alpha" : consolidation après 1s : boom`, `herrscher: session "alpha": consolidate after 1s: boom`},
			{msgSeedLateTranscript, map[string]any{"Name": "alpha"}, `herrscher : session "alpha" : une entrée de transcription reçue après la fermeture du seed a été abandonnée`, `herrscher: session "alpha": a transcript entry arrived after its seed closed and was dropped`},
			{msgSeedLateEvent, map[string]any{"Name": "alpha"}, `herrscher : session "alpha" : un événement reçu après la fermeture du seed a été abandonné`, `herrscher: session "alpha": an event arrived after its seed closed and was dropped`},
			{msgSeedLateUsage, map[string]any{"Name": "alpha"}, `herrscher : session "alpha" : un relevé d'usage reçu après la fermeture du seed a été abandonné`, `herrscher: session "alpha": a usage record arrived after its seed closed and was dropped`},
			{msgSeedLateResume, map[string]any{"Name": "alpha"}, `herrscher : session "alpha" : un jeton de reprise reçu après la fermeture du seed a été abandonné`, `herrscher: session "alpha": a resume token arrived after its seed closed and was dropped`},
		},
		"serve": {
			{msgServeConfig, map[string]any{"Detail": "boom"}, "chargement de la configuration impossible : boom", "load config: boom"},
			{msgServeKeyProxy, map[string]any{"Detail": "boom"}, "proxy de clés : boom", "key proxy: boom"},
			{msgServeDeviceListen, map[string]any{"Detail": "boom"}, "écoute des appareils impossible : boom", "device listener: boom"},
			{msgServeDeviceTailscale, map[string]any{"Detail": "boom"}, "écoute des appareils sur le tailnet impossible : boom", "tailnet device listener: boom"},
		},
		"session": {
			{msgSessionPercent, map[string]any{"Raw": "x", "Detail": "boom"}, `pourcentage "x" : boom`, `percent "x": boom`},
			{msgSessionRead, map[string]any{"Detail": "boom"}, "lecture des sessions impossible : boom", "read sessions: boom"},
		},
	}
	for family, messages := range families {
		t.Run(family, func(t *testing.T) {
			for _, msg := range messages {
				if got := newHostMessages().text(i18n.French, msg.key, msg.params); got != msg.fr {
					t.Errorf("%s in fr = %q, want %q", msg.key, got, msg.fr)
				}
				if got := newHostMessages().text(i18n.English, msg.key, msg.params); got != msg.en {
					t.Errorf("%s in en = %q, want %q", msg.key, got, msg.en)
				}
			}
		})
	}
}

func TestSessionlessOperatorFrenchReachesTheWrappedMessage(t *testing.T) {
	live := newOperatorLanguage(i18n.French)
	err := busyRewindError(newHostMessages(), "alpha")
	got := localizeHostError(newHostMessages(), clitext.NewMessages(), commandErrorLanguage(nil, live.Get(), contracts.Input{}, paramName), err).Error()
	want := `la session "alpha" a un tour en cours : interrompez-le (échap) avant de revenir en arrière`
	if got != want {
		t.Fatalf("sessionless fr operator got %q, want %q", got, want)
	}
	wrapped := fmt.Errorf("commande refusée: %w", busyRewindError(newHostMessages(), "alpha"))
	gotWrapped := localizeHostError(newHostMessages(), clitext.NewMessages(), commandErrorLanguage(nil, live.Get(), contracts.Input{}, paramName), wrapped).Error()
	wantWrapped := "commande refusée: " + want
	if gotWrapped != wantWrapped {
		t.Fatalf("fmt-wrapped sessionless fr operator got %q, want %q", gotWrapped, wantWrapped)
	}
}
