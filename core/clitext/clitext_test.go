package clitext

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestEveryKeyFileIsDeclaredOnce(t *testing.T) {
	groups := []map[Key][]string{usageKeys(), cliKeys(), serveKeys(), bridgeKeys(), sessionKeys(), pluginKeys(), serviceKeys(), accountKeys(), manageKeys(), hostKeys(), hostKeyKeys(), hostRowKeys(), stepKeys(), helpKeys(), hostErrKeys(), moveKeys(), settingKeys(), worktreeKeys(), gitKeys(), healthKeys(), spendKeys(), compactionKeys(), toolKeys(), setupKeys(), connectKeys(), forgeKeys(), sessionPRKeys(), sessionPRVerdictKeys(), sessionPRReviewKeys(), sessionChangesKeys(), sessionCommitsKeys(), sessionGitKeys(), sessionCommitKeys(), sessionRevertKeys(), sessionPushKeys(), sessionCreateBaseKeys(), worktreeBranchesKeys(), worktreeDeleteBranchKeys(), worktreeDeleteKeys(), mcpKeys(), mcpConnectKeys(), mcpHeaderKeys(), selfToolsKeys(), sessionCIKeys(), deviceKeys(), discoverKeys(), proxyKeys(), condenseKeys(), connectorKeys(), routeKeys(), stateKeys(), stateErrKeys(), detailKeys(), vaultKeys(), connectionKeys(), projectKeys(), agentKeys(), orgKeys(), executionKeys(), coordinationKeys(), authzKeys(), notificationKeys(), inventoryKeys(), queueKeys()}
	total := 0
	for _, group := range groups {
		total += len(group)
	}
	if total != len(declaredKeys()) {
		t.Fatalf("keys declared %d times for %d distinct keys: a key sits in two groups", total, len(declaredKeys()))
	}
}

func TestTextRefusesAnUndeclaredKey(t *testing.T) {
	_, err := NewMessages().Text(i18n.English, Key("cli.nowhere"), nil)
	if !errors.Is(err, ErrUndeclaredKey) {
		t.Fatalf("Text on an undeclared key = %v, want ErrUndeclaredKey", err)
	}
}

func TestTextRefusesParamsThatDoNotMatchTheKey(t *testing.T) {
	_, err := NewMessages().Text(i18n.English, UsageGroupStart, Params{"Unused": "x"})
	if !errors.Is(err, ErrParamsMismatch) {
		t.Fatalf("Text with an undeclared param = %v, want ErrParamsMismatch", err)
	}
}

func TestTranslatorKeepsTheFirstFailure(t *testing.T) {
	tr := NewMessages().For(i18n.French)
	got := tr.Text(Key("cli.nowhere"), nil)
	_ = tr.Text(Key("cli.elsewhere"), nil)
	if got != "cli.nowhere" {
		t.Fatalf("Text after a failure = %q, want the key itself", got)
	}
	if !errors.Is(tr.Err(), ErrUndeclaredKey) || !strings.Contains(tr.Err().Error(), "cli.nowhere") {
		t.Fatalf("Err = %v, want the first failure, on cli.nowhere", tr.Err())
	}
}

