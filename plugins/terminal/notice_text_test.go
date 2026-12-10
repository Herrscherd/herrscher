package terminal

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestNoticeTextInEachLanguage(t *testing.T) {
	cases := []struct {
		notice contracts.Notice
		en, fr string
	}{
		{contracts.Notice{Code: contracts.CodeSessionNotFound, Args: []contracts.Arg{contracts.Text("Name", "x")}}, "no session named x", "session « x » introuvable"},
		{contracts.Notice{Code: contracts.CodeSessionExists, Args: []contracts.Arg{contracts.Text("Name", "x")}}, "a session named x already exists", "une session nommée « x » existe déjà"},
		{contracts.Notice{Code: contracts.CodeUnknownAgent, Args: []contracts.Arg{contracts.Text("Name", "x")}}, "unknown agent: x", "agent inconnu : x"},
		{contracts.Notice{Code: contracts.CodeSessionCreated, Args: []contracts.Arg{contracts.Text("Name", "x")}}, "session x created", "session « x » créée"},
		{contracts.Notice{Code: contracts.CodeSessionClosed, Args: []contracts.Arg{contracts.Text("Name", "x")}}, "session x closed", "session « x » fermée"},
		{contracts.Notice{Code: contracts.CodeNodeMerged}, "this node is folded into an umbrella; restore it with force to detach it", "ce nœud est replié dans un regroupement ; pour le détacher, restaurez-le en forçant l'opération"},
		{contracts.Notice{Code: contracts.CodeCompactNoThread}, "context compaction unavailable: no turn has run yet, so there is nothing to compact", "compaction du contexte indisponible : aucun tour n'a encore été joué, il n'y a rien à compacter"},
		{contracts.Notice{Code: contracts.CodeCompactTimeoutInvalid}, "context compaction unavailable: the compaction timeout must be a positive duration", "compaction du contexte indisponible : le délai de compaction doit être une durée positive"},
		{contracts.Notice{Code: contracts.CodeHealthSignedInAs, Args: []contracts.Arg{contracts.Text("Name", "bot")}}, "signed in as bot", "connecté en tant que bot"},
		{contracts.Notice{Code: contracts.CodeHealthUnreachable, Args: []contracts.Arg{contracts.Text("Reason", "timeout")}}, "unreachable: timeout", "injoignable : timeout"},
		{contracts.Notice{Code: contracts.CodeHealthEnvMissing, Args: []contracts.Arg{contracts.Text("Name", "TYPESAFE_API_KEY")}}, "TYPESAFE_API_KEY is not set", "TYPESAFE_API_KEY absente de l'environnement"},
		{contracts.Notice{Code: contracts.CodeHealthRemedyRun, Args: []contracts.Arg{contracts.Text("Command", "claude login")}}, "run claude login", "lancez claude login"},
		{contracts.Notice{Code: contracts.CodeHealthRemedyEnvRestart, Args: []contracts.Arg{contracts.Text("Name", "TYPESAFE_API_KEY")}}, "add TYPESAFE_API_KEY to the service environment, then run herrscher service restart", "ajoutez TYPESAFE_API_KEY à l'environnement du service, puis lancez herrscher service restart"},
		{contracts.Notice{Code: contracts.CodeSessionLimit, Args: []contracts.Arg{contracts.Count(1)}}, "session limit reached: 1 session allowed; close one before creating another", "limite de sessions atteinte : 1 session autorisée ; fermez-en une avant d'en créer une autre"},
		{contracts.Notice{Code: contracts.CodeSessionLimit, Args: []contracts.Arg{contracts.Count(0)}}, "session limit reached: 0 sessions allowed; close one before creating another", "limite de sessions atteinte : 0 session autorisée ; fermez-en une avant d'en créer une autre"},
		{contracts.Notice{Code: contracts.CodeSessionLimit, Args: []contracts.Arg{contracts.Count(4)}}, "session limit reached: 4 sessions allowed; close one before creating another", "limite de sessions atteinte : 4 sessions autorisées ; fermez-en une avant d'en créer une autre"},
		{contracts.Notice{Code: contracts.CodeNoHome}, "no home set; run set home first", "aucun accueil défini ; lancez d'abord set home"},
		{contracts.Notice{Code: contracts.CodeInvalidValue, Args: []contracts.Arg{contracts.Text("Field", "terminal_only"), contracts.Text("Value", "maybe")}}, "invalid value maybe for terminal_only", "valeur invalide maybe pour terminal_only"},
		{contracts.Notice{Code: contracts.CodeSharedAgent, Args: []contracts.Arg{contracts.Text("Agent", "x")}}, "session create with agent x cannot be shared: an agent needs a place of its own, and shared:true runs in the main checkout", "la session ne peut pas être créée avec l'agent « x » en partage : un agent a besoin d'un espace à lui, et shared:true la lance dans le dépôt principal"},
		{contracts.Notice{Code: contracts.CodeEntityNotFound, Args: []contracts.Arg{contracts.Text("Kind", "lead"), contracts.Text("Name", "x")}}, "no lead named x", "lead « x » introuvable"},
		{contracts.Notice{Code: contracts.CodeEntityUnknown, Args: []contracts.Arg{contracts.Text("Kind", "backend"), contracts.Text("Name", "x")}}, "unknown backend x", "valeur inconnue pour backend : « x »"},
		{contracts.Notice{Code: contracts.CodeScheduleNotFound, Args: []contracts.Arg{contracts.Text("Name", "x")}}, "no schedule named x", "planification « x » introuvable"},
		{contracts.Notice{Code: contracts.CodeChannelKindUnder, Args: []contracts.Arg{contracts.Ref("Channel", "123"), contracts.Text("Kind", "voice")}}, "channel 123 is voice: under must be a category or forum (to run in an existing conversation, pass channel_id)", "le salon 123 est de type voice : « under » doit être une catégorie ou un forum (pour lancer une session dans une conversation existante, passez channel_id)"},
		{contracts.Notice{Code: contracts.CodeChannelKindHome, Args: []contracts.Arg{contracts.Ref("Channel", "123"), contracts.Text("Kind", "voice")}}, "channel 123 is voice: home must be a category or forum", "le salon 123 est de type voice : l'accueil doit être une catégorie ou un forum"},
		{contracts.Notice{Code: contracts.CodeInvalidValueHint, Args: []contracts.Arg{contracts.Text("Field", "terminal_only"), contracts.Text("Value", "maybe"), contracts.Text("Hint", "use true or false")}}, "invalid value maybe for terminal_only: use true or false", "valeur invalide maybe pour terminal_only : use true or false"},
		{contracts.Notice{Code: contracts.CodeAgentNotFound, Args: []contracts.Arg{contracts.Text("Name", "x")}}, "no agent x", "agent « x » introuvable"},
		{contracts.Notice{Code: contracts.CodeSessionCloseDirty, Args: []contracts.Arg{contracts.Text("Name", "x")}}, "session x has uncommitted changes: commit them, or close it with force:true to discard them", "la session « x » a des changements non validés : validez-les, ou fermez-la avec force:true pour les abandonner"},
		{contracts.Notice{Code: contracts.CodeCompactInstructionRefused}, "context compaction unavailable: this backend cannot take an instruction for a compaction", "compaction du contexte indisponible : ce fournisseur ne peut pas recevoir d'instruction de compaction"},
		{contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "a"), contracts.Text("To", "b")}}, "the new session starts on b: a has no quota left", "la nouvelle session démarre sur b : a n'a plus de quota"},
		{contracts.Notice{Code: contracts.CodeAccountNoQuota, Args: []contracts.Arg{contracts.Text("Backend", "claude"), contracts.Text("Account", "work")}}, "no claude account has quota left, the session keeps work", "aucun compte claude n'a de quota disponible, la session garde work"},
		{contracts.Notice{Code: contracts.CodeAddressPlaintextRefused, Args: []contracts.Arg{contracts.Text("Address", "10.0.0.1:80")}}, "plaintext connection to 10.0.0.1:80 refused: TLS is required outside loopback", "connexion en clair vers 10.0.0.1:80 refusée : le TLS est requis hors boucle locale"},
		{contracts.Notice{Code: contracts.CodeAgentExists, Args: []contracts.Arg{contracts.Text("Name", "x")}}, "agent x already exists", "l'agent « x » existe déjà"},
		{contracts.Notice{Code: contracts.CodeAgentInvalidName, Args: []contracts.Arg{contracts.Text("Name", "x y")}}, "invalid agent name x y", "nom d'agent invalide : x y"},
		{contracts.Notice{Code: contracts.CodeCompacted}, "context compacted", "contexte compacté"},
		{contracts.Notice{Code: contracts.CodeCompactUnavailable, Args: []contracts.Arg{contracts.Text("Reason", "timeout")}}, "context compaction unavailable: timeout", "compaction du contexte indisponible : timeout"},
		{contracts.Notice{Code: contracts.CodeExplicitCmdRefused}, "an explicit cmd is refused under the gateway-only route policy: it bypasses the model catalog; select a model instead", "une commande explicite est refusée sous la politique de route « passerelle seule » : elle contourne le catalogue de modèles ; choisissez plutôt un modèle"},
		{contracts.Notice{Code: contracts.CodeHealthConnected}, "connected", "connecté"},
		{contracts.Notice{Code: contracts.CodeHealthCredentialsRefused}, "credentials refused", "identifiants refusés"},
		{contracts.Notice{Code: contracts.CodeHealthNotLoggedIn}, "not logged in", "non connecté"},
		{contracts.Notice{Code: contracts.CodeHealthRateLimited}, "rate limited", "limite de débit atteinte"},
		{contracts.Notice{Code: contracts.CodeModelRequired}, "a model is required under the gateway-only route policy: without one the session would spawn on this machine's own vendor login", "un modèle est requis sous la politique de route « passerelle seule » : sans modèle, la session se lancerait sur la connexion fournisseur propre à cette machine"},
		{contracts.Notice{Code: contracts.CodeNoHostRegistered}, "no host is registered", "aucun hôte n'est enregistré"},
		{contracts.Notice{Code: contracts.CodeServiceControlUnavailable}, "service control unavailable", "le contrôle du service n'est pas disponible"},
		{contracts.Notice{Code: contracts.CodeSettingInvalid, Args: []contracts.Arg{contracts.Text("Setting", "log_level"), contracts.Text("Value", "loud")}}, "invalid value loud for setting log_level", "valeur invalide loud pour le réglage log_level"},
		{contracts.Notice{Code: contracts.CodeSettingMissing, Args: []contracts.Arg{contracts.Text("Settings", "a, b")}}, "these settings must be set: a, b", "ces réglages doivent être définis : a, b"},
		{contracts.Notice{Code: contracts.CodeTurnInterrupted}, "The last message got no reply, send it again if needed.", "Le dernier message est resté sans réponse, renvoyez-le si besoin."},
		{contracts.Notice{Code: contracts.CodeResumeLost}, "the earlier conversation could not be resumed, so this reply comes from a new session without its context", "l'historique précédent n'a pas pu être repris, cette réponse vient d'une session neuve sans son contexte"},
		{contracts.Notice{Code: contracts.CodeHealthRepoAccessUnreadable, Args: []contracts.Arg{contracts.Text("Repo", "acme/widgets"), contracts.Text("Reason", "timeout")}}, "could not read the permission on acme/widgets: timeout", "impossible de lire la permission sur acme/widgets : timeout"},
		{contracts.Notice{Code: contracts.CodeProjectNotFound, Args: []contracts.Arg{contracts.Text("Name", "projet-a")}}, "no project named projet-a", "aucun projet nommé projet-a"},
		{contracts.Notice{Code: contracts.CodeProjectExists, Args: []contracts.Arg{contracts.Text("Name", "projet-a")}}, "a project named projet-a already exists", "un projet nommé projet-a existe déjà"},
		{contracts.Notice{Code: contracts.CodeProjectNoRepo, Args: []contracts.Arg{contracts.Text("Name", "projet-a")}}, "the project projet-a has no repository, add one with project repo-add projet-a <repo>", "le projet projet-a n'a aucun dépôt, ajoutez-en un avec project repo-add projet-a <dépôt>"},
		{contracts.Notice{Code: contracts.CodeRepoNotInProject, Args: []contracts.Arg{contracts.Text("Repo", "api"), contracts.Text("Project", "projet-a")}}, "the repository api does not belong to the project projet-a, add it with project repo-add projet-a api", "le dépôt api n'appartient pas au projet projet-a, ajoutez-le avec project repo-add projet-a api"},
		{contracts.Notice{Code: contracts.CodeRepoAmbiguous, Args: []contracts.Arg{contracts.Text("Project", "projet-a"), contracts.Text("Repos", "api, web")}}, "the project projet-a has several repositories (api, web), choose one with --repo", "le projet projet-a a plusieurs dépôts (api, web), choisissez-en un avec --repo"},
		{contracts.Notice{Code: contracts.CodeRepoNotFound, Args: []contracts.Arg{contracts.Text("Name", "api")}}, "no repository named api in the workspace", "aucun dépôt nommé api dans l'espace de travail"},
		{contracts.Notice{Code: contracts.CodeTurnTokenCeiling, Args: []contracts.Arg{contracts.Text("Spent", "120000"), contracts.Text("Margin", "8000")}}, "turn interrupted, token ceiling reached (120000 tokens this turn, margin 8000)", "tour interrompu, plafond de tokens atteint (120000 tokens sur ce tour, marge 8000)"},
		{contracts.Notice{Code: contracts.CodeConnectorSignIn, Args: []contracts.Arg{contracts.Text("Family", "family-c"), contracts.Text("Instance", "instance-1"), contracts.Text("Kind", "kind-x"), contracts.Text("Link", "https://a.test/x")}}, "herrscher: the session asks to connect kind-x as the family-c instance-1, and you allowed it. Then sign in at https://a.test/x. The session never sees this link nor the token.", "herrscher : la session demande de brancher kind-x comme family-c instance-1, et vous l'avez permis. Puis connectez-vous sur https://a.test/x. La session ne voit ni ce lien ni le jeton."},
		{contracts.Notice{Code: contracts.CodeConnectorSignInOAuth, Args: []contracts.Arg{contracts.Text("Family", "family-c"), contracts.Text("Instance", "instance-1"), contracts.Text("Kind", "kind-y"), contracts.Text("Link", "https://a.test/o")}}, "herrscher: the session asks to connect kind-y as the family-c instance-1, and you allowed it. Then sign in at https://a.test/o: open it in a browser on the daemon's machine, or forward the loopback port of the redirect to the machine you open it on. The session never sees this link nor the token.", "herrscher : la session demande de brancher kind-y comme family-c instance-1, et vous l'avez permis. Puis connectez-vous sur https://a.test/o : ouvrez-le dans un navigateur sur la machine du démon, ou transférez le port de boucle de la redirection vers la machine où vous l'ouvrez. La session ne voit ni ce lien ni le jeton."},
		{contracts.Notice{Code: contracts.CodeConnectorSignInLinkStays, Args: []contracts.Arg{contracts.Text("Family", "family-c"), contracts.Text("Instance", "instance-1")}}, "herrscher: the sign in for the family-c instance-1 has ended, but the message that carried its link for you could not be removed, even on a second try. Delete it by hand.", "herrscher : la connexion du family-c instance-1 est finie, mais le message qui vous en donnait le lien n'a pas pu être retiré, même au second essai. Supprimez-le à la main."},
		{contracts.Notice{Code: contracts.CodeConnectorReconnect, Args: []contracts.Arg{contracts.Text("Family", "family-c"), contracts.Text("Instance", "instance-1"), contracts.Text("Kind", "kind-x")}}, "herrscher: the provider refused to renew the access of the family-c instance-1, so it must be signed in again. Run herrscher family-c remove instance-1, then herrscher family-c add instance-1 --kind kind-x in a terminal on the daemon's machine. The other instances are not affected.", "herrscher : le fournisseur a refusé de renouveler l'accès du family-c instance-1, il faut donc le reconnecter. Lancez herrscher family-c remove instance-1, puis herrscher family-c add instance-1 --kind kind-x dans un terminal sur la machine du démon. Les autres instances ne sont pas touchées."},
		{contracts.Notice{Code: contracts.CodeUnknownApprovalMode, Args: []contracts.Arg{contracts.Text("Mode", "yolo")}}, "unknown approval mode yolo: ask, accept-edits, plan, auto, bypass or strict", "mode d'approbation inconnu yolo : ask, accept-edits, plan, auto, bypass ou strict"},
		{contracts.Notice{Code: contracts.CodeUnsupportedHomeType, Args: []contracts.Arg{contracts.Text("Type", "forum")}}, "home type forum unsupported", "le type de salon d'accueil forum n'est pas pris en charge"},
		{contracts.Notice{Code: contracts.CodeMCPSignInRequired, Args: []contracts.Arg{contracts.Text("Name", "linear"), contracts.Text("Command", "herrscher mcp login linear")}}, "turn suspended: MCP server \"linear\" must be signed in again; run \"herrscher mcp login linear\" and the turn resumes on its own", "tour suspendu : le serveur MCP « linear » doit être reconnecté ; lancez « herrscher mcp login linear » et le tour reprend tout seul"},
		{contracts.Notice{Code: contracts.CodeMCPSignInExpired, Args: []contracts.Arg{contracts.Text("Names", "linear, notion")}}, "turn cancelled: MCP server \"linear, notion\" was not signed in again in time", "tour annulé : le serveur MCP « linear, notion » n'a pas été reconnecté à temps"},
		{contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", "boom")}}, "unexpected error: boom", "erreur inattendue : boom"},
	}
	for _, c := range cases {
		if got, err := RenderNotice(i18n.English, c.notice); err != nil || got != c.en {
			t.Errorf("notice %q in English = %q (%v), want %q", c.notice.Code.Key(), got, err, c.en)
		}
		if got, err := RenderNotice(i18n.French, c.notice); err != nil || got != c.fr {
			t.Errorf("notice %q in French = %q (%v), want %q", c.notice.Code.Key(), got, err, c.fr)
		}
	}
}

func TestAnUnknownNoticeCodeIsRefusedInEachLanguage(t *testing.T) {
	notice := contracts.Notice{Code: contracts.Code(9999), Args: []contracts.Arg{contracts.Text("Name", "x")}}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if _, err := RenderNotice(lang, notice); err == nil {
			t.Errorf("unknown notice in %v rendered without error", lang)
		}
	}
}