func TestForAnUnknownLanguageRendersInEnglish(t *testing.T) {
	messages := NewMessages()
	unknown := i18n.Language(99)
	got, want := messages.For(unknown).Text(DetailCause, nil), messages.For(i18n.English).Text(DetailCause, nil)
	if got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestLineEscapesItsTextParams(t *testing.T) {
	line := NewMessages().Line(i18n.English, WorktreeInstanceInvalid, Params{ParamValue: "a\x1b[31mb"})
	if strings.Contains(line, "\x1b") || !strings.Contains(line, "[31mb") {
		t.Errorf("line = %q, want the escape character shown and not sent", line)
	}
}

func TestLineOfAnUndeclaredKeyIsTheKey(t *testing.T) {
	if got := NewMessages().Line(i18n.English, "no.such.key", nil); got != "no.such.key" {
		t.Errorf("line = %q, want the key", got)
	}
}

func TestRenderedMessagesInEachLanguage(t *testing.T) {
	cases := []struct {
		name   string
		key    Key
		params Params
		en     string
		fr     string
	}{
		{"attach no session", AttachNoSession, nil, "herrscher: no session is bound to this tab any more", "herrscher : aucune session n'est plus liée à cet onglet"},
		{"error line", ErrorLine, nil, "herrscher", "herrscher"},
		{"unknown command", CommandUnknown, Params{"Name": `"x"`}, `unknown command "x"`, `commande inconnue "x"`},
		{"env set failed", EnvSetFailed, Params{"Key": "A"}, "set A", "définition de A"},
		{"attach not available", AttachNotAvailable, Params{"Verb": `"agent"`}, `command "agent" is not available from the terminal (allowed: session, agent)`, `commande "agent" indisponible depuis le terminal (autorisées : session, agent)`},
		{"serve state flag", ServeFlagState, nil, "path to the daemon state file", "chemin du fichier d'état du démon"},
		{"service restarted", ServiceRestarted, nil, "herrscher service: restarted", "herrscher service : redémarré"},
		{"service unknown subcommand", ServiceUnknownSubcommand, Params{"Name": `"x"`, "Subcommands": "install|uninstall|status|restart|update"}, `herrscher service: unknown subcommand "x" (want install|uninstall|status|restart|update)`, `herrscher service : sous-commande inconnue "x" (valeurs possibles : install|uninstall|status|restart|update)`},
		{"service note running", ServiceNoteRunning, Params{"EnvFile": "/e"}, "herrscher service: running. Secrets live in /e; edit it and restart to change them.", "herrscher service : en cours d'exécution. Les secrets sont dans /e ; modifiez-le puis redémarrez pour les changer."},
		{"serve gateway retrying", ServeGatewayRetrying, Params{"Wait": "2s"}, "herrscher: gateway not up yet; retrying in 2s", "herrscher : passerelle pas encore prête ; nouvel essai dans 2s"},
		{"bridge model not routable", BridgeModelNotRoutable, Params{"Model": `"gw-banyan"`}, `model "gw-banyan" cannot be routed through the remote backend resolver (HERRSCHER_REMOTE=backend): the proxy cannot carry the model's spawn environment`, `le modèle "gw-banyan" ne peut pas passer par le résolveur de backend distant (HERRSCHER_REMOTE=backend) : le proxy ne transporte pas l'environnement de lancement du modèle`},
		{"bridge env stdin failed", BridgeEnvStdinFailed, Params{"Key": "A"}, "apply A from stdin", "application de A depuis l'entrée standard"},
		{"bridge env stdin flag", BridgeFlagEnvStdin, nil, "read KEY=VALUE lines from stdin until a blank line and put them in this process's environment (how a remote bridge gets its gateway credentials)", "lit des lignes KEY=VALUE sur l'entrée standard jusqu'à une ligne vide et les place dans l'environnement de ce processus (c'est ainsi qu'un pont distant reçoit ses identifiants de passerelle)"},
		{"bridge vendor flag", BridgeFlagVendor, nil, "backend vendor, one of the installed backends (empty = the vendor of the cmd binary, then HERRSCHER_BACKEND; with a model, HERRSCHER_BACKEND, then the model's vendor)", "fournisseur du backend, l'un des backends installés (vide = le fournisseur du binaire de la commande, puis HERRSCHER_BACKEND ; avec un modèle, HERRSCHER_BACKEND, puis le fournisseur du modèle)"},
		{"serve session failed", ServeSessionFailed, Params{"Name": "demo"}, "session demo", "la session demo"},
		{"usage view unknown", SpendModeUnknown, Params{"Name": "x", "Views": Choices{"limits", "cost", "tokens", "compaction"}}, "unknown usage view x, use limits, cost, tokens or compaction", "vue x inconnue, utilisez limits, cost, tokens ou compaction"},
		{"usage help", CommandHelpKey([]string{"usage"}), nil, "show the limits of the accounts, the spend, the tokens and the compaction of a period", "affiche les limites des comptes, la dépense, les jetons et la compaction d'une période"},
		{"compaction calls one", CompactionCalls, Params{"Count": 1, "Kept": 1, "Truncated": 0, "Pruned": 0}, "1 call examined, 1 kept, 0 truncated, 0 pruned", "1 appel examiné (conservés : 1, tronqués : 0, élagués : 0)"},
		{"compaction calls many", CompactionCalls, Params{"Count": 3, "Kept": 2, "Truncated": 0, "Pruned": 0}, "3 calls examined, 2 kept, 0 truncated, 0 pruned", "3 appels examinés (conservés : 2, tronqués : 0, élagués : 0)"},
		{"compaction chars", CompactionChars, Params{"Percent": "75 %"}, "75 % of the characters removed", "75 % des caractères retirés"},
		{"compaction requests one", CompactionRequests, Params{"Count": 1, "Tokens": "900"}, "1 request, 900 request tokens", "1 requête, 900 jetons envoyés"},
		{"compaction requests none", CompactionRequests, Params{"Count": 0, "Tokens": "0"}, "0 requests, 0 request tokens", "0 requête, 0 jetons envoyés"},
		{"account default", AccountDefault, Params{"Vendor": "banyan", "Name": "perso"}, "banyan default: perso", "banyan par défaut : perso"},
		{"account resuming one", AccountResuming, Params{"Count": 1, "Vendor": "banyan", "Sessions": "alpha"}, "attention: 1 session banyan will resume under this default: alpha. To keep it on another account, use herrscher session set-account <session> <profile> (or fresh for a new conversation).", "attention : 1 session banyan va reprendre sous ce défaut : alpha. Pour la garder sur un autre compte, utilisez herrscher session set-account <session> <profil> (ou fresh pour une nouvelle conversation)."},
		{"account resuming many", AccountResuming, Params{"Count": 2, "Vendor": "banyan", "Sessions": "alpha, beta"}, "attention: 2 sessions banyan will resume under this default: alpha, beta. To keep them on another account, use herrscher session set-account <session> <profile> (or fresh for a new conversation).", "attention : 2 sessions banyan vont reprendre sous ce défaut : alpha, beta. Pour les garder sur un autre compte, utilisez herrscher session set-account <session> <profil> (ou fresh pour une nouvelle conversation)."},
		{"account in use", AccountInUse, Params{"Vendor": "banyan", "Name": "perso", "Sessions": "alpha, beta"}, "banyan/perso used by session(s) alpha, beta, move them with herrscher session set-account first", "banyan/perso utilisé par la ou les sessions alpha, beta, déplacez-les d'abord avec herrscher session set-account"},
		{"env read failed", EnvReadFailed, Params{}, "read env file", "lecture du fichier d'environnement"},
		{"announce key invalid", TransportAnnounceKeyInvalid, Params{}, "HERRSCHER_ANNOUNCE_KEY", "HERRSCHER_ANNOUNCE_KEY"},
		{"skill duplicate", SkillDuplicate, Params{"Name": "demo", "Kind": "bundle", "Owner": "core"}, "herrscher: skill demo from plugin bundle was left out: plugin core already ships one by that name", "herrscher : la compétence demo du plugin bundle a été écartée : le plugin core en livre déjà une de ce nom"},
		{"session list header", SessionListHeader, nil, "Active sessions:", "Sessions actives :"},
		{"session who header", SessionWhoHeader, Params{"Name": "demo"}, "Participants observed in **demo**:", "Participants observés dans **demo** :"},
		{"session renamed", SessionRenamed, Params{"Name": "demo", "To": "neuf"}, "✎ Session **demo** renamed to **neuf**.", "✎ Session **demo** renommée en **neuf**."},
		{"session schedule owns", SessionScheduleOwnsSession, Params{"Schedule": "`nightly`", "Name": "`demo`"}, "⚠️ the schedule `nightly` owns this session by its name: its next window will reopen one under `demo`.", "⚠️ l'horaire `nightly` possède cette session par son nom : sa prochaine fenêtre en rouvrira une sous `demo`."},
	}
	messages := NewMessages()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := messages.Text(i18n.English, tc.key, tc.params); err != nil || got != tc.en {
				t.Fatalf("en = %q, %v; want %q", got, err, tc.en)
			}
			if got, err := messages.Text(i18n.French, tc.key, tc.params); err != nil || got != tc.fr {
				t.Fatalf("fr = %q, %v; want %q", got, err, tc.fr)
			}
		})
	}
}

func TestHostRepliesRenderInEachLanguage(t *testing.T) {
	cases := []struct {
		name   string
		key    Key
		params Params
		en, fr string
	}{
		{"schedule removed", HostScheduleRemoved, Params{ParamName: "nightly"}, "removed nightly (its session, if any, is still there; close it with `session close`)", "nightly supprimé (sa session, si elle existe, reste en place ; fermez-la avec `session close`)"},
		{"model discovery kept", HostModelsDiscoveryKept, nil, "discovery failed, kept the last known list", "découverte échouée, dernière liste connue conservée"},
		{"memory unlinked", HostMemoryUnlinked, Params{ParamFrom: "a", ParamTo: "b"}, "unlinked a -> b", "lien retiré : a -> b"},
		{"agent created", HostAgentCreated, Params{ParamName: "scout", ParamHome: "/w"}, "agent scout created at \"/w\".", "agent scout créé dans \"/w\"."},
		{"checkpoint none", HostCheckpointNone, nil, "no checkpoints", "aucun point de contrôle"},
		{"approve none", HostApproveNone, nil, "nothing is waiting", "rien n'attend de réponse"},
		{"role holds", HostRoleHolds, Params{ParamPrincipal: "chat:1", ParamRole: "viewer"}, "chat:1 holds \"viewer\"", "chat:1 a le rôle \"viewer\""},
	}
	messages := NewMessages()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := map[i18n.Language]string{i18n.English: tc.en, i18n.French: tc.fr}
			for lang, text := range want {
				got, err := messages.Text(lang, tc.key, tc.params)
				if err != nil {
					t.Fatalf("Text(%s, %s) = %v", lang, tc.key, err)
				}
				if got != text {
					t.Fatalf("Text(%s, %s) = %q, want %q", lang, tc.key, got, text)
				}
			}
		})
	}
}

func registerPlugins(t *testing.T, plugins ...contracts.Plugin) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	for idx := range plugins {
		contracts.Default.Register(plugins[idx])
	}
}

func pluginLocales(key, en, fr string) fstest.MapFS {
	return fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(localeEntry(key, en))},
		"fr.json": &fstest.MapFile{Data: []byte(localeEntry(key, fr))},
	}
}

func localeEntry(key, text string) string {
	return fmt.Sprintf(`[{"id":%q,"description":"","other":%q}]`, key, text)
}

func verbPlugin(kind, en, fr string) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategorySkills},
		Catalog:  pluginLocales("fake.verb.help", en, fr),
	}
}

func TestPluginVerbHelpRendersInFrench(t *testing.T) {
	registerPlugins(t, verbPlugin("fake", "Do the thing", "Fais la chose"))
	translator := NewMessages().For(i18n.French)
	if got := translator.Text("fake.verb.help", nil); got != "Fais la chose" {
		t.Fatalf("plugin verb help in French = %q, want %q", got, "Fais la chose")
	}
	if err := translator.Err(); err != nil {
		t.Fatalf("Err() = %v, want nil", err)
	}
}

func TestPluginKeyRendersTheParamsItIsGiven(t *testing.T) {
	registerPlugins(t, verbPlugin("fake", "{{.Drive}} is empty.", "{{.Drive}} est vide."))
	translator := NewMessages().For(i18n.French)
	if got := translator.Text("fake.verb.help", Params{"Drive": "gdrive"}); got != "gdrive est vide." {
		t.Fatalf("plugin key with params = %q, want the connector's text with its params", got)
	}
	if err := translator.Err(); err != nil {
		t.Fatalf("Err() = %v, want nil", err)
	}
}

func TestPluginKeyCollisionIsRefused(t *testing.T) {
	registerPlugins(
		t,
		verbPlugin("alpha", "Do the thing", "Fais la chose"),
		verbPlugin("beta", "Do it again", "Refais-la"),
	)
	err := NewMessages().Err()
	if !errors.Is(err, i18n.ErrDuplicateKey) {
		t.Fatalf("Err() = %v, want i18n.ErrDuplicateKey", err)
	}
	for _, kind := range []string{"alpha", "beta", "fake.verb.help"} {
		if !strings.Contains(err.Error(), kind) {
			t.Fatalf("collision error %q does not name %q", err, kind)
		}
	}
}

func TestPluginCatalogErrorNamesThePlugin(t *testing.T) {
	registerPlugins(t, contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "broken", Category: contracts.CategorySkills},
		Catalog:  fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte("not json")}, "fr.json": &fstest.MapFile{Data: []byte("[]")}},
	})
	err := NewMessages().Err()
	if err == nil || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("Err() = %v, want an error naming the plugin broken", err)
	}
}

type countingCatalog struct {
	fsys  fs.FS
	opens *int
}

func (c countingCatalog) Open(name string) (fs.File, error) {
	*c.opens++
	return c.fsys.Open(name)
}

func TestRenderingDoesNotRereadThePluginCatalog(t *testing.T) {
	opens := 0
	registerPlugins(t, contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "counted", Category: contracts.CategorySkills},
		Catalog:  countingCatalog{fsys: pluginLocales("fake.verb.help", "Do the thing", "Fais la chose"), opens: &opens},
	})
	messages := NewMessages()
	built := opens
	if built == 0 {
		t.Fatal("NewMessages read no plugin catalog, so the count below would prove nothing")
	}
	cause := errors.New("cause")
	for range 5 {
		if _, err := messages.Text(i18n.French, Key("fake.verb.help"), nil); err != nil {
			t.Fatal(err)
		}
		if text := messages.For(i18n.English).Text("fake.verb.help", nil); text == "" {
			t.Fatal("the translator rendered an empty text")
		}
		if err := messages.Failure(i18n.English, cause, Key("fake.verb.help"), nil); !errors.Is(err, cause) {
			t.Fatalf("Failure = %v, want it to match the cause", err)
		}
	}
	if opens != built {
		t.Fatalf("rendering read the plugin catalog %d more times: the catalog must be built once per owner", opens-built)
	}
}

func TestTextFacadeRendersLikeAnOwner(t *testing.T) {
	registerPlugins(t, contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "counted", Category: contracts.CategorySkills},
		Catalog:  countingCatalog{fsys: pluginLocales("fake.verb.help", "Do the thing", "Fais la chose"), opens: new(int)},
	})
	want, err := NewMessages().Text(i18n.French, Key("fake.verb.help"), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Text(i18n.French, Key("fake.verb.help"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("the façade rendered %q, the owner rendered %q", got, want)
	}
}

func TestUntextedNamesEveryLanguageWithoutText(t *testing.T) {
	texts, err := LoadHostTexts()
	if err != nil {
		t.Fatal(err)
	}
	missing := texts.Untexted("cli.help.cmd.nothing.here")
	if len(missing) != len(i18n.Languages()) {
		t.Fatalf("Untexted = %v, want every language", missing)
	}
}

func TestUntextedIsEmptyForADeclaredKeyWithItsText(t *testing.T) {
	texts, err := LoadHostTexts()
	if err != nil {
		t.Fatal(err)
	}
	if missing := texts.Untexted(CommandHelpKey([]string{"session", "list"})); len(missing) != 0 {
		t.Fatalf("Untexted = %v, want none", missing)
	}
}
