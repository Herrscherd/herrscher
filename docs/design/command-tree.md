# Arbre de commandes : conception

Conception de l'issue #581. Le document fixe les décisions de conception. Il ne contient pas de code de production.

Référence : `master` à `d52503250`. Contrats : `herrscher-contracts` v0.84.0, la version que herrscher consomme (`go.mod`), vérifiée sur un clone frais du tag.

## 0. Ce que la base contient

`herrscher-contracts` v0.84.0 :

- `Cmd` (`command_api.go`) : `Path`, `Params`, `Help` (clé de catalogue), `Run`, `ReadOnly`, `Access`, `UIReach`. `Cmd` porte donc déjà l'accès et la portée, pas seulement le chemin et le handler.
- `Param` (`Name`, `Help`, `Required`, `ValueRequired`), `Input` (avec `JSON bool`), `Result` (une notice ou des données, `result.go`), et `Builder` (`New`, `Help`, `Param`, `ValueParam`, `Access`, `Reads`, `Reach`, `Do`). `Param` ne porte aucune marque de rendu.
- `Resource` (`access.go`) est une chaîne ouverte : un plugin en nomme (`access.go:3`). `Level` (`access.go:13`) est une chaîne à quatre valeurs, `LevelRead`, `LevelWrite`, `LevelSend`, `LevelAdmin`, que `known()` valide (`access.go:34`). `Access` est la paire des deux.
- `UIReach` (`ui_reach.go`) : quatre modes, dont la valeur zéro (le plugin propriétaire seul).
- `Effect` (`connector.go`) : `EffectRead`, `EffectWrite`, `EffectSend`, `EffectAdmin`, avec `Level()` (`access.go:43`), et une valeur zéro invalide (`iota + 1`). `OperationSpec` porte son `Effect`.
- `CommandSource` (`registry.go:70`) : `Commands() []Cmd`.

Il n'existe ni `Role`, ni `Definition`, ni `Family`, ni `Command`, ni `Sub`, ni `Spec`, ni `Tree`. Le contrat est donc à créer, pas à étendre.

Le fil de commande (`protocol/protocol.go`) porte `CommandRequest` (`Argv`, `Token`, `Lang`) et `CommandResponse` (`Protocol`, `Ok`, `Err`, `Code`, `Notice`, `Output`). La spec n'y figure pas : elle n'est exposée qu'à l'interface (`ui contributions`, `ui catalog`).

Les commandes contribuées par les plugins sont collectées en process par `core/host/contrib.go:33` (`CollectCommands`), qui impose le préfixe `Kind`. Le plugin ne choisit donc pas sa famille.

## 1. Inventaire

Les décomptes viennent de `rg` et `git grep` sur `master`. Ils n'ont pas été mesurés à l'exécution du registre.

| # | Où | Ce qui est écrit | Copie de quoi |
|---|---|---|---|
| 1 | `contracts.New` : 190 occurrences hors tests, dans 47 fichiers (45 fichiers et 146 occurrences dans `core/host`). Sans double compte : 87 littéraux, 12 générés (boucles de `connector_cmd.go`, `connector_add_cmd.go`, `connector_proposals.go` et `host_verbs.go:67`), 91 passées par une constante de famille (`ns*`, `uiFamily`) | chemin, texte, paramètres, handler | déclaration à remplacer par l'arbre |
| 2 | `core/clitext/keys_help.go` : 110 constantes `CmdHelp*` et `helpKeys()` (l.307), entrées `: nil` | clé d'aide de chaque commande | clé dérivable du chemin (§3) |
| 3 | `core/clitext/keys_*.go` : 46 fichiers de production (49 avec les tests) | placeholders de chaque texte (`map[Key][]string`) | hors périmètre (§8.7) |
| 4 | `core/clitext/locales/en.json` et `fr.json` : 202 clés `cli.help.cmd.*` chacun | textes | une entrée par feuille exécutable, aucune pour un groupe (§3) |
| 5 | `core/internal/authz/authz.go` : `viewerVerbs` (l.283, 48 entrées), `memberVerbs` (l.301, 9 littéraux, 13 évalués avec `memberConnectionVerbs`), `memberConnectionVerbs` (l.305, 4), `agentVerbs` d'`authz` (l.236, 48 littéraux et `connectionRequest`), `agentDenies` (l.253), `neverForSessions` (l.326, 12 entrées explicites dont 4 littéraux, et 8 verbes évalués : les 7 de `mcpWrites` et `mcpHeader`), `stewardAsks` (l.345, 6 littéraux, 14 évalués avec `sessionCreate` et `mcpWrites`), `roleMapVerbs` (l.232), `sessionLifecycleVerbs` (l.266) | droits par rôle, écrits en chaînes | le droit d'une commande vit hors de sa déclaration |
| 6 | `authz.go` : `definitionOf` (l.207, allow, deny, exempt par rôle), `readWords` (l.639) utilisé par `Writes` (l.647) | lecture ou écriture devinée sur le dernier mot du verbe | `Cmd.ReadOnly` existe déjà : deux sources pour le même fait |
| 7 | `core/cli/registry.go` : `MarkSecret` (l.77), `MarkCredentialURL` (l.83), `MarkCommand` (l.89), `MarkTool` (l.95), `Overlap` (l.56), `Add` (l.194, `errDuplicateCommand` l.200), `Families` (l.213) ; `core/host/cli.go:215-225` (`newRegistry`, qui pose les marques) | paramètres secrets, paramètres-commande, outil d'agent, familles réservées | faits par paramètre rangés à part, indexés par chemin |
| 8 | `core/cli/usage.go` (`usageKeys`, l.15), `core/clitext/keys_usage.go` (`usageKeys`, l.62) et `cli.usage.group.*` (l.5 à 13) | regroupement de l'aide | à dériver de la famille |
| 9 | `herrscher-contracts/ui_reach.go` (`UIReach`) : 8 appels `.Reach(` hors tests ; `core/host/ui_apps.go:397-398` modifie la portée d'une copie des verbes avant `CheckVerbs`, en affectant le champ `Reach` | portée pour les interfaces de plugin (#471) | propriété du nœud, héritée |
| 10 | `cli.Spec` (`core/cli/registry.go:464`), le type `commandSpecJSON` (`core/host/memory_cmd.go:353`), les types `spec` (`core/selftools/catalog.go:103`) et `param` (l.96) | la même spec de commande, quatre fois | un seul type dans contracts (§6) |
| 11 | branches JSON : 57 lignes `if` … `JSON` dans `core/` (`git grep -nE '\bif\b.*JSON' -- 'core/*.go' ':!*_test.go'`), 77 dans tout le dépôt hors tests | choix du format par chaque commande | un résultat typé et un seul rendu (§5) |
| 12 | parseurs : `Registry.parse` (`core/cli/registry.go:407`), 16 `flag.NewFlagSet` hors tests (dont 2 dans `tools/`), et des boucles maison (§5) | plusieurs parseurs | un seul parseur des verbes, avec les exceptions de §5 |
| 13 | collisions de montage, huit contrôles : `contributionClashError` (`core/host/contrib.go:50`, deux chemins égaux chez un même plugin) ; `errDuplicateCommand` (`core/cli/registry.go:200`, dans `Registry.Add`) ; `ContributedClashError` (`core/cli/registry.go:205`, type dans `core/cli/clash.go`, chevauchement d'une commande contribuée) ; `pluginKindReservedError` et `pluginPathOverlapError` (`addContributedVerbs`, `core/host/cli.go:173-192`) ; `pluginKindClaimedError` (`setAsideConnectorKinds`, `core/host/cli.go:194`, levé l.207 ; type `core/host/errors.go:244`) ; `verbTakenError` (`freeVerbs`, `core/host/connector_host.go:63-82`) ; `pluginMemoryFamilyError` (type `core/host/errors.go:277`, construit `core/host/memory_cmd.go:37`) | huit façons de dire qu'un chemin est pris ou fermé | un seul `contracts.Tree.Insert` (§6) ; répartition : cinq dès C1 (`contributionClashError`, `errDuplicateCommand`, `ContributedClashError`, `pluginPathOverlapError`, `pluginMemoryFamilyError`), `verbTakenError` en Hc, `pluginKindReservedError` et `pluginKindClaimedError` en Hp (§2, « Arbre ») |
| 14 | `Registry.Commands()` (`registry.go:654`), lu à plat par `core/host/ui_cmd.go:55,62` | liste à plat des commandes | parcours de l'arbre |
| 15 | routage hors registre, par nom : `runManageCmd` (`main.go:229`, quatre verbes : `setup`, `plugin`, `update`, `install`) ; `runCommand` (`main.go:249`, `switch` de vingt et un cas : `bridge`, `serve`, `plugin-host` et dix-huit verbes dont `session`, `agent`, `host`, `approve`, `role`, `memory`, `service`, `vault`, `mcp`, `connect`, `proxy`, `condense`, `health`, `usage`, `whoami`, `worktree`, `account`, `models`), qui appelle aussi `terminalConnector` (`connector_cmd.go` à la racine, l.46, `main.go:294`) ; `routeWorktree` (`main.go:308`) ; `runForwarded` (`main.go:319`) transmet au démon les verbes inconnus ; `core/host/operator.go` : `forwardedLocally` (l.11), `daemonOnly` (l.15), `stateLockedLocally` (l.19), `daemonOwned` (l.23), et le mécanisme qui les applique, `forwarderFor` (l.27), `localRunRefusal` (l.54) et `forwardDaemonOwnedCommands` (l.33) | où s'exécute chaque verbe (local, démon, verrou d'état) | propriété déclarée du nœud, héritée (§2) |
| 16 | `core/host/authz.go` : `sessionArgs` (l.72), `notASessionArgs` (l.127) ; `core/host/memory_cmd.go` : `memoryOpenFamilies` (l.45, `memory` et `skill`) | quels verbes une session reçoit, quel paramètre nomme la session, et lesquelles de ces familles sont ouvertes aux plugins | propriété du nœud |
| 17 | décisions d'hôte qui dépendent du principal, de l'argument ou d'un état : `guardSessionCall` (`core/host/session_guards.go:58`), `choiceAnsweredAsMessage` (`owner_link.go:78`), `namesNoRule` (`core/host/authz.go:310`), `unlinkedIdentity` (l.390), `answersPlainChoice` (`owner_link.go:65`), `actsThroughMapping` (`core/host/authz.go:617`), `personlessMayReach` (l.613), `StewardAct` (`core/internal/authz/authz.go:279`), `answersAccessQuestion` (`core/host/access_question.go:477`) et `Request.AccessAnswer` (`core/internal/authz/authz.go:144`) | décision hors du seul chemin | §2, « Décisions hors arbre » |
| 18 | `MarkContributed` et `Contributed` (`core/cli/registry.go:43`, `:51`, posé `core/host/cli.go:189`, lu `core/host/authz.go:220` et `core/host/ui_cmd.go:52`) ; `selftools` (`exposes`, `core/selftools/catalog.go:185`) ; `Tool` | origine et exposition d'un nœud | propriété du nœud (racine `Plugin()`, `Tool`) |
| 19 | comparaisons de chemins de commande en chaîne (`rg` sur `core/host` et `core/internal/authz` : `path[0] ==`, `path[1] ==`, `verb ==`, `Join(path, " ") ==`, `case`) : `clientFamilies` (`core/host/connector_host.go:235`) ; `isSessionCreate` (`core/internal/authz/authz.go:461`) et `RefusalSessionCreate` (`core/host/refusal_text.go:57`) ; `restartsTheDaemon` (`core/host/session_guards.go:39`, lu `core/host/hub.go:225`) ; `isSessionLifecycle` (`authz.go:270`) et `isUnnamedRefused` (`authz.go:274`) ; `answeredApproval` (`core/host/authz.go:495`, branches `approve allow`, `approve deny` et `session pick`) ; `selfTool` (`connector_host.go:84`) ; `notASessionArg` (`connector_host.go:362`) ; `isAdd` (`connector_host.go:131`) ; `connectorHost.of` (`connector_host.go:96`) ; `path[0] != v.family` (`core/host/connector_cmd.go:215` et `:222`, `core/host/connector_proposals.go:175`) ; `remove` (`connector_cmd.go:716`) ; `verbOwners.owns` (`core/host/ui_cmd.go:318`) ; `match` et son préfixe de famille (`authz.go:488` et `:492`) ; `commandVerb` (`core/host/deviceaudit.go:66`) ; `contributed(path[0])` (`core/host/plugin_writes.go:65`) ; `session fork` (`core/host/checkpoint_cmd.go:81`, voir ligne 343 de « Décisions hors arbre ») | chemin | voir « Décisions hors arbre », lignes du tableau marquées « (19) » |

Comptes :

- Commandes natives : 190 occurrences de `contracts.New` hors tests (87 littéraux, 12 générés, 91 via une constante), plus les commandes générées (`core/host/connector_cmd.go` et `core/host/connector_add_cmd.go` par connecteur, `ModelsCommands` à `core/host/models_cmd.go:126`). Le total exact est `len(Registry.Commands())` après démarrage. La PR H1 (§7) l'affiche.
- Familles natives : 34. Les 28 littéraux et constantes de la liste suivante : `agent`, `commands`, `connection`, `device`, `health`, `host`, `memory`, `models`, `person`, `project`, `role`, `routes`, `service`, `session`, `set`, `skill`, `whoami` (17 littéraux) ; `approve`, `config`, `env`, `mcp`, `org`, `schedule`, `settings`, `ui`, `usage`, `vault`, `worktree` (11 constantes). S'y ajoutent `setup` et `plugin` (§8.3), et les quatre verbes de `runCommand` absents de cette liste : `account`, `condense`, `connect` et `proxy`, rattachés comme suit. Les six feuilles de premier niveau (`whoami`, `commands`, `health`, `routes`, `usage` et `condense`) sont comptées dans ces 34 familles : chacune est une famille à une seule feuille, montée au sommet (§2, « Groupe et feuille »), et `condense` est l'une des quatre ajoutées ci-dessus. `account` est une famille native : `list` en lecture, `add`, `remove` et `default` en écriture, rôle `Operator`, routage local. `condense` est une famille feuille : effet `Write`, rôle `Operator`, routage local. `connect` est une famille à trois feuilles : `connect status` (rôle `Viewer`, sessions `SessionAll`, effet `Read`), `connect login <provider>` et `connect logout <provider>` (rôle `Operator`, effet `Write`). Aujourd'hui `connect <provider>` ouvre la connexion et `logout` est un mot reçu après le fournisseur (`connect_cmd.go:42-68`) ; la nouvelle forme est décidée en §8.16. `proxy` est une famille à deux feuilles : `proxy command` (effet `Admin`) et `proxy events` (effet `Read`), rôle `Operator`, routage local. Le paramètre `channel` disparaît (§8.17). Plus les familles de connecteur, générées par connecteur. Les nœuds rattachés hors registre déclarent `SessionNever` (§2, « Nœuds rattachés hors registre »).
- Commandes contribuées : elles vivent dans les dépôts des plugins. Leur nombre ne se mesure pas dans ce dépôt.

Exemple qui montre le problème : `ui prefs get` est un verbe de lecture (`viewerVerbs`), mais une session ne le lance jamais (`neverForSessions`, motif `ui prefs *`). Sa lecture ne dit donc rien de son accès aux sessions. Ces deux faits sont déclarés sur le nœud, pas déduits.

## 2. Types, effets, accès, routage et règles

### Types

Les types fermés vont dans `herrscher-contracts`. Un type entier fermé a une valeur zéro invalide, sauf `Shown`, dont la valeur zéro est écrite (voir plus bas).

```go
type Role uint8
type Level uint8
type SessionAccess uint8
type Daemon uint8
type Shown uint8
```

- `Role` : `RoleOwner`, `RoleOperator`, `RoleMember`, `RoleViewer`, et `RoleNone`. Il remplace `authz.Role`, qui est aujourd'hui une chaîne et contient `RoleAgent` et `RoleSteward`. Il ne contient aucune session : ces deux valeurs sortent de `Role` et deviennent des variantes de `Holder`. `ParseRole(string) (Role, error)` est la seule entrée depuis une chaîne stockée ; une chaîne inconnue est une erreur de parse, sans repli sur un rôle. Son texte (`String()`) reste celui de la chaîne actuelle, `""` pour `RoleNone`, pour que le golden ne change pas de valeur. `RoleNone` est la valeur que `RoleOf` renvoie pour un humain sans attribution (§2, « RoleNone et Holder »). Un nœud ne peut pas déclarer `RoleNone` comme rôle minimum (R2).
- `Level` : `LevelRead`, `LevelWrite`, `LevelSend`, `LevelAdmin`, avec `ParseLevel(string) (Level, error)` et `String()`. C'est le type fermé qui remplace la chaîne de `contracts.Level` (décision §8.14). Les textes restent `lire`, `écrire`, `envoyer` et `administrer`, et `Level` les porte par `MarshalText` et `UnmarshalText`, pour que le JSON garde la chaîne.

Sites à migrer en H2 (`rg` sur `d52503250`, hors tests, tous ceux que `contracts.Level` ou le champ `Level` touchent) :

- `core/host` : `access_question.go` (l.26, 94, 210, 320, 324, 351, 382, 395, 461, 467, 473, 474 ; `requestLevelOf` l.467 convertit la chaîne reçue) ; `connection_cmd.go:142`, `refusal_text.go:51` et `connection_share_cmd.go:27` (`string(...)` sur un niveau, qui devient `String()`) ; `connection_share_cmd.go` (l.25, 55, 94 à 100, 153, 218 ; `shareLevelOf` l.94 parse la chaîne reçue) ; `connection_token.go` (l.137, 152, 163, 182) ; `connector_cmd.go:208` (`Builder.Access(access.Resource, access.Level)`) ; `relay.go:98` ; `relay_share.go` (l.32 à 63 ; `Level(right.Share.Level)` l.58) ; `session_cmd.go:130`, `session_issue_cmd.go:79` et `session_pr_cmd.go:173` (`Access(nsSession, LevelSend)`).
- `core/internal/manager/commands.go:15` (`Access("session", LevelWrite)`).
- `core/internal/authz/authz.go` : l.148, 196, 309 à 316, 323 et 410.
- `core/keyproxy` : `lease.go` (l.28, 52 à 77) ; `proxy.go` (l.66, 69, 460, 478, 562, 563) ; `record.go:34`, champ écrit en JSON.
- `core/internal/state` : `shares.go:35` et `access_grants.go:19` gardent la chaîne stockée, parsée au chargement par `ParseLevel` ; une chaîne inconnue est une erreur. `access_grants.go:40` et `:87` comparent ces chaînes et passent par le même parse.

Les sites de `Level` ne sont pas tous des niveaux de l'accès : `connectors/service.go:229` (un `Effect`), `health.go:315`, `models_discovery.go:420` et `usage_cmd.go:381` (des `ProbeAccess` et `DiscoveryAccess`) n'en sont pas et ne migrent pas.
- `Resource` reste une chaîne ouverte : un plugin en nomme (`access.go:3`). Il n'est pas un ensemble fermé, donc il ne change pas de type.
- `SessionAccess` : `SessionAll` (la session lance le verbe, lecture ou écriture), `SessionReads` (elle ne lance que les lectures), `SessionAsks` (elle le remet à l'opérateur), `SessionNever` (refusé, même avec accord). La valeur zéro est invalide.
- `Daemon` : `DaemonNone` (le verbe s'exécute dans le processus appelant), `DaemonIfRunning` (il est transmis au démon quand le démon tourne, sinon il s'exécute localement), `DaemonRequired` (il est transmis au démon, et refusé sans lui). Il reproduit `daemonOwned` (`DaemonIfRunning`) et `daemonOnly` (`DaemonRequired`) de `core/host/operator.go`. La valeur zéro est invalide : chaque racine fixe la sienne (`DaemonNone`).
- Le verrou d'état (`stateLockedLocally`, aujourd'hui `session gateways`) est un booléen `StateLocked` du nœud : le verbe est refusé quand le verrou d'état est tenu par un autre processus.
- `Shown` : ce que le rendu montre d'un paramètre. Ses valeurs sont `ShownPlain` (valeur zéro, écrite : un paramètre sans marque s'affiche tel quel), `ShownSecret` (la valeur n'apparaît jamais), `ShownCredentialURL` (l'URL sans son utilisateur ni son mot de passe) et `ShownCommand` (la ligne de commande, formes secrètes masquées). `Param` porte un champ `Shown`. `Secret()`, `CredentialURL()` et `CommandLine()` le posent sur le dernier paramètre déclaré. Posée sans paramètre déclaré, une de ces marques est refusée au montage (`ErrParam`). Les faits de `MarkSecret`, `MarkCredentialURL` et `MarkCommand` vivent donc sur le paramètre, plus indexés par chemin.
- `Holder` (§2, « RoleNone et Holder ») : la somme scellée que reçoivent les fonctions d'autorisation de `authz`. Elle est construite dans `core/internal/authz` à H2.
- `Agent` et `Steward` sont deux variantes de `Holder`, pas des rôles de nœud : ce sont deux façons, pour une session, d'être traitée. Le nœud les décrit par `SessionAccess`, et l'accès du steward est un second champ (`Stewards`), pas un rôle à part.
- `Effect` : on réutilise `contracts.Effect` (`connector.go`), qui a quatre valeurs : `EffectRead`, `EffectWrite`, `EffectSend`, `EffectAdmin`. Pas de second type. « La session demande à l'opérateur » n'est pas un effet, c'est un accès de session (`SessionAsks`).
- `Access` n'est plus une déclaration de niveau pour un nœud de `Tree`. Un nœud déclare une ressource (`Resource`, ouvert) ; le niveau d'une feuille de `Tree` est `Effect.Level()` (§2, « Règle de niveau »). `Builder.Access(resource, level)` (`command_api.go:69`) garde son paramètre `level` jusqu'à Cf, parce que les natives non migrées s'en servent (`levelRefused`, `core/internal/authz/authz.go:322`, lit `req.Access.Level`) ; Cf le retire avec `Cmd.Access`. `contracts.Access`, la paire que `OperationSpec.Access()` (`access.go:58`) dérive déjà de l'effet, reste la forme dérivée.

**Passage de l'effet à la classe de connecteur.** La classe (`ConnectorClass`, qui reste un type de décision dans `authz`) se calcule déjà à partir de l'effet (`connectorVerbs.class`, `core/host/connector_cmd.go:237-262`) :

| `Effect` ou verbe de l'hôte | Classe | Remarque |
|---|---|---|
| `EffectRead` | `ConnectorRead` | |
| `EffectWrite` | `ConnectorAsk` | une écriture passe à l'opérateur pour une session |
| `EffectSend` | `ConnectorSend` | |
| `EffectAdmin` | `ConnectorOperatorOnly` | |
| hôte : `list`, `log` (effet `Read`) | `ConnectorRead` | déclaré sur le nœud, comme toute feuille |
| hôte : `add`, `remove` (effet `Write`) | `ConnectorAsk` | idem |
| hôte : `propose` (effet `Send`, propriété `Propose`) | `ConnectorPropose` | la propriété pose la classe ; la décision est celle de `Send` (même ligne de la table des connecteurs) |
| hôte : `grant`, `usage`, `prune`, `proposals`, `keep`, `ignore` (effet `Admin`) | `ConnectorOperatorOnly` | idem |
| verbe d'aucun connecteur | `NotConnector` | pas de classe : le nœud porte son rôle et ses sessions (§2, « Règles ») |

La classe `ConnectorPropose` vient de la propriété `Propose` du nœud `propose` de l'hôte, et non de l'effet : la propriété est posée une fois, sur ce nœud, et la table la lit sans liste de noms. La classe reste distincte de `Send` parce que le golden (b) compte `ConnectorPropose` parmi les six classes de `ConnectorClass`. Les nœuds `list`, `log` et `propose` de l'hôte déclarent `Tool` vrai (`selfTool`, `core/host/connector_host.go:84`).

### Les trois niveaux

Un type de base, `Definition`, porte les propriétés (§2, « Règles ») : chaque propriété est un `optional[T]`, c'est-à-dire une valeur et son booléen de présence, qui enregistre si le nœud l'a posée. Trois types de nœud le portent. Chacun est produit par son constructeur et fermé par une méthode non exportée : un `FamilyNode` n'a pas de `Run`, un `GroupNode` pas d'`Effect`, un `LeafNode` pas de sous-commande. Le mélange ne compile pas.

```go
type optional[T any] struct{ value T; set bool }

type Definition struct {
	role        optional[Role]
	sessions    optional[SessionAccess]
	stewards    optional[SessionAccess]
	access      optional[Resource]
	reach       optional[UIReach]
	tool        optional[bool]
	plugins     optional[bool]
	daemon      optional[Daemon]
	stateLocked optional[bool]
	reconciled  optional[bool]
	self        optional[bool]
	announced   optional[bool]
	roleRefusal optional[Key]
	propose     optional[bool]
	lifecycle   optional[bool]
	unnamed     optional[bool]
	restarts    optional[bool]
	creates     optional[bool]
	answers     optional[bool]
}

type FamilyNode struct{ def Definition; name Name; commands []Command }
type GroupNode struct{ def Definition; name Name; subs []LeafNode }
type LeafNode struct{ def Definition; name Name; run func(context.Context, Input) (Result, error); effect Effect }

type Command interface{ command() }
type Node interface{ node() }

func Family(name Name, role Role, commands ...Command) FamilyNode
func Group(name Name, subs ...LeafNode) GroupNode
func Leaf(name Name, effect Effect, run func(context.Context, Input) (Result, error)) LeafNode
```

Les constructeurs prennent ce qui n'a pas de défaut : `Family` exige le rôle, `Leaf` exige l'effet et le `Run`. Une famille ou un groupe prend ses enfants en argument variadique, copié à la construction (`slices.Clone`). Il n'existe pas de méthode d'ajout : aucun tableau n'est partagé entre deux nœuds.

`FamilyNode` et `LeafNode` sont des `Node`, qui montent au sommet. `LeafNode` et `GroupNode` sont des `Command`, qui se posent sous une famille. `Group` n'accepte que des feuilles : la profondeur de trois est donc imposée par le type.

Les méthodes communes à tout nœud sont `Role`, `Sessions`, `Stewards`, `Daemon`, `StateLocked`, `Plugins`, `Reach`, `Tool`, `Access` (la ressource), `Reconciled`, `Announced` et `RoleRefusal` ; `Self` n'existe que sur une feuille. Chacune rend un nœud neuf et enregistre sa présence (§2, « Règles »). `Help`, `Param` et `ValueParam` existent sur `LeafNode`, où les paramètres sont déclarés. Il n'y a ni méthode `Command`, ni `Sub`, ni `Run`, ni `Effect` : ces données entrent par les constructeurs.

Noms retenus. Les noms de l'issue (`Family`, `Command`) gardent leur sens : `Family` est le constructeur d'une famille, `Command` est le nom de l'interface des nœuds qu'une famille porte. `Group` prend ses feuilles à la construction. Les types qui portent les données sont `FamilyNode`, `GroupNode` et `LeafNode` ; `Group` et `Leaf` sont leurs constructeurs. La méthode `Agents` de l'issue s'appelle `Sessions`, et `Stewards` s'y ajoute. Raison : une session steward n'est pas un agent (`Steward` est une variante de `Holder`, accordée par l'opérateur à une session, `GrantableToSession`). La méthode `Reads()` disparaît : l'effet est l'argument de `Leaf`, `contracts.EffectRead` pour une lecture, un seul moyen de le dire. La marque de ligne de commande du `Builder` s'appelle `CommandLine()`, car `Command` désigne l'interface des nœuds fils.

Validation des noms. Un nom est un type `Name`, qui ne se construit que par `ParseName(string) (Name, error)` : un segment non vide, minuscule, sans espace ni `*`. Les constructeurs prennent un `Name`, donc un nom invalide ne peut pas atteindre `Family`, `Group` ni `Leaf`. L'erreur de `ParseName` remonte à la construction de la racine, et `Tree.Insert` ne vérifie plus les noms (`ErrName` disparaît de R6).

Pas de variable de paquet. Les familles sont produites par des fonctions appelées depuis la racine de composition (`core/host/cli.go`), jamais déclarées en variable de paquet. Les racines (§2, « Racines ») sont des fonctions pour la même raison.

Arbre. `contracts.Tree` est l'ensemble des familles montées, natives et contribuées. `Tree.Insert(node Node) error` est l'unique point d'entrée du montage : il applique R1 à R6 et les contrôles de collision de §1, ligne 13, et renvoie une erreur de montage typée. C1 y écrit les cinq contrôles qui ne lisent que les nœuds. Les trois autres restent dans l'hôte jusqu'à la PR qui fait entrer leurs données dans l'arbre : `verbTakenError` en Hc, `pluginKindReservedError` et `pluginKindClaimedError` en Hp (§7). `Tree` est créé dans `herrscher-contracts` par C1, avec `Insert` et ses tests ; `core/cli` le lit à partir de H2.

Recherche. `Tree.Lookup(args []string) (LeafNode, []string, bool)` rend la feuille du chemin le plus long et les arguments restants. Il est écrit en C1, remplace `Registry.Resolve` (`core/cli/registry.go:273`) pour les décisions de l'hôte (`core/host/authz.go:205` et `:451`) à partir de H2, et `Registry.Resolve` disparaît en Hf.

### Groupe et feuille

R1 demande qu'un nœud soit un groupe (sous-commandes) ou une feuille (`Run` et `Effect`), famille comprise. Le type garantit l'essentiel : `FamilyNode`, `GroupNode` et `LeafNode` ne se mélangent pas. Un `LeafNode` n'a pas de `Command`, un `GroupNode` n'a ni `Run` ni `Effect`, un `FamilyNode` n'a ni `Run` ni `Effect`. Une famille peut être une feuille : les verbes de premier niveau sans sous-commande (`whoami`, `commands`, `health`, `routes` et `usage`, en lecture et au rôle `Viewer`, et `condense`, §1, « Comptes ») sont des `LeafNode` montés au sommet.

Le type ne voit pas trois cas, et R1 les refuse au montage (`ErrShape`) : un `LeafNode` dont le `Run` est nul (passé explicitement à `Leaf`) ; un `GroupNode` sans sous-commande ; un `FamilyNode` sans commande (une liste vide n'est pas un type). Un effet de valeur zéro passé à `Leaf` est refusé par R4 (`ErrEffect`). Le test R1 de C1 couvre les trois cas et une feuille de sommet valide.

### Règles

| Propriété | Hérite | Défaut | Déclarée par |
|---|---|---|---|
| Rôle minimum | oui, surchargeable à tout niveau | aucun : une commande sans rôle effectif ne se monte pas | famille (obligatoire à la construction : `Family(name, role, …)`) |
| Accès des sessions (`Sessions`) | oui | racine native `SessionAsks` ; racine plugin `SessionAll` | famille ou nœud |
| Accès du steward (`Stewards`) | oui | racine native `SessionAll` ; racine plugin `SessionAll` | famille ou nœud |
| Effet (`Effect`) | non | aucun | chaque feuille, famille feuille comprise (obligatoire) |
| Handler (`Run`) | non | aucun | feuille seule |
| Accès (ressource, `Access`) | oui, en bloc | absent : facultatif pour une native (§2, « Règle de niveau ») ; obligatoire pour un plugin à partir de I8 (§8.1) | famille ou nœud |
| Portée (`Reach`) | oui | le plugin propriétaire seul (valeur zéro de `UIReach`) | famille ou nœud |
| Outil d'agent (`Tool`) | oui | faux | famille ou nœud |
| Ouverture aux plugins (`Plugins`) | oui | faux pour une famille native ; vrai pour `memory` et `skill` (§8.19) | famille |
| Routage (`Daemon`) | oui | fixé par la racine : `DaemonNone` pour `Native()` et `Plugin()` ; une famille de `daemonOwned` déclare `DaemonIfRunning` ; `session seed` déclare `DaemonNone` | famille ou nœud |
| Verrou d'état (`StateLocked`) | oui | faux | famille ou nœud |
| Réconciliation (`Reconciled`) | oui | vraie ; faux pour les nœuds contribués, les nœuds `approve` et les familles de connecteur. La lecture seule n'est pas stockée : elle se lit sur l'effet au point d'usage | famille ou nœud |
| Porte sur soi (`Self`) | non | faux | feuille seule. Le sujet de la feuille est l'appelant lui-même : `org join` et `org leave` la portent. Une feuille `Self` est exemptée de la règle de niveau (§2, « Règle de niveau »), et `Tree.Insert` refuse `Self` sur une feuille dont le rôle minimum n'est pas `RoleViewer` (`ErrSelf`). `ui prefs set` et `ui apps set` (`Member`) ne la portent pas, car `RoleMember` détient `LevelWrite` et n'a besoin d'aucune exemption |
| Annonce à la session (`Announced`) | oui | vraie | famille ou nœud. Faux : l'exécution du verbe n'est pas annoncée à la session. `Announced` gouverne deux choses : l'admission (`admitted`, `core/host/authz.go:267`, qui classe `direct` ou `steward` et n'admet que les écritures qui annoncent) et la notice d'exécution (`announceSelfRun`, `core/host/hub.go:222`). `approve ask` et `env request` le portent, donc ni admis ni annoncés (§2, « Verbes que les sessions lancent aujourd'hui ») |
| Refus sans rôle (`RoleRefusal`) | oui | aucun | famille ou nœud. Le message du refus d'un appelant sans rôle (`Human(RoleNone)`, hors socket local). `device`, `role`, `person` et `connection` le portent |
| Propriété de proposition (`Propose`) | non | faux | feuille seule. Pose la classe `ConnectorPropose` sur le nœud `propose` de l'hôte (§2, « Connecteurs ») |
| Cycle de session (`Lifecycle`) | non | faux | feuille seule. `session close`, `session archive` et `session interrupt` la portent ; lue par `StewardAct` et `Escalable` (`sessionLifecycleVerbs`) |
| Refus sans sujet (`Unnamed`) | non | faux | feuille seule. Refusée sans session nommée : `session end` et les trois verbes de `Lifecycle` (`isUnnamedRefused`) |
| Redémarrage du démon (`Restarts`) | non | faux | feuille seule. `service restart` et `service update` la portent ; leur échec efface la reprise (`restartsTheDaemon`) |
| Création de session (`Creates`) | non | faux | feuille seule. `session create` la porte ; `RefusalSessionCreate` est le genre de refus qu'elle appelle (`isSessionCreate`) |
| Réponse à une approbation (`Answers`) | non | faux | feuille seule. `approve allow`, `approve deny` et `session pick` la portent ; l'argument qui nomme l'approbation reste lu par l'hôte (`answeredApproval`) |
| Paramètres | non | aucun | chaque commande, avec des valeurs `Param` partagées |

Les propriétés héritées ne sont pas des champs publics à valeur zéro. Chaque méthode qui les pose (`Role`, `Sessions`, `Stewards`, `Daemon`, `StateLocked`, `Plugins`, `Reach`, `Tool`, `Access`) enregistre sa présence dans un champ non exporté, accompagné d'un booléen de présence. Un nœud qui n'appelle pas la méthode hérite. Une valeur zéro passée explicitement, comme `Role(0)`, est enregistrée comme posée et refusée au montage par R3 (`ErrOverride`) ; une valeur zéro d'effet l'est par R4 (`ErrEffect`). Le choix est celui-ci, et non un refus à la compilation : Go accepte toujours la conversion `Role(0)` d'un entier, et un type-structure accepterait le littéral `Role{}`. Aucune valeur zéro ne signifie donc « non posé ».

R1. Un `FamilyNode` a au moins une commande, un `GroupNode` au moins une sous-commande, un `LeafNode` un `Run` non nul. Le type écarte le mélange et l'absence d'effet ou de `Run` à la construction ; R1 refuse le reste (`ErrShape`). Un groupe sans `Run` est valide. Un rôle effectif absent est refusé par R2, pas par R1.

R2. Une commande dont le rôle effectif est absent est refusée au montage (`ErrNoRole`). Le rôle effectif est celui du nœud, puis de sa famille, puis de la racine. Une famille exige son rôle à la construction : `Family(name, role, …)` n'en accepte pas d'absent. Le rôle minimum est un rang : `RoleOwner` au-dessus d'`RoleOperator`, au-dessus de `RoleMember`, au-dessus de `RoleViewer`. `RoleNone` n'est pas un rôle minimum : un nœud qui le déclare est refusé au même titre qu'un nœud sans rôle. Un humain atteint un nœud si son rôle est égal ou supérieur au rôle minimum du nœud. Un verbe présent dans plusieurs listes de l'état actuel (36 verbes sont à la fois dans `viewerVerbs` et `agentVerbs`) n'a qu'un nœud, donc un seul rôle minimum : le plus bas de ceux que ces listes lui donnent (§4, « Règle de priorité »).

R3. Un enfant redéfinit ce qu'il veut dans les deux sens. Exemple de l'issue : `ui prefs set` passe en `Member` sous une famille `Viewer`. Un enfant qui ne pose rien hérite. Une redéfinition posée (présence enregistrée) avec une valeur hors du type fermé (valeur zéro de `Role`, `Level`, `SessionAccess` ou `Daemon`) est refusée (`ErrOverride`). Le test R3 de C1 couvre une redéfinition valide, un enfant qui ne pose rien, et une `Role(0)` posée explicitement, qui doit être refusée. Une famille transmet son rôle à ses fils par la même présence : un fils qui ne pose pas de rôle hérite de celui de sa famille. Le plancher des plugins est `RoleOperator` : une commande contribuée dont le rôle effectif est `RoleMember` ou `RoleViewer` est refusée au montage (`ErrPluginRole`, R6). C'est le comportement actuel : `permits` ne laisse un verbe de plugin qu'à `Owner`, `Operator`, `Agent` et `Steward`, parce que seules les définitions de `Owner`, `Operator`, `Agent` et `Steward` portent `plugins: true` (`definitionOf`, `core/internal/authz/authz.go:207-224`). Un plugin ne peut donc pas descendre sous ce plancher, et une redéfinition de rôle sous `RoleOperator` pour une commande contribuée est une erreur de montage.

R4. L'effet ne s'hérite pas. Un `FamilyNode` et un `GroupNode` n'en ont pas, ce que le type impose : `ui` ne peut pas dire « tout ce qui est dessous est une lecture ». Un `LeafNode` dont l'effet est nul est refusé (`ErrEffect`). Une feuille dont l'accès des sessions est `SessionReads` et dont l'effet n'est pas `EffectRead` est refusée au montage par une erreur nommée (`ErrSessionReads`).

R5. Les accès des sessions se résolvent par le nœud, puis son parent, puis la racine. Un détenteur `Agent` ou `Steward` n'est pas jugé par le rôle minimum : il est jugé par son accès (`Sessions` ou `Stewards`), §4. Une session invitée n'est pas un détenteur `Agent` ni `Steward` : son détenteur est la personne invitée, `Human(RoleViewer)` (§2, « Les trois voies de `roleOf` »), jugée par le rang de son rôle comme tout humain. R5 ne vise donc que `Agent` et `Steward`. Une résolution qui aboutit à une valeur zéro, c'est-à-dire une racine incomplète, est refusée (`ErrSession`).

R6. Une erreur de construction est une erreur de montage, jamais un `panic`. Un nom invalide est refusé par `ParseName` à la construction (§2, « Validation des noms »). `Tree.Insert` renvoie l'erreur, enveloppant R1 à R5, `ErrSelf` (§2, « Règles »), `ErrParam` (marque de paramètre sans paramètre déclaré : `Secret()`, `CredentialURL()` ou `CommandLine()` avant tout `Param`), ou l'une des huit collisions de §1, ligne 13, et le test de chaque arbre échoue en CI. Une commande contribuée sous le plancher de R3 (`ErrPluginRole`) en fait partie. Une erreur de montage d'un nœud natif est dure : le démon ne démarre pas et la CI échoue. Une erreur de montage d'un plugin écarte le plugin avec un avertissement, comme `admitPluginVerbs` le fait aujourd'hui. Le refus d'un plugin sans ressource déclarée suit cette règle (§8.1) : il est écrit dans `Tree.Insert` en I8, après Hp, quand les plugins y entrent. Avant I8, l'absence d'accès est une décision d'autorisation (`Undeclared`), pas une erreur de montage.

### Racines

Les défauts vivent sur deux racines, produites par les fonctions `contracts.Native()` et `contracts.Plugin()`. Ce ne sont pas des variables de paquet : une variable partagée se modifie à l'exécution, une fonction produit une valeur neuve. Aucune logique de montage ne porte de défaut en dur.

- `Native()` : pas de rôle par défaut (R2), accès des sessions `SessionAsks`, accès du steward `SessionAll`, routage `DaemonNone`, verrou libre, aucune ouverture aux plugins. Une session ne lance que ce qui est déclaré, et l'opérateur tranche le reste. Sa portée est la valeur zéro de `UIReach`, qui désigne le plugin propriétaire : un natif n'a pas de propriétaire, donc aucune interface de plugin ne l'atteint.
- `Plugin()` : rôle `RoleOperator`, accès des sessions `SessionAll`, accès du steward `SessionAll`, routage `DaemonNone`. Ce sont les valeurs qu'impose aujourd'hui `permits` : `contributed && def.plugins` vaut vrai pour `Owner`, `Operator`, `Agent` et `Steward`, et faux pour `Member` et `Viewer`. Le golden (§4) doit le confirmer. `RoleOperator` est aussi le plancher de tout nœud contribué (R3) : un plugin ne peut pas le redéfinir plus bas. Le plugin ne choisit pas son routage : sa racine le fixe.
- L'accès obligatoire d'un plugin ne fait pas partie de la racine. Jusqu'à la PR I8, un plugin sans accès se monte, et `Undeclared` le refuse à l'exécution (§8.1).

### RoleNone et Holder

**État actuel.** `RoleOf` (`core/internal/authz/authz.go:507-530`) rend un `Role`, qui est une chaîne et peut valoir `RoleAgent` ou `RoleSteward` (`RoleAgent`, `authz.go:42`, pour une session) : une session et un humain partagent donc le type de retour. **Cible (H2).** `HolderOf` rend un `Holder`, et aucune fonction ne rend plus un `Role` qui vaut agent ou steward (§2, « Types »).

`RoleNone` est la valeur que `RoleOf` renvoie aujourd'hui, et que `HolderOf` renverra sous la forme `Human(RoleNone)`, pour un principal humain qui n'a aucune attribution : le socket local, une session et un appareil ne sont pas concernés. La condition exacte est : la table d'attributions ne donne aucune attribution à un humain (`HoldsHumanAssignment`, `authz.go:533`, faux). Dès qu'une attribution humaine existe, tout autre humain sans attribution devient `RoleViewer` (`authz.go:523-529`). `RoleNone` est défini à `core/internal/authz/authz.go:29` (`RoleNone Role = ""`). La valeur zéro de `Role` reste invalide, donc `RoleNone` est une valeur explicite, jamais un défaut.

C'est l'état d'une installation où personne n'a de rôle, et celui des passerelles. C'est une règle du produit et une décision de sécurité assumée : herrscher ne fixe aucun droit à un appelant sans rôle, et la passerelle applique ses propres règles. `Decide` accorde alors la demande sans regarder le verbe (`authz.go:390-392`) ; l'hôte refuse ensuite les verbes qui exigent un rôle (`refuseWithoutRoles`, §2, « Décisions hors arbre »).

`Holder` est la somme scellée que reçoivent les fonctions d'autorisation de `authz` (`Decide`, `Describe`, `Undeclared`, `Escalable`) : `Human(Role)`, `Agent` et `Steward`. `Role` ne contient aucune session. Un humain sans attribution est `Human(RoleNone)`. `HolderOf` (cible H2, qui remplace `RoleOf`, `core/internal/authz/authz.go:507-530`) établit le `Holder` d'un principal à partir de la table d'attributions : il en est la source. La somme est scellée : seul `authz` la construit et la consomme, par une interface à méthode non exportée.

**Les trois voies de `roleOf`.** `roleOf` (`core/host/owner_link.go:33-45`) rend aujourd'hui un rôle par trois voies, et `HolderOf` les porte toutes :

1. Le propriétaire déclaré par la passerelle : `actsAsDeclaredOwner` (`core/host/owner_link.go:57`) donne `Human(RoleOwner)`.
2. La session invitée : `IsGuestSession` (`core/internal/state/people.go:95`) donne `Human(RoleViewer)`. Le détenteur est la personne invitée, pas la session.
3. Les rôles par groupes : `mappedRole` (`core/host/owner_link.go:47`) puis `Highest(held, mapped)` (`core/internal/authz/authz.go:576`) rendent le plus élevé des deux.

Pour que `HolderOf` soit pur, l'hôte lui passe ces trois faits (propriétaire déclaré, session invitée, rôle mappé), et `authz` en tire le `Holder`. `linkDeclaredOwner` (`core/host/owner_link.go:12`) sort de l'autorisation. Il est appelé une seule fois, à la résolution de l'identité par l'hôte, avant les trois chemins qui décident d'un principal : `authorize` (`core/host/authz.go:194`), `admitSpeaker` (`core/host/authz.go:601`) et `mayWatchEvents` (`core/host/authz.go:537`, appelé par `core/host/devicelisten.go:501`). Aujourd'hui `authorize` et `admitSpeaker` l'appellent, et `mayWatchEvents` ne l'appelle pas. Diff de décision, dans un seul cas : un propriétaire déclaré non encore lié, quand la table d'attributions n'a aucune attribution humaine. Sans lien, `actsAsDeclaredOwner` (`core/host/owner_link.go:57`) est faux, `roleOf` rend `RoleNone` (`authz.RoleOf`), et `mayWatchEvents` refuse ; une fois lié, le rôle est `Owner` et l'abonnement est permis. Si la table a une attribution humaine, le propriétaire non lié est `RoleViewer`, qui peut déjà regarder les événements : aucun diff. La PR qui déplace l'appel le déclare dans son titre. La liaison précède `unlinkedIdentity` (`core/host/authz.go:195`) et `roleOf`, parce qu'elle écrit le lien que `unlinkedIdentity` lit. Une fois ce lien posé, `authz` ne fait plus d'écriture. R5 reste vrai, car la session invitée n'est pas un détenteur `Agent` ni `Steward`.

Usages hôte de `RoleNone` (cas `Human(RoleNone)`) :

- `authorize` (`core/host/authz.go:192`, cas à `l.202`) : il refuse les verbes `device`, `role`, `person` et `connection` à un appelant qui n'est pas le socket local (`refuseWithoutRoles`, l.447), et réduit la décision aux réponses aux approbations (`refuseUnsafeAnswer`, l.468, appelé avec `RoleNone` par `refuseWithoutRoles`, l.465).
- `mayWatchEvents` (`core/host/authz.go:537`, test à l.539) : il renvoie faux.
- `whoami` (`core/host/whoami.go:93`) : il affiche « none ».
- `deviceaudit` (`core/host/deviceaudit.go:145`) : il traite ce cas à part.
- `role_cmd.go:55` : il affiche le texte de la clé `clitext.HostRoleNone` quand il n'y a aucune attribution.

### Règle de niveau

La règle de niveau est une seconde vérification, à l'exécution, après le rôle minimum : un holder (humain, agent ou steward) doit atteindre à la fois le rôle minimum du nœud et le niveau de la feuille. Ce niveau est `Effect.Level()` de l'effet de la feuille (`access.go:43`), et c'est la seule source de niveau pour une feuille de `Tree`. Pour une feuille de `Tree`, la déclaration d'accès porte une ressource, jamais un niveau : il n'existe pas de second niveau à contredire l'effet. Le montage ne vérifie pas la cohérence du rôle minimum avec le niveau.

Aujourd'hui `levelRefused` (`core/internal/authz/authz.go:322`) ne s'applique qu'aux feuilles qui déclarent un accès. La règle ne s'applique qu'aux feuilles de `Tree` (§7, H2) : une feuille native qui n'est pas encore migrée garde `levelRefused` sur le niveau de son `Builder.Access` jusqu'à la PR de sa famille, qui la fait passer dans `Tree` avec son effet. Pour une feuille de `Tree`, elle s'applique à tout holder, et le niveau de la feuille est son effet. Une feuille `Self` (§2, « Règles ») est seule exemptée : elle agit sur l'appartenance de l'appelant, donc son sujet est l'appelant et la règle de niveau n'a rien à juger. Le seul verbe qui la porte est `org join` et `org leave` (verbes de `viewerVerbs` qui modifient quelque chose : les autres sont des lectures). Son rôle minimum reste en place. Les refus qui en résultent apparaissent au golden (f) ; une PR de famille qui en produit un le déclare dans son titre (§7, règle de diff).

L'ensemble des niveaux de chaque holder est `Holder.Levels()` (dans `authz`, à H2). Il remplace `levelsOf` (`authz.go:309`) :

- `Owner`, `Operator`, `Steward` : les quatre niveaux ;
- `Member`, `Agent` : `LevelRead`, `LevelWrite`, `LevelSend` ;
- `Viewer` : `LevelRead` ;
- `RoleNone` : aucun niveau (sans effet, car `Decide` l'accorde avant).

Un refus de niveau est `RefusalNoLevel` (`authz.go:180`). Il ne s'applique pas aux plugins (`Contributed`) tant qu'ils sont hors de `Tree` (jusqu'à Hp), et leur niveau porte alors sur la classe : `Request.class` (`core/internal/authz/authz.go:147`) classe comme `ConnectorOperatorOnly` une feuille de plugin dont l'effet est `EffectAdmin`, que seuls `Owner` et `Operator` exécutent. La racine `Plugin()` donne déjà le rôle minimum `RoleOperator`.

Les feuilles natives qui déclarent un accès aujourd'hui gardent leur niveau porté par `Builder.Access` : `session create` (`core/internal/manager/commands.go:15`) déclare `LevelWrite`, et `session send` (`core/host/session_cmd.go:130`), `session issue comment` (`core/host/session_issue_cmd.go:79`) et `session pr reply` (`core/host/session_pr_cmd.go:173`) déclarent `LevelSend`. `contracts.Cmd` n'a pas d'effet (`command_api.go:6-14`) : ce champ est la seule source de leur niveau jusqu'à la PR de leur famille, qui les fait passer dans `Tree` avec leur effet (`EffectWrite` pour `session create`, `EffectSend` pour les trois autres). Leur diff au golden (f) le déclare. Leur ressource reste facultative pour une native.

### Nœuds rattachés hors registre

Aujourd'hui `account`, `condense`, `proxy`, `connect login`, `connect logout`, `setup` (sans `check`), `update` et `install` ne sont pas dans le registre du démon : `runCommand` et `runManageCmd` (`main.go:229` et `:249`) les traitent localement, et aucune session ne les lance. Leurs familles déclarent `SessionNever` pour `Sessions` et `Stewards`. Un enfant qui doit rester ouvert, comme `connect status`, le redéfinit (R3). Le golden (e) vérifie qu'un steward est refusé sur `proxy command`, `connect login` et `account add`.

Trois verbes d'hôte sont au contraire déjà dans le registre du démon : `connect status`, `setup check` et `plugin list`, plus `plugin add` et `plugin rm` (`hostVerbs`, `host_verbs.go:155-170`, ajoutés par `serve.go:135`). Leurs nœuds gardent la décision de liste : `connect status`, `setup check` et `plugin list` sont `SessionAll` pour `Sessions` et `Stewards` (`agentVerbs`, `core/internal/authz/authz.go:236-251`). Pour `plugin add` et `plugin rm`, `Sessions` (l'agent) est `SessionNever` (`agentDenies`), et `Stewards` est `SessionAll` (`allowAll`, `authz.go:220`, sans liste qui les refuse au steward). Ces enfants redéfinissent donc `Sessions` et `Stewards` de leur famille (R3).

### Verbes que les sessions lancent aujourd'hui

Ces verbes sont dans `agentVerbs` (`core/internal/authz/authz.go:236`) ou dans `sessionLifecycleVerbs` (`authz.go:266`) : une session les lance sans demander. La table reproduit cette décision, avec le routage de chaque nœud.

| Nœud | Rôle minimum | Sessions | Steward | Effet | Routage | Pourquoi |
|---|---|---|---|---|---|---|
| `approve ask` | `Member` | `SessionAll` | `SessionAll` | `Write` | `DaemonRequired` (`daemonOnly`, sous `approve`) | crée une approbation en attente (état) ; l'opérateur répond ensuite. Aujourd'hui `Writes` le rend faux par une exception nommée (l.649), qui disparaît ; `Announced` faux |
| `env request` | `Member` | `SessionAll` | `SessionAll` | `Write` | `DaemonNone` (hors `daemonOwned`) | crée une demande en attente (état) ; non listé dans `stewardAsks` ; exception nommée de `Writes` (l.649), qui disparaît ; `Announced` faux |
| `connection request` | `Member` | `SessionAll` | `SessionNever` | `Write` | `DaemonNone` (hors `daemonOwned`) | agent exempté de `agentDenies` ; steward refusé, car `neverForSessions` porte `connection *` sans exemption |
| `session close` | `Operator` | `SessionAll` | `SessionAll` | `Write` | `DaemonIfRunning` (sous `session`, `daemonOwned`) | `sessionLifecycleVerbs` : l'agent et le steward les lancent, `Member` et `Viewer` non ; `Operator` les lance par `allowAll` |
| `session archive` | `Operator` | `SessionAll` | `SessionAll` | `Write` | `DaemonIfRunning` (sous `session`, `daemonOwned`) | idem |
| `session interrupt` | `Operator` | `SessionAll` | `SessionAll` | `Write` | `DaemonIfRunning` (sous `session`, `daemonOwned`) | idem |

`approve ask` et `env request` changent l'état (une notice et une approbation en attente). Selon la définition de `EffectRead` (« EffectRead changes nothing », `contracts/connector.go:20`), ce sont donc des écritures : `Write`. Le caractère « demande » reste porté par l'opérateur qui répond, par l'accès de session (`SessionAll`), pas par l'effet.

Conséquences, vérifiées dans `master` : `refuseSessionWritesWithoutInstance` (`core/host/cli.go:425`) est posé quand l'instance n'est pas définie (`core/host/cli.go:411-412`), mais il n'enregistre son intercepteur (`Registry.Intercept`, `core/cli/registry.go:332`) que sur le préfixe `session` (`core/host/cli.go:426`). `approve ask` et `env request` ne sont donc jamais refusés dans cet état, et ne le seront pas : l'effet `Write` ne change rien à ce refus. Le seul effet du passage à `Write` est dans `admitted` (`core/host/authz.go:267`), qui produirait alors une admission, et dans la notice d'exécution qu'elle déclenche (`selfRanNotice`, `core/host/hub.go:233`). Une demande d'approbation ou de variable n'est pas une action que la session doit voir annoncée : leur nœud porte donc `Announced` à faux (§2, « Règles »), et `admitted` n'admet que les nœuds qui annoncent. Le rendu reste celui de `master`, sans diff au golden (g) pour ces deux chemins. Les autres décisions ne changent pas : `approve ask` et `env request` restent permis à `Member` (niveau `LevelWrite` compris) et aux sessions de l'agent et du steward.

### Connecteurs

Une opération de connecteur ne déclare pas de rôle. Elle déclare un `Effect` (`OperationSpec`). Le montage en dérive le nœud, par les deux tables ci-dessous, qui remplacent `connectorPermits` et `isNeverForSessions`. Deux tables, deux faits : l'effet donne la classe (table « Passage de l'effet à la classe », §2, « Types ») ; la classe donne le rôle et les sessions (table ci-dessous). Chaque fait n'est écrit qu'une fois.

| Classe (`ConnectorClass`) | Rôle | Sessions | Steward | Vérification dans `authz.go` |
|---|---|---|---|---|
| `NotConnector` | n'est pas une classe de connecteur : le nœud porte son propre rôle et ses sessions | selon le nœud | selon le nœud | `Request.Connector` vaut `NotConnector` : la règle s'applique au nœud seul |
| Read | `Viewer` | `SessionReads` | `SessionAll` | `connectorPermits` : Owner, Operator, Viewer, Member, Agent, Steward |
| Propose | `Operator` | `SessionAll` | `SessionAll` | `connectorPermits` : Agent et Steward seuls, en plus de Owner et Operator |
| Send | `Operator` | `SessionAll` | `SessionAll` | idem |
| Ask | `Operator` | `SessionAsks` | `SessionAsks` | refusé pour Agent et Steward, escaladé par `Escalable` |
| OperatorOnly | `Operator` | `SessionNever` | `SessionNever` | `isNeverForSessions` vaut vrai pour cette classe |

`connectorPermits` autorise aussi `Owner` et `Operator` pour toute classe, quel que soit le rôle de la colonne.

Règle reproduite : `Request.class()` (`authz.go:147`) classe comme `OperatorOnly` toute commande contribuée au niveau `administrer`. Le montage d'un plugin dérive donc `Operator` et `SessionNever` de l'effet `administrer` de sa feuille, une seule fois.

Les feuilles de connecteur ne prennent que les droits de cette table. Leur gabarit (§3) ne porte que les clés d'aide.

### Routage

Le routage est une propriété du nœud (`Daemon`, `StateLocked`). `Registry.Intercept` (`core/cli/registry.go:332`) est l'unique mécanisme d'enveloppe. Aujourd'hui trois enveloppes l'utilisent : `refuseSessionWritesWithoutInstance` (`core/host/cli.go:425`, refus des écritures de session sans instance), `forwardDaemonOwnedCommands` (`core/host/operator.go:33`, transmission au démon et refus local, posé à `operator.go:35`) et `localizeCommandErrors` (`core/host/host_error_text.go:493`, langue des erreurs, posé à `host_error_text.go:494`). Dans l'arbre, elles restent trois intercepteurs, mais chacun lit les propriétés du nœud (`Writes`, `Daemon`, `StateLocked`, le paramètre qui nomme la session) au lieu du nom du verbe. L'arbre ne crée pas de second intercepteur. À partir de H2, ces intercepteurs lisent le nœud pour chaque famille migrée, et la liste de `operator.go` pour les autres, traduite en propriétés par `legacyNode` (§4). `forwarderFor` et `localRunRefusal` (`core/host/operator.go`, l.27 à 62) sont supprimés en Hf. Le routage des verbes que `runCommand` et `runManageCmd` traitent par nom disparaît dans leur famille (§7).

Valeurs de routage des verbes qui en portent une propre :

- `mcp weight` : `DaemonRequired` (aujourd'hui `daemonOnly`, avec `mcp` en `DaemonIfRunning` pour le reste) ;
- `project` : `DaemonIfRunning` (`daemonOwned`) ;
- `approve ask` : `DaemonRequired` (`daemonOnly`, sous `approve`) ;
- `session seed` : `DaemonNone` (`forwardedLocally`, qui l'emporte sur `session`).

**Routage de démarrage (H1).** Le choix de la cible d'un verbe se fait dans `main.go` (`runManageCmd`, l.229 ; `runCommand`, l.249 ; `routeWorktree`, l.308 ; `terminalConnector`, `connector_cmd.go:46`). Ces fonctions sont dans le paquet `main`, qui n'est pas importable. H1 extrait ce choix, sans changer de comportement, dans un paquet `core/route` :

```go
func Resolve(cmd string, args []string, terminal func(kind string) bool, facade func(sub string) bool) Target
```

`Target` est un type fermé à six valeurs : `TargetManage` (`setup`, `plugin`, `update`, `install`), `TargetStart` (`bridge`, `serve`, `plugin-host`), `TargetVerb` (un verbe de la liste de `runCommand`), `TargetWorktreeFacade` (`worktree` suivi de l'une des cinq sous-commandes de `IsWorktreeFacadeSub`), `TargetTerminal` (un connecteur terminal) et `TargetForwarded` (le reste, transmis au démon). `main` appelle `Resolve` et choisit la fonction d'exécution selon la cible. Le paquet n'importe ni `core/host` ni `main` : les deux prédicats lui sont passés. Le golden (§4, c) couvre `Resolve` pour chaque nom. La liste de `runCommand` que `Resolve` recopie est transitoire : chaque PR de famille retire ses verbes de la copie, qui disparaît en Hc, après `terminalConnector` ; `core/route` disparaît en Hf.

`core/route` disparaît en Hf : chaque famille porte son `Run` et son routage, chaque sous-commande de `worktree` porte son `Run` (façade pour les cinq de `IsWorktreeFacadeSub`, registre pour les autres), et chaque famille de connecteur porte le sien (Hc).

### Décisions hors arbre

Règle de tri : ce qui dépend du seul chemin du verbe se déclare sur le nœud ; ce qui dépend du principal, d'un argument, de la configuration ou d'un état reste dans `authz` ou dans `core/host`, et le golden le couvre quand même (§4, e), sauf pour un état qui ne tient pas dans une table, testé alors dans `core/host`.

| Mécanisme (où) | Dépend de | Où il va | Golden |
|---|---|---|---|
| `Registry.Intercept` (`core/cli/registry.go:332`) : trois enveloppes, `refuseSessionWritesWithoutInstance` (`cli.go:426`), `forwardDaemonOwnedCommands` (`operator.go:35`) et `localizeCommandErrors` (`host_error_text.go:494`) | le routage et l'effet du nœud ; l'état (instance, langue de session) reste dans `core/host` | `Registry.Intercept` reste l'unique mécanisme d'enveloppe ; chaque intercepteur lit le nœud (§2, « Routage ») | (c) et (e) |
| `guardSessionCall` (`core/host/session_guards.go:58`) : refus d'`env set`/`unset` sur un secret, et de `session set-budget` au-dessus du parent | principal session, valeur d'argument, parent | reste dans `core/host`, appelé après `authorize` pour une session seule | (e), avec clés secrètes et budgets d'exemple |
| `choiceAnsweredAsMessage` (`core/host/owner_link.go:78`) : réécrit `session pick` en `session send` | principal hors session | reste dans `core/host` | (e) |
| `answersAccessQuestion` (`core/host/access_question.go:477`) et `Request.AccessAnswer` (`authz.go:144`) | la commande répond à une question d'accès | champ de `Request`, rempli par l'hôte (`core/host/authz.go:229`) ; dimension du golden pour `Decide` (`AccessAnswer` vrai et faux) | (b) |
| `namesNoRule` (`core/host/authz.go:310`) : refuse `approve rule` sans règle nommée | argument | reste dans `core/host`, avant `Decide` | (e), avec et sans nom |
| `unlinkedIdentity` (`core/host/authz.go:390`) : refuse une identité non liée à une personne | principal | reste dans `core/host` | (e) |
| `answersPlainChoice` (`core/host/owner_link.go:65`) : choix simple d'un invité sans identité liée | principal, `guestMayTalkTo` | reste dans `core/host` | (e) |
| `actsThroughMapping` (`core/host/authz.go:617`) : rôle venu d'un mapping de groupe | principal | reste dans `core/host` | (e) |
| `personlessMayReach` (`core/host/authz.go:613`) : personne vide ou locale | principal | reste dans `core/host` | (e) |
| `StewardAct` (`core/internal/authz/authz.go:279`) : marque l'acte annoncé comme steward | principal steward, chemin | reste dans `authz` | (b), pour `Steward` |
| `splitPluginRefusals`, `isPluginRefusal`, `admitPluginVerbs` (`core/host/cli.go:478-500`) | montage d'un plugin | supprimés en Hf : une erreur de montage d'un plugin est une erreur typée de `Tree.Insert`, qui écarte le plugin (R6) | hors golden : erreurs de montage, couvertes par les tests R1 à R6 de C1 |
| `addPluginMemoryVerbs` (`core/host/memory_cmd.go:30`) et `pluginMemoryFamilyError` (`core/host/errors.go:277`) : verbes de plugin hors `memory` et `skill` | chemin | propriété `Plugins` de la famille (§2, « Règles ») ; refus de `Tree.Insert` (huitième collision) | (a), pour `memory` et `skill` |
| `routeWorktree` (`main.go:308`) et `IsWorktreeFacadeSub` (`core/host/worktree_route.go:6`) | chemin | chaque sous-commande porte son `Run` ; supprimés en Hf | (c) jusqu'à Hf |
| `terminalConnector` (`connector_cmd.go:46`) | nom d'un connecteur terminal | chaque famille de connecteur porte son `Run` (Hc) ; `Resolve` le garde jusqu'à Hc | (c) |
| `MarkContributed` et `Contributed` (`core/cli/registry.go:43`, `:51`) | origine du nœud | propriété du nœud, posée par la racine `Plugin()` ; supprimés en Hf | (a) |
| `pluginKindClaimedError` (`core/host/errors.go:244`, levé `core/host/cli.go:207`) | collision de famille avec un connecteur | l'une des huit collisions de §1, ligne 13, dans `Tree.Insert` à partir de Hp | hors golden : montage, couvert par les tests de `Tree.Insert` en Hp |
| `cli.Spec`, `commandSpecJSON`, `spec` et `param` de `selftools` | rendu de la spec | un seul `contracts.Spec` (§6) | (g) |
| `isReadOnlyCommand` (`core/host/mcp_cmd.go:30`) : court-circuite la réconciliation de `mcp weight` | effet du nœud | `Effect` du nœud (`Writes`) ; supprimé en Hf | (b), via `Writes` |
| `selfRestarts.admit` (`core/host/session_guards.go:43`) et `budgetWithinParent` (l.87) | état (fenêtre de redémarrage) et parent | reste dans `core/host` | testé dans `core/host`, pas au golden (état) |
| `displaySubject` (`core/host/authz.go:277`), `Registry.Redacted`, `Masks`, `Secretive` (`core/cli/registry.go:118-133`) | paramètre secret | `Shown` du paramètre (§2, « Types ») ; supprimés en Hf | (g) |
| `vault.IsSecretEnv` (`core/vault/vault.go:583`) | nom de la clé | reste dans la garde de `guardSessionCall` | (e) |
| `selftools` `exposes` (`core/selftools/catalog.go:185`) | verbe marqué `Tool` | propriété `Tool` du nœud | (a) |
| `CapabilityEnvPair` (`core/host/capabilities.go:22`) et la fonction `agentVerbs` de `core/host/capabilities.go:30` (distincte de la liste `agentVerbs` d'`authz`, `core/internal/authz/authz.go:236`) : verbes annoncés aux agents | `Decide` pour un agent | lisent `Decide`, sans liste propre | (e), via `Decide` pour `Agent` |
| `resolvePluginWrites` (`core/host/plugin_writes.go:41`), `verbClasses` (`:60`) et `verbClass` (`:72`) : politique des écritures de plugin, `HERRSCHER_PLUGIN_WRITES` (`plugin_writes.go:14`) | configuration ; valeur inconnue = ask | reste dans `core/host` | (e), pour chaque valeur de configuration |
| `dispatchAuthorized` (`core/host/hub.go:261-285`) : routage côté démon après autorisation | chemin et routage du nœud | lit le nœud en H2 | (c) |
| `hubBridgeEnv` (`core/host/serve.go:257`) : transmet la classe des connecteurs, l'exposition et les verbes aux sessions | listes d'authz | dérivé de l'arbre (`Decide`, `Tool`) ; supprimé avec les listes | (e) et (g) |
| `approval.RequiresHuman` (`core/internal/approval/human.go:33`) | approbation | reste, décision d'hôte | (e) |
| `commandsVerb` (`core/host/memory_cmd.go:322`) : choix JSON ou texte | `Input.JSON` | rendu unique (§5) | (g) |
| `dispatchAuthorized` (`core/host/hub.go:264-270`) : gardes par nom qui injectent un contexte (`isSessionSeedCommand`, `isSessionHandoffCommand`, `isSessionForkCommand`) | nom du verbe seul | propriété du nœud : `session seed`, `session handoff` et `session fork` portent leur fonction d'injection ; la garde par nom disparaît en Hf | (c) et (e) |
| `dispatchAuthorized` (`core/host/hub.go:272-282`) : contournements de la réconciliation par nom (`isContributedCommand`, `nsApprove`, lecture seule, `isAdd`) | nom du verbe, origine et effet | propriété du nœud `Reconciled` (table « Règles ») : faux pour les nœuds contribués, `approve` et les familles de connecteur (Hc) ; la lecture seule se lit sur l'effet (`Writes`) ; supprimé en Hf | (c), via `Effect` |
| (19) `isSessionCreate`, `RefusalSessionCreate`, `restartsTheDaemon`, `isSessionLifecycle`, `isUnnamedRefused`, `selfTool`, `notASessionArg`, `isAdd`, `connectorHost.of`, `path[0] != v.family`, `remove` (`connector_cmd.go:716`), `match` et son préfixe | le chemin seul (verbe, famille, préfixe) | propriété du nœud : `Creates`, `Restarts`, `Lifecycle`, `Unnamed`, `Tool`, paramètre qui nomme la session (`sessionArgs`), `Reconciled` faux pour les familles de connecteur, arbre (`Tree.Lookup`) ; les lectures par nom disparaissent en Hf (Hc pour les familles de connecteur) | (a), (b), (c), (d) |
| (19) `answeredApproval` (`core/host/authz.go:495`) : argument qui nomme l'approbation et son choix | argument (`input`) et chemin (`approve allow`, `approve deny`, `session pick`) | le chemin est la propriété `Answers` du nœud ; la lecture de l'argument reste dans `core/host` | (e), pour chaque forme d'argument |
| (19) `verbOwners.owns` (`core/host/ui_cmd.go:318`) et `commandVerb` (`core/host/deviceaudit.go:66`) : plugin propriétaire d'un verbe et découpage du verbe pour l'audit | origine et nom du nœud | origine (racine `Plugin()`) et nom du nœud ; supprimés en Hf | (a) et (g), pour l'audit |
| (19) `plugin_writes.go:65` (`contributed(path[0])`) : refus des écritures de plugin en mode `ask` | origine (`Contributed`) et effet (`Writes`) du nœud | lit `Contributed` et `Writes` du nœud, la configuration reste dans `core/host` | (e), pour chaque valeur de configuration |
| `refuseSessionWritesWithoutInstance` (`core/host/cli.go:425`) : refus des écritures de session quand l'instance n'est pas définie, intercepteur posé sur le préfixe `session` seulement | effet du nœud (`Writes`) et état (instance non définie) | l'effet vient du nœud ; l'état reste dans `core/host` | (e), instance définie et non définie, pour `session` seulement |
| `localizeCommandErrors` (`core/host/host_error_text.go:493`) : langue du message d'erreur, lue dans le paramètre `name` | paramètre qui nomme la session (`sessionArgs`, §4 d) et état (langue de la session) | le paramètre est une propriété du nœud ; la langue reste lue dans `core/host` | (g), rendu d'erreur |
| `uiApps.dirOf` (`core/host/ui_apps.go:342`) et `uiAppVerbs` (`core/host/ui_apps.go:393`) : une application existe pour une personne, et n'atteint que les verbes de portée `UIReachAll` | personne (état : son dossier) et portée déclarée | la portée reste celle du nœud, sans affectation (§8.22) ; l'existence de l'application reste dans `core/host` | (e), et (b) pour `UIReach.Allows` avec un appelant application |
| `escalable` (`core/host/authz.go:242`) : `h.desk != nil`, la présence d'un bureau pour répondre à la session | état (le bureau est branché ou non) | reste dans `core/host`, appelé avec `authz.Escalable` | (e), avec et sans bureau |
| `linkDeclaredOwner` (`core/host/owner_link.go:12`), appelé à la résolution de l'identité (`core/host/authz.go:194`, `:601`, et avant `mayWatchEvents`, `core/host/authz.go:537`) | principal (propriétaire déclaré) et état (le lien existe ou non) | reste dans `core/host`, appelé une fois avant les trois chemins (§2, « Les trois voies de `roleOf` ») | (e), y compris le propriétaire déclaré non encore lié sur `mayWatchEvents` |
| `admitChat` (`core/host/authz.go:546`), `admitCreate` (`:557`), `admitSpeaker` (`:596`) et `guestMayTalkTo` (`:609`), appelés par `hub.go:338` (création), `hub.go:610` (envoi) et `owner_link.go:70` (`answersPlainChoice`) | principal (invité, identité non liée), nom de la session visée (argument) et personne de la session (état) | reste dans `core/host` ; le verbe passé à `authorize` (`session send`, `session create`) reste jugé par l'arbre | (e), avec invité, identité liée et non liée, session de la personne locale et d'une autre personne |
| `refuseWithoutRoles` (`core/host/authz.go:447`) : `switch path[0]` (l.456 à 464) qui choisit le refus sans rôle des familles `device`, `role`, `person` et `connection` | chemin (la famille) ; le test du socket local (`LocalPrincipal`) reste un principal | le chemin est une propriété de la famille, `RoleRefusal` (§2, « Règles »), déclarée par ces quatre familles ; le test du socket local reste dans `core/host` | (e), pour chaque famille et pour le socket local |
| `isAccessRefusal` (`core/host/authz.go:562`), `accessRefusalKey` et le rendu des refus de chat (`core/host/access_refusal_text.go:25-66`) | type de l'erreur (état de l'identité, question d'accès, refus de rôle) | reste dans `core/host` : ce qui classe une erreur dépend de l'erreur, pas du chemin | (e) pour la classe, (g) pour le texte |
| `announceSelfRun` (`core/host/hub.go:219`), `selfRanNotice` (`hub.go:233`) et `selfRanCode` (`hub.go:241`) : notice de l'exécution d'un verbe par la session | `admission.how` (direct, steward, asked : principal et chemin, §4) et résultat de l'exécution | reste dans `core/host` ; la visibilité vient de `Announced` sur le nœud (§2, « Règles ») | (e) pour `how`, (g) pour les notices |

## 3. Clé d'aide et contrôle i18n

- La clé se déduit du chemin : `cli.help.cmd.` suivi des segments joints par `.`, avec `-` remplacé par `_`. Les clés existantes (`cli.help.cmd.agent.set_soul`) suivent cette forme.
- Une clé par feuille exécutable : une feuille de famille ou de commande, et une sous-commande. Un groupe n'a pas de clé. Les feuilles d'un connecteur partagent les clés `cli.help.cmd.connector.*` (`keys_connector.go:6-10`), déclarées une seule fois sur le gabarit de connecteur, rattaché à la racine `Native()`, car les familles de connecteur sont générées par l'hôte (§7, Hc). Ce gabarit ne porte que les clés d'aide : les droits des feuilles de connecteur restent ceux de la table de classes (§2, « Connecteurs »).
- Le contrôle existe déjà, sous un seul mécanisme : `i18ntest.CheckDeclared` de `herrscher-contracts/i18n/i18ntest`. Il vérifie que chaque clé déclarée a son texte dans chaque langue, avec les mêmes placeholders, et que chaque clé présente dans le catalogue est déclarée.
- Aujourd'hui, `core/clitext/clitext_test.go:33` (`TestEveryDeclaredKeyHasItsTextInEveryLanguage`) appelle `CheckDeclared` sur `declaredByName()`, qui inclut `helpKeys()`. `TestEveryKeyFileIsDeclaredOnce` (l.37) vérifie qu'une clé n'est déclarée qu'une fois, `helpKeys()` compris dans ses groupes.
- Le test ne peut pas vivre dans `clitext` pour les clés dérivées de l'arbre. `core/cli` importe `clitext` (`core/cli/usage.go:7`, `core/cli/registry.go:18`), donc `clitext` ne peut pas importer l'arbre. L'arbre des natives est construit par `core/host`, qui est donc le seul paquet qui peut le passer au contrôle.
- Le contrôle des clés dérivées vit donc dans `core/host`. Il appelle `CheckDeclared` une seule fois, avec l'union de deux ensembles : les clés déclarées de `clitext`, et les clés dérivées de l'arbre. Il vérifie en plus les deux règles de clé ci-dessus : une clé par feuille exécutable, aucune pour un groupe, et les feuilles de connecteur sur des clés déclarées une seule fois. Pour cela, `clitext` exporte deux accès, sans logique : `Declared()` (les clés de `declaredKeys()`, `clitext.go:40`) et `Locales()` (le système de fichiers des catalogues, aujourd'hui `fs.Sub(locales, "locales")` dans `clitext_test.go:16`).
- Calendrier. H2 (l'arbre existe) ajoute le test de `core/host`. Il remplace `TestEveryDeclaredKeyHasItsTextInEveryLanguage` (clitext_test.go:33) en Hf, qui le supprime de `clitext`. En Hf, `TestEveryKeyFileIsDeclaredOnce` (l.37) perd son groupe `helpKeys()`, car `helpKeys()` disparaît.
- `i18ncheck` (`tools/i18ncheck/main.go:1`) est un autre sujet : il cherche des phrases écrites en dur dans le code des paquets de présentation. Son entrée est l'AST Go, et il ne lit ni clé ni catalogue. Il reste inchangé, car étendre un scanner de phrases pour y mettre des clés de catalogue mélangerait deux sujets.
- Les paramètres calculés d'une clé d'aide (`SetHelpParams`, `approve_cmd.go:281-285` et `role_cmd.go:18-19` : liste des modes, rôles accordables) se déclarent sur le paramètre ou la feuille dont ils dépendent, et le rendu de `contracts.Spec` les reçoit avec le texte. Aujourd'hui ils sont posés à part, clé par clé.
- À supprimer en Hf : les constantes `CmdHelp*` restantes (chaque famille retire les siennes dans sa PR) et leurs entrées `: nil` dans `keys_help.go`, les entrées de commande des `keys_*.go`, les `cli.usage.group.*` remplacés par la famille. Les clés partagées (`cli.help.param.*`, `CmdParam*`) restent : une seule source par paramètre.

## 4. Lecture par authz

Les listes disparaissent. `authz.permits` lit le nœud du chemin, et le rôle ou la session décide. Pour un humain, la décision suit le rang des rôles (R2) :

- `RoleOwner` : tout, sans règle supplémentaire.
- `RoleOperator` : nœud de rôle minimum au plus `RoleOperator`. Les exceptions d'aujourd'hui, refusées à `Operator` par `definitionOf` (`authz.go:212`) : `role *`, `device approve`, `vault *`, `settings set` et les sept écritures MCP (`mcp add`, `mcp remove`, `mcp restart`, `mcp import`, `mcp enable`, `mcp disable`, `mcp rule`) sont des nœuds de rôle minimum `RoleOwner`. `role map` reste permis : c'est un enfant de `role` qui redéfinit son rôle minimum à `RoleOperator` (R3). Ces nœuds déclarent `RoleOwner` explicitement, ce qui l'emporte sur le `RoleOperator` que la règle de `agentDenies` (ci-dessous) donnerait à `role *`, `device approve` et `vault *`. `settings set`, qui n'est pas dans `agentDenies`, garde `RoleOwner` par la même déclaration. `mcp header` reste permis à `Operator` ; il est refusé aux sessions (§4, « Sessions »).
- `RoleMember` : nœud de rôle minimum au plus `RoleMember`. Les nœuds que les sessions lancent (`agentVerbs` d'`authz`) reçoivent le rôle minimum `RoleMember` dans l'arbre. Une commande de `agentDenies`, refusée à la fois aux sessions et aux membres, reçoit le rôle minimum `RoleOperator`, sauf exemptions déclarées sur le nœud : `connection request` (pour les sessions agent et pour les membres), et `connection move`, `connection share`, `connection unshare` et `connection default` (pour `RoleMember`, `memberConnectionVerbs`). Une commande de `neverForSessions` qui n'est pas dans `agentDenies` (par exemple `ui prefs *` ou `settings get`) reste refusée aux sessions, mais garde le rôle minimum que lui donnent les listes humaines (un membre la lance toujours, par exemple `settings get` ; un lecteur ne la lance que si les listes la lui donnent, par exemple `ui prefs get`).
- `RoleViewer` : nœud de rôle minimum au plus `RoleViewer`.

Pour une session (`Agent`, `Steward`), le rôle minimum ne s'applique pas (R5) :

- agent : `Sessions` à `SessionAll`, ou `SessionReads` avec un effet `Read`, lancé. `SessionAsks` est escaladé à l'opérateur. `SessionNever` est refusé.
- steward : `Stewards` à `SessionAll` lancé. `Stewards` à `SessionAsks` est escaladé. `SessionNever` est refusé.

Conséquence pour les plugins : la racine `Plugin` donne `Sessions` et `Stewards` à `SessionAll`, et le rôle minimum `RoleOperator`. Un agent ou un steward lance donc un verbe de plugin, et un humain `RoleMember` ou `RoleViewer` ne le lance pas. C'est la décision que reproduit `permits` aujourd'hui.

Règle de priorité : un verbe présent dans plusieurs listes (36 verbes dans `viewerVerbs` et dans `agentVerbs` d'`authz`) reçoit le rôle minimum le plus bas de ces listes (R2).

`refuseUnsafeAnswer` (`core/host/authz.go:468`) compare aujourd'hui des rôles en dur : `role != authz.RoleOwner && role != authz.RoleOperator` (l.476), `role != authz.RoleOwner` (l.486 et l.489). Il passe par le rang de `Role` (R2) : « au moins `RoleOperator` » et « `RoleOwner` seul » deviennent des comparaisons de rang, sans liste de noms écrite à la main.

Ce que la table des listes devient, pour les exceptions d'un rôle :

- `ui prefs *`, `ui apps *`, `settings get`, `settings set`, `role *`, `device *`, `person *`, `connection *`, `org *`, `approve allow`, `approve deny`, `vault *` et les écritures MCP (`neverForSessions`) : `Sessions` et `Stewards` à `SessionNever`, sauf les exemptions déclarées sur le nœud. `mcp header` est dans la même liste : il est refusé aux sessions, et reste permis à `RoleOperator`.
- `approve rule`, `approve mode`, `session create`, `config set`, `config unset`, `env set`, `env unset` (`stewardAsks`) : `Stewards` à `SessionAsks`.
- `session close`, `session archive`, `session interrupt` (`sessionLifecycleVerbs`, `authz.go:266`) : rôle minimum `RoleOperator`, `Sessions` et `Stewards` à `SessionAll` (§2, « Verbes que les sessions lancent aujourd'hui »).

Fonctions qui dérivent du même nœud :

- `Escalable` (`authz.go:365`) : lit les accès des sessions (`Sessions`, `Stewards`). Il ne lit pas le routage.
- `Writes` (`core/internal/authz/authz.go:647`) : lit l'effet, et plus `readWords`. Un verbe `Read` est une lecture ; `Write`, `Send` et `Admin` changent quelque chose. L'exception nommée de `approve ask` et `env request` (l.649) disparaît avec le passage de ces deux verbes à `Write` (§2, « Verbes que les sessions lancent aujourd'hui »).
- `Describe` (`authz.go:616`) produit la description des droits à partir de l'arbre, une seule source. Le cœur ne rend qu'une description typée ; l'adaptateur la rend avec le catalogue (`role_cmd.go:158`). En H2, le texte reste en anglais, c'est transitoire : la PR qui type la description (Hf, §7) supprime ce texte anglais. Son diff de texte est compté au golden (e). La PR qui dérive `Describe` de l'arbre (H2, §7) déclare dans son titre le diff de texte attendu, comme la PR I8 déclare son changement de décision.

### Golden

Le test d'équivalence contre une liste recopiée ne prouve rien, puisque la liste est l'oracle et la sortie du même code. Il est remplacé par un golden committé, produit par `master` avant tout changement de code d'autorisation.

Le golden couvre tout ce que la migration remplace, pas seulement les nœuds montés. Il contient :

- a) chaque nœud monté, avec son chemin, `ReadOnly`, `Effect`, `Access` (la ressource), la portée (`Reach`), l'origine (`Contributed`), `Plugins` et `Tool` ; et chaque chemin figurant dans une liste d'authz, monté ou non (par exemple `plugin list`, `setup check`, `plugin add`, `plugin rm`, qui n'ont pas de nœud aujourd'hui). Pour une entrée de motif (`ui prefs *`), le golden évalue le motif lui-même et un verbe qu'il couvre. Les listes sont `viewerVerbs`, `memberVerbs`, `memberConnectionVerbs`, `agentVerbs` d'`authz`, `agentDenies`, `neverForSessions`, `stewardAsks`, `roleMapVerbs`, `mcpWrites` et `sessionLifecycleVerbs`, plus `definitionOf` (`core/internal/authz/authz.go:207-224`, qui porte `device approve` dans la liste refusée à `RoleOperator`, l.212), les drapeaux de nœud `Propose`, `Lifecycle`, `Unnamed`, `Restarts`, `Creates`, `Answers` et `Tool` (pour `list`, `log` et `propose` de l'hôte), et `clientFamilies()` (`connector_host.go:235`) ;
- b) pour chaque chemin de a), la décision de `Decide` pour chaque `Holder` (`Human(RoleNone)`, les quatre rôles humains, `Agent`, `Steward`), chaque valeur de `contributed`, chaque classe de connecteur (les six de `ConnectorClass`, `NotConnector` compris), chaque valeur de `Request.AccessAnswer` (vrai et faux), chaque portée (`UIReach.Allows(owner, caller)` pour un appelant de plugin, pour une application de personne et pour une interface sans plugin, `uiServedBy` à `core/host/ui_cmd.go:137`), et chaque sujet : session absente, session dans le sous-arbre, autre session, même personne, autre personne (`Subject.Person` contre `req.Person`), et le cas `session end` de `isUnnamedRefused` (`core/internal/authz/authz.go:274`), avec et sans sujet ; avec le genre de refus (`RefusalKind`). Ainsi que `Escalable`, `Writes`, `AgentRuns` et `StewardAct`, et la décision pour les feuilles `Self` (`org join` et `org leave`, qui restent permises à `Viewer` : la règle de niveau ne les juge pas) ;
- c) le routage de chaque chemin : `Daemon` et `StateLocked` des nœuds, les valeurs des listes `forwardedLocally` (l.11), `daemonOnly` (l.15), `stateLockedLocally` (l.19) et `daemonOwned` (l.23) de `core/host/operator.go`, la cible rendue par `route.Resolve` (§2, « Routage ») pour chaque nom de `main.go` (`runManageCmd`, `runCommand`), `routeWorktree` et les cinq sous-commandes de `IsWorktreeFacadeSub`, le dispatch par nom de `terminalConnector` (`connector_cmd.go` à la racine, l.46), `dispatchAuthorized` (`core/host/hub.go:261-285`, gardes par nom comprises, l.264 à 282), `isReadOnlyCommand` (`core/host/mcp_cmd.go:30`), `restartsTheDaemon` (`core/host/session_guards.go:39`), et le proxy : `proxy command` et `proxy events` avec leur argv distant (`core/host/proxy_dial.go:41`, §8.17) ;
- d) `sessionArgs` (l.72) et `notASessionArgs` (l.127) de `core/host/authz.go`, pour chaque chemin : le paramètre qui nomme la session, y compris `notASessionArg` (`core/host/connector_host.go:362`) pour les verbes d'hôte des connecteurs ; `memoryOpenFamilies` (`core/host/memory_cmd.go:45`) ;
- e) les décisions d'hôte : `authorize` (`core/host/authz.go:192`) pour chaque `Holder`, avec les trois voies de `roleOf` (propriétaire déclaré, session invitée, rôle mappé) et l'ordre `linkDeclaredOwner`, puis `unlinkedIdentity`, puis `roleOf` (§2, « Les trois voies de `roleOf` ») ; `escalable` (`core/host/authz.go:242`) avec et sans bureau ; la construction du sujet par `subjectOf` (méthode de `hub`, `core/host/authz.go:375`, qui s'appuie sur `inSubtreeOf` l.421 et `lineageOf` l.425) ; `refuseWithoutRoles` (l.447) pour chaque chemin, `refuseUnsafeAnswer` (l.468) pour chaque chemin de réponse à une approbation, chaque rôle et chaque portée, et `mayWatchEvents` (l.537) pour chaque `Holder` ; `Describe` pour chaque `Holder`, texte compris ; les gardes et décisions de « Décisions hors arbre » qui dépendent d'un argument, d'un principal ou d'un état (`guardSessionCall`, `namesNoRule`, `unlinkedIdentity`, `answersPlainChoice`, `actsThroughMapping`, `personlessMayReach`, `choiceAnsweredAsMessage`, `vault.IsSecretEnv`, `approval.RequiresHuman`, `refuseSessionWritesWithoutInstance`, `uiApps.dirOf`, `resolvePluginWrites` pour chaque valeur de configuration), chacune avec un jeu d'arguments qui la déclenche et un qui ne la déclenche pas ; `admitChat`, `admitCreate`, `admitSpeaker` et `guestMayTalkTo` (§2, « Décisions hors arbre ») ; le choix de refus sans rôle par famille de `refuseWithoutRoles` (`RoleRefusal`, avec le socket local) ; `isAccessRefusal` ; la classification `admission.how` (`direct`, `steward`, `asked` : `core/host/authz.go:187` à `:189`, posée à `:270` et `:294`) avec les codes de notice qu'elle choisit (`selfRanCode`, `core/host/hub.go:241`, et `selfFailedCode`), et la notice d'exécution de `approve ask` et de `env request`, qui ne doit pas apparaître (`Announced` faux) ; `mayWatchEvents` pour un propriétaire déclaré non encore lié, avant et après la liaison de `linkDeclaredOwner` ; `admitted` (`core/host/authz.go:260`) pour `approve ask` et `env request`, qui ne sont ni admis ni annoncés ; `answeredApproval` (`core/host/authz.go:495`) pour chaque forme d'argument ; `CapabilityEnvPair` (`core/host/capabilities.go:22`) et la fonction `agentVerbs` de `core/host/capabilities.go:30` pour `Agent` ;
- f) la règle de niveau : `Holder.Levels()` pour chaque holder, `levelRefused` pour chaque couple holder et niveau, toute feuille de `Tree` comprise (les natives non migrées gardent leur contrôle actuel, jusqu'à la PR de leur famille), les feuilles `Self` exceptées, et `RefusalNoLevel` ;
- g) le rendu et le masquage : l'approbation, avec `displayedSubject` (`core/host/turnloop_approval.go:105-111`), qui passe un sujet de commande à `RedactCommand` (`core/cli/command_redact.go:105`) pour `ShownCommand` et `ShownSecret` ; la notice `CodeSessionCloseDirty` (`core/internal/manager/errors.go:274`) avec et sans sa capacité `KeptBranch`, qui remplace le test de code de `renderNoticeText` (`core/cli/registry.go:627`) ; pour chaque chemin qui porte un paramètre `Shown` non plain (aujourd'hui `env set`, `config set`, `settings set` et `agent create` pour `mcp`, `mcp add` pour `paramMCPEnv`, `session create` pour `clone` (URL) et pour `paramCommand`, `agent create`, `session switch` et `session shell` pour `paramCommand`, `approve ask` pour `subject`), la valeur d'exemple rendue ; `localizeCommandErrors` (`core/host/host_error_text.go:493`) pour chaque langue de session ; la sortie de `cli.Spec` (`Specs`, `core/cli/registry.go:473`), de `commandSpecJSON` (`core/host/memory_cmd.go:353`) et des types `spec` et `param` de `selftools`, pour chaque chemin ; le rendu des refus de chat (`core/host/access_refusal_text.go:25-66`) pour chaque classe d'erreur (`isAccessRefusal`, `core/host/authz.go:562`) ; le rendu JSON et texte d'une commande typée, pour chaque valeur de `Input.JSON` (§5) ;
- h) l'aide et les erreurs d'usage, une ligne par chemin ou par erreur : pour chaque parseur remplacé par `Registry.parse` (§5), le couple argv vers `Input` (`parseConnectArgs` `connect_cmd.go:106`, `parseUsageArgs` `usage_cmd.go:80`, `parseHealthArgs` `health_cmd.go:188`, `parseWatchArgs` `session_watch.go:85`, `parseConnectorAdd` `connector_cmd.go:152`, `parseWorktreeFlags` `core/host/worktree_cmd.go:76`, `vault export` `core/host/vault_export_file.go:60`) ; les erreurs d'usage de `core/cli/registry.go` (commande inconnue, l.228 et l.299 ; paramètre requis, l.307 dans `Run` et l.455 dans `checkRequired`, dont la fonction commence à l.449 ; drapeau inconnu, l.431 ; valeur manquante, l.442), rendues par `usageError.render` (`core/cli/usage.go:50`) dans chaque langue ; `Registry.Help` (`registry.go:538`, via `memory_cmd.go:334`) ; et les paramètres d'aide de `SetHelpParams` (`approve_cmd.go:281-285`).

Les rôles de référence sont `Human(RoleNone)` (écrit `""` dans le golden, comme sur `master`), `owner`, `operator`, `member`, `viewer`, `agent` et `steward`. Les rôles de session reçoivent les mêmes cas que les humains.

- Mesure : le total de nœuds est `len(Registry.Commands())` au démarrage de `master`, et il est écrit dans le golden.
- Production : un générateur, fichier de test dans `core/host` (`core/host/command_golden_test.go`), écrit le golden sur `master`. Il lit `sessionArgs`, `notASessionArgs`, `daemonOnly`, les méthodes de `*hub`, `memoryOpenFamilies` et, depuis H1, `route.Resolve`, qui ne peut pas vivre dans `core/internal/authz` : ce sont des fonctions de `core/host` et de `main`. La première PR de la série (H1) contient ce générateur, le fichier golden, et l'extraction de `route.Resolve`, qui ne change aucune valeur du golden : un contrôle CI régénère le golden et exige un diff vide. La valeur du golden est produite sur `master` avant l'extraction.
- Diffs attendus, énumérés : `Writes` change pour `org join` et `org leave`, qui passent de lecture à écriture (leur effet devient `Write`) ; les autres verbes de `viewerVerbs` restent des lectures, car ils ne changent rien. Leur décision ne change pas, car elles portent `Self` (golden b, §2 « Règle de niveau »). `approve ask` et `env request` passent de lecture à écriture sans diff de rendu, car leur `Announced` est faux, et sans diff de refus, car `refuseSessionWritesWithoutInstance` ne les intercepte pas (§2). Diff de décision attendu sur l'autorisation : `mayWatchEvents` pour le propriétaire déclaré non encore lié (golden e). Aucun diff de décision pour `account`, `condense`, `proxy`, `connect login`, `connect logout`, `setup` (sans `check`), `update` et `install` : leur `SessionNever` reproduit leur absence du registre (§2, « Nœuds rattachés hors registre »). Aucun diff pour `connect status`, `setup check`, `plugin list`, `plugin add` et `plugin rm`, qui gardent leurs décisions de liste. Aucune admission ni notice pour `approve ask` et `env request` par une session (golden e) : leur `Announced` est faux. La PR qui déclare chaque effet le dit dans son titre.
- Usage : H2 et chaque PR de famille relancent le même test sur le même fichier. Seul le fichier golden est figé : le harnais de test peut changer avec les types (`Holder`, `Daemon`, `Role`, `Shown`, `Level`), à condition que les valeurs écrites dans le golden restent identiques. Une PR qui modifie le golden change une décision de sécurité ou un rendu, et le dit dans son titre.
- Hors golden : les erreurs de montage (R1 à R6, huit collisions, admission des plugins), testées par les tests de C1 (cinq collisions), par le test de montage de `core/host` (les trois autres, jusqu'à leur PR, §2, « Arbre »), et l'état (`selfRestarts`, `budgetWithinParent`, fenêtres de redémarrage), testé dans `core/host`. Un golden ne représente pas un état, et un montage en erreur n'a pas de décision à comparer.

### Sessions

Une session est jugée par son accès (R5), jamais par le rôle minimum. Les décisions qu'elle reçoit sont celles de `Agent` et `Steward` du golden (b). `mcp header` est refusé aux sessions (`neverForSessions`, `agentDenies`), et permis à `RoleOperator`.

`legacyNode(path)` est un échafaudage interne au dépôt : il rend, pour un chemin de liste, le nœud qui porte sa décision, le temps que les familles migrent une par une sous le golden. Il n'est pas une compatibilité. Aucun format public ni aucune donnée ne le traverse : il ne lit ni ne produit de fichier, de configuration ou de message qu'un utilisateur ou un plugin reçoit, et aucune release publiée ne le rend observable, car il n'existe que dans l'arbre de `master` entre H2 et Hf. Il n'est plus l'oracle du test : le golden l'est. Il est supprimé en Hf, avec les listes qu'il traduit.

`cmdOf(node)` est un second échafaudage interne, de même statut. Il expose chaque `LeafNode` comme `contracts.Cmd` exécutable par `core/cli`, tant que des familles restent en `contracts.New` (H3 à Hn, puis Hc). Ce n'est pas une compatibilité : aucun ancien format n'est lu. Il est supprimé en Hf, et son nom figure dans le test « aucune référence restante » (§7).

## 5. Parseur unique et rendu unique

### Parseur

Garder `Registry.parse` (`core/cli/registry.go:407`), qui est déjà générique, comme seul parseur des verbes.

Basculer sur lui les `flag.NewFlagSet` de verbes, dans la PR de la famille concernée :

- `core/host/worktree_cmd.go:77` (`worktree <sub>`) ;
- `core/host/vault_export_file.go:60` (`vault export`) ;
- `connector_cmd.go:156` (`<kind> add`) : fichier à la racine du dépôt, pas dans `core/host` ;
- `manage/setup.go:67`, `manage/setup_check.go:148`, `manage/manage.go:56` (`plugin`) : `setup` et `plugin` entrent dans l'arbre (§8.3) ;
- `service.go:51` et `:107` : `service` entre dans l'arbre (§8.3).

Garder `flag` pour les binaires de démarrage, qui tournent avant le registre :

- `serve.go:77` (`serveWith`) et `serve.go:486` (`serveFlagSet`). Preuve : `runServe` (`serve.go:35`) lit `--config` par `scanFlag` avant `host.LoadConfig` (l.36) ; `stateFlagPath` (l.447) lit `--state` avant que le registre existe. Le flag est donc la source des deux valeurs qui permettent de construire le registre. Le serveur ne migre donc pas.
- `bridge.go:43` et `pluginhost.go:121` (`plugin-host`) : routés par `runCommand` (`main.go:249`) avant le registre, et démarrés avant lui. Ils restent sur `flag`.
- `manage/lifecycle.go:23` (`update`) et `:130` (`install`) : routés par `runManageCmd` (`main.go:229`) avant le registre. Ils restent sur `flag`.
- `tools/contextab/main.go:99` et `tools/membench/config.go:135` : outils, hors périmètre.

Seuls `serve`, `bridge`, `plugin-host`, `update`, `install` et `tools/` restent hors de l'arbre, sur `flag`. Tous les autres verbes que `main.go` route par nom (§1, ligne 15) deviennent des nœuds, et leur routage est la propriété `Daemon` et `StateLocked` du nœud (§2). Les deux `switch` de `main.go` disparaissent dans leur PR de famille, puis en Hf.

Boucles maison de parsing, localisées (chemins depuis la racine du dépôt) :

- `connect_cmd.go` : `parseConnectArgs` (l.106) et `applyConnectArg` (l.121), qui disparaissent avec la forme `connect login <provider>` et `connect logout <provider>` (§8.16) ;
- `usage_cmd.go` : `parseUsageArgs` (l.80), `usageFlagValue` (l.106), `applyUsageArg` (l.127) ;
- `health_cmd.go` : `parseHealthArgs` (l.188) ;
- `session_watch.go` : `parseWatchArgs` (l.85) et `watchOptions.set` (l.117) ;
- `serve.go` : `scanFlagIn` (l.496), qui relit les flags avant le registre (ci-dessus) ;
- `connector_cmd.go` : `parseConnectorAdd` (l.152), avec `flagPrefix` (l.27).

Hors périmètre, à ne pas confondre avec un parseur de verbes : `core/gitenv/gitenv.go` (options de `git` elles-mêmes), et `core/host/seed_command.go` (qui devine le binaire d'une ligne de commande de backend, `envCommandAt` l.130, sans verbes). Le « seed » de l'issue est le verbe `session seed` (`serve.go:376`, `core/host/vocab.go`), qui reste exécuté localement malgré son ancêtre `session` : son routage est `DaemonNone`, qui remplace `DaemonIfRunning` hérité de `session` (§2, `forwardedLocally`). Le parseur ne traite pas `--` à part.

### Rendu

- Une commande renvoie `contracts.DataResult(v)` ou `contracts.NoticeResult(n)`. Elle ne choisit jamais le format.
- `Input.JSON` (`command_api.go`) porte le `--json`. Aujourd'hui `cli.Render` (`core/cli/registry.go:256-261`) ne choisit pas entre JSON et texte : il rend le texte par `Text` (`registry.go:238`), qui renvoie `fmt.Sprint(data)` pour une donnée. Le rendu unique reçoit `Input.JSON`. Si `JSON` est vrai, il sérialise la valeur typée du résultat ; sinon il la rend en texte par un formateur propre au type de la donnée ; une notice (`NoticeResult`) se rend en texte dans les deux cas. Un seul point de décision remplace les 57 branches.
- Les 57 branches `if` … `JSON` (§1, ligne 11) disparaissent. Chaque famille le fait dans sa PR, et la PR déclare au golden de rendu (§4, g) le diff attendu de sa sortie, JSON et texte compris.
- `cli.Data(text, err)` (`core/cli/registry.go:573`) et `cli.Plain(res, err)` (l.645) renvoient des sorties déjà rendues. Ils sont supprimés en Hf avec les usages qui les appellent, car le rendu unique les remplace.

## 6. Forme exposée aux plugins

Ce qui change :

- `contracts.CommandSource` renvoie `[]Command`, des feuilles et des groupes construits sous la racine `Plugin()`. Le plugin ne donne pas son nom de famille : l'hôte monte ses nœuds sous le `Kind` de son manifeste. C'est déjà le cas (`contrib.go:33`).
- Une seule collision de montage, `contracts.Tree.Insert`, remplace les huit contrôles de collision de §1, ligne 13, y compris `contributionClashError`, `errDuplicateCommand`, `ContributedClashError` et `pluginMemoryFamilyError`. Le refus d'un plugin sans accès déclaré (I8, §7) y est aussi écrit, après Hp. Le plancher des plugins (R3, `ErrPluginRole`) y est écrit dès C1 : une commande contribuée sous `RoleOperator` écarte son plugin, comme les autres erreurs de montage de plugin (R6).
- Une seule spec, `contracts.Spec`, qui remplace `cli.Spec`, `commandSpecJSON` et les types `spec` et `param` de `selftools` :

```go
type Spec struct {
	Path   []string
	Help   Key
	Params []SpecParam
	Effect Effect
	Access *Access
	Tool   bool
}

type SpecParam struct {
	Name     string
	Help     Key
	Required bool
	Value    bool
	Shown    Shown
}
```

Le chemin est une suite de `Name`, le texte rendu est la clé d'aide (§3), `Access` est la paire ressource et niveau dérivée de l'effet (§2, « Types »).

Ce qui ne change pas, et ce qui est précisé :

- Le plugin déclare ses droits (rôle minimum, accès, portée, accès des sessions) dans sa déclaration Go, `Command`, comme il déclare son handler. Cette déclaration est en process : `CollectCommands` la lit dans le même processus.
- Le plugin ne déclare pas son routage : la racine `Plugin()` fixe `DaemonNone` et le verrou libre, comme aujourd'hui pour un verbe hors `daemonOwned`.
- Ce qui ne traverse pas le fil : `CommandRequest` (`Argv`, `Token`, `Lang`) et `CommandResponse` (`Protocol`, `Ok`, `Err`, `Code`, `Notice`, `Output`) ne portent ni le rôle effectif, ni la session appelante, ni une décision. Le plugin déclare, l'hôte décide. La décision d'autorisation reste côté hôte (une seule source : l'arbre de l'hôte).

Déclarer sa famille : il n'en déclare pas. Son `Kind` de manifeste est sa famille, imposée par l'hôte. Le rôle de cette famille est celui de la racine `Plugin()` (`RoleOperator`), posé par l'hôte et non par le plugin. Ce choix évite qu'un plugin prenne le nom d'un autre, et il garde le mécanisme déjà en place.

Passage unique de `CommandSource` (Hp). `herrscher-contracts` change `CommandSource` de `[]Cmd` vers `[]Command` en une seule étape, sans que ses deux formes soient publiées ensemble. L'ordre est : (1) tag de `herrscher-contracts` avec la nouvelle forme seule ; (2) tags des dépôts de plugins compilés contre ce tag ; (3) la PR Hp de herrscher, qui relève `go.mod` vers les deux et supprime l'ancien `CommandSource` dans le même merge. `master` reste sur v0.84.0, la version qui porte l'ancienne forme, jusqu'à Hp. Aucun plugin n'est tagué contre un contrat qui n'a pas encore été publié, et aucune version n'expose les deux formes.

Le retrait de `contracts.New` et des champs de `Cmd` ne se fait pas ici : `Cmd` reste la forme de `CommandSource` jusqu'à Hp. Il se fait dans le tag Cf, après I8 et avant Hf (§7).

L'ordre ne force pas Hp plus tôt : jusqu'à Hp, les plugins restent sur la politique de l'hôte pour les contributions (`permits` avec `Contributed`, `Plugin()` vu comme règle de l'hôte), et `contracts.Tree` ne porte que les natives. Hp précède Hf, qui supprime cette politique.

## 7. Découpage en PR

Chaque PR se fusionne seule, avec ses tests. Le référencement reste `Part of #581` jusqu'à la dernière.

Règle de diff : une PR de famille dont le golden change déclare dans son titre le diff de décision ou de rendu. Quand le golden n'a aucune valeur pour un chemin de la famille (la famille n'a pas de décision aujourd'hui), la valeur par défaut de la racine s'applique, et la PR déclare ce diff. Aucune PR ne garde un ancien mécanisme en repli. Les échafaudages de §4 (`legacyNode`, `cmdOf`) ne sont pas des replis : rien d'observable ne les traverse.

| PR | Dépôt | Contenu | Condition |
|---|---|---|---|
| C1 | herrscher-contracts | types `Role` (uint8, sans session, avec `RoleNone`) et `ParseRole` (une chaîne inconnue est une erreur), `Level` fermé avec `ParseLevel`, `SessionAccess`, `Daemon`, `Shown` ; `Resource` inchangé (ouvert) ; `Builder.Access` inchangé, son niveau reste jusqu'à Cf ; champ `Shown` sur `Param`, avec les méthodes du Builder `Secret()`, `CredentialURL()` et `CommandLine()` (`ErrParam` sans paramètre déclaré) ; nœuds `FamilyNode`, `GroupNode` et `LeafNode` avec leurs constructeurs (`Family` exige le rôle, `Leaf` exige l'effet et le `Run`), interfaces `Command` et `Node`, présence des propriétés héritées ; fonctions racines `Native()` et `Plugin()`, `Tree` et `Tree.Insert` (erreurs de montage R1 à R6, sans `ErrName`, et les cinq collisions de §1, ligne 13, qui ne lisent que les nœuds), `Tree.Lookup` (§2, « Arbre »), `Name` et `ParseName` (§2, « Validation des noms »), `Definition` et `optional[T]` (§2) ; champ `KeptBranch` de `contracts.Notice`, capacité de la notice qui remplace le test de code de `renderNoticeText` (§7, inventaire) ; `contracts.Spec` ; propriétés `Self`, `Announced`, `RoleRefusal`, `Propose`, `Lifecycle`, `Unnamed`, `Restarts`, `Creates` et `Answers` de `Definition` (§2, « Règles ») ; erreurs `ErrPluginRole` et `ErrSelf` ; tests R1 à R6, profondeur trois : R1 sur les trois cas que le type ne voit pas (famille sans commande, groupe sans sous-commande, `Run` nul), R3 sur la présence (redéfinition valide, enfant qui ne pose rien, `Role(0)` refusé) et sur le plancher des plugins (une commande contribuée à `RoleMember` ou `RoleViewer` refusée avec `ErrPluginRole`), R4 sur un effet de valeur zéro et sur `SessionReads` avec un effet qui n'est pas `EffectRead`. `contracts.New` reste en place. `Effect` est réutilisé, rien ne lui est ajouté | tag vérifié libre avant publication (les tags sont pris par d'autres sessions) |
| H1 | herrscher | générateur du golden et fichier golden (§4) dans `core/host`, produits sur `master` ; extraction de `route.Resolve` dans `core/route` (§2, « Routage »), sans changement de comportement ; mesure du total de nœuds ; aucun `go.mod` modifié | CI : le golden régénéré après extraction a un diff vide |
| H2 | herrscher | bascule de `go.mod` sur C1 ; R4 et la règle de niveau ne s'appliquent qu'aux nœuds de `Tree` : les natives non migrées restent dans le registre actuel avec leurs règles actuelles jusqu'à la PR de leur famille, qui déclare leurs effets, et chaque PR de famille porte sa table d'effets et ses diffs au golden ; `Holder` (`Human`, `Agent`, `Steward`) avec `Levels()` dans `authz`, `HolderOf` (qui remplace `RoleOf`) rend le `Holder` à partir de trois faits de l'hôte (propriétaire déclaré, session invitée, rôle mappé), `ParseRole` à la frontière de la table d'attributions, les helpers de `authz` (`Known`, `Grantable`, `GrantableRoles`, `GrantableToSession`, `MappableRole`, `MappedRole`, `Highest`, `mappableRoles`) qui prennent ou rendent le `Role` parsé, et l'appel de `device_cmd.go:120` qui ne convertit plus de chaîne ; `Known` (`authz.go:610`) disparaît. Le repli silencieux vers `viewer` est celui de `RoleOf` (`core/internal/authz/authz.go:526-529`), et il disparaît avec lui : une chaîne inconnue est une erreur de parse ; `linkDeclaredOwner` sort de l'autorisation (§2, « Les trois voies de `roleOf` ») ; les sites de `Level` listés en §2 migrent ; `Builder.Access` et son niveau restent (§2, « Règle de niveau ») ; l'hôte lit `Tree.Lookup` ; `legacyNode(path)` dans `authz` (pont, supprimé en Hf) ; `authz` lit l'arbre à la place des listes ; les trois intercepteurs de `Registry.Intercept`, qui lisent le nœud (§2, « Routage ») ; contrôle i18n de `core/host` (§3) | golden vert, décisions inchangées sauf `mayWatchEvents` pour le propriétaire déclaré non encore lié (§2, « Les trois voies de `roleOf` ») ; `Describe` dérivé de l'arbre, son diff de texte est déclaré dans le titre de la PR |
| H3 à Hn | herrscher | une PR par famille (ordre ci-dessous) : la famille déclare ses nœuds, son routage et son verrou d'état, retire ses verbes des listes, retire ses `CmdHelp*`, passe son `asJSON` au rendu unique, et passe son parseur par `Registry.parse` ; retire ses verbes de la copie de `route.Resolve` ; la PR `approve` déclare l'effet `Write` et `Announced` faux de `approve ask` ; la PR `env` déclare ceux de `env request` (§2, « Verbes que les sessions lancent aujourd'hui ») ; la PR `org` déclare `Self` sur `org join` et `org leave` ; chaque PR de famille qui porte `RoleRefusal` le déclare | un test interdit qu'un chemin soit à la fois dans une liste et dans l'arbre ; les clés dérivées égalent les clés existantes |
| Hc | herrscher | familles de connecteur (générées par `connector_cmd.go`, `connector_add_cmd.go`, `connector_proposals.go`), avec `terminalConnector` remplacé par le `Run` de chaque famille, et la copie de `route.Resolve` supprimée (§2, « Routage de démarrage ») ; les `Run` de ces familles remplacent `selfTool`, `notASessionArg`, `remove` (`connector_cmd.go:716`) et les tests `path[0] != v.family` (`connector_cmd.go:215`, `:222`, `connector_proposals.go:175`) | après les familles natives |
| Hp | herrscher et dépôts de plugins | passage unique de `CommandSource` (§6) : tag `herrscher-contracts` avec la nouvelle forme seule, tags des plugins, puis herrscher ; migration des plugins ; `Tree.Insert` remplace les contrôles de collision de l'hôte pour les plugins | après les familles ; dans l'ordre de §6 |
| I8 | herrscher | refus au montage des plugins sans accès déclaré, propriétaire compris (R6, §8.1), écrit dans `Tree.Insert` : le plugin est écarté avec un avertissement ; `Undeclared` disparaît | après Hp, parce que `Tree.Insert` ne voit les plugins qu'à partir de Hp (§6) ; une PR à part, car c'est un changement de décision : le golden change, et le titre de la PR le dit |
| Cf | herrscher-contracts | tag qui retire `contracts.New`, `Cmd.ReadOnly`, `Cmd.Access`, `Cmd.UIReach`, le paramètre `level` de `Builder.Access` (qui porte le niveau des natives non migrées jusqu'à ce tag, §2, « Règle de niveau ») et les méthodes du `Builder` remplacées ; `Cmd` lui-même disparaît en Hf avec `cmdOf` | après I8 et Hp : aucune PR de herrscher n'utilise plus ces identifiants après Hc ; `go.mod` de herrscher monte sur ce tag en Hf |
| Hf | herrscher | suppression : `Registry.Run` (`core/cli/registry.go:290`, appelé par `core/host/hub.go:347`, `core/host/hub.go:436` et `core/host/session_pr_end.go:42`), remplacé par `Tree.Lookup` et le `Run` du nœud, et `addVerbs` (`core/host/cli.go:230`), remplacé par `Tree.Insert` ; `switch path[0]` de `refuseWithoutRoles`, remplacé par `RoleRefusal` ; listes d'authz (`viewerVerbs`, `memberVerbs`, `memberConnectionVerbs`, `agentVerbs` d'`authz`, `agentDenies`, `neverForSessions`, `stewardAsks`, `roleMapVerbs`, `mcpWrites`, `sessionLifecycleVerbs`), `definitionOf`, `levelsOf` et `legacyNode` ; `sessionArgs`, `notASessionArgs`, `forwardedLocally`, `daemonOnly`, `stateLockedLocally`, `daemonOwned`, `memoryOpenFamilies` ; `clientFamilies()` (`connector_host.go:235`), `verbOwners.owns` (`ui_cmd.go:318`), `commandVerb` (`deviceaudit.go:66`), `match` et son préfixe de famille (`authz.go:488`, `:492`), `isSessionCreate` (`authz.go:461`), `isSessionLifecycle` (`authz.go:270`), `isUnnamedRefused` (`authz.go:274`), `restartsTheDaemon` (`session_guards.go:39`), `isAdd` et `connectorHost.of` (`connector_host.go:131`, `:96`), et la partie chemin de `answeredApproval` (`authz.go:495`) ; `forwardDaemonOwnedCommands`, `localRunRefusal` et `forwarderFor` (`core/host/operator.go`) ; `MarkContributed` et `Contributed` (remplacés par l'origine du nœud, racine `Plugin`) ; `usageKeys` (`core/cli` et `core/clitext`), `cli.usage.group.*` ; les constantes `CmdHelp*` restantes, `helpKeys()` et les entrées de commande des `keys_*.go` ; `Registry.Commands()` à plat ; `Registry.Dispatch` (`core/cli/registry.go:225`) et `Registry.Resolve` (`:273`), remplacés par `Tree.Lookup` et le `Run` du nœud ; le rendu et l'argv de l'inventaire ci-dessous ; `Registry.Add`, `errDuplicateCommand`, `ContributedClashError` (`core/cli/clash.go`) ; `MarkSecret`, `MarkCredentialURL`, `MarkCommand`, `MarkTool`, et leurs lectures `Secretive`, `Redacted`, `Masks` ; `Overlap`, `overlapping`, `strictPrefix`, `Families`, `Specs`, `accessPointer`, `Resolve`, `match`, `hasPrefix` ; `AccessOf` (`registry.go:504`) et `ReadOnly` (`registry.go:315`) ; `markParams` (`registry.go:102`) ; `argv` (`registry.go:135`) et `redactPositional` (l.164), remplacés par `Shown` ; `SetHelpParams` (`registry.go:184`), `Help`, `helpText` et `localizedParams`, remplacés par `contracts.Spec` et les paramètres du nœud (§3) ; `displaySubject` (`core/host/authz.go:277`) ; le rendu de `ContributedClashError` (`errors.AsType[*cli.ContributedClashError]`, `core/host/host_error_text.go:397`) ; l'échafaudage `cmdOf` ; le texte anglais de `Describe` (§4) ; `cli.Spec`, `commandSpecJSON`, les types `spec` et `param` de `selftools` ; `cli.Data` et `cli.Plain` ; `readWords` ; `connectorPermits` et `isNeverForSessions` ; `freeVerbs`, `verbTakenError`, `addContributedVerbs`, `setAsideConnectorKinds`, `contributionClashError`, `pluginKindReservedError`, `pluginKindClaimedError`, `pluginPathOverlapError`, `pluginMemoryFamilyError`, `addPluginMemoryVerbs`, `splitPluginRefusals`, `isPluginRefusal` et `admitPluginVerbs` ; le typage `errors.AsType` de `core/host/cli.go:489-490` ; les textes d'erreur de plugin qui ne sont plus émis (`core/host/errors.go:256-257` et `:289-290`, à remplacer par le rendu de l'erreur R6) ; les cas de `core/host/messages.go:195-201` qui tiennent pour nuls les types supprimés ; `routeWorktree` et `IsWorktreeFacadeSub` (`core/host/worktree_route.go`) ; `core/route` ; `TestEveryDeclaredKeyHasItsTextInEveryLanguage` (clitext, remplacé par le test de `core/host`) ; `main.go` `runManageCmd` et `runCommand`, pour les verbes routés par nom, ainsi que `terminalConnector` (`connector_cmd.go` à la racine) et `runForwarded` quand plus aucun verbe n'y arrive ; `dispatchAuthorized` (routage par liste, et gardes par nom `hub.go:264-282`) et `isReadOnlyCommand` ; `uiAppVerbs` (`ui_apps.go:393`) ; l'appel à `authz.Writes` de `refuseSessionWritesWithoutInstance` (`core/host/cli.go:425`), remplacé par l'effet du nœud ; `hubBridgeEnv` (lecture des listes) ; seuls `serve`, `bridge`, `plugin-host`, `update` et `install` restent sur `flag` | un test « aucune référence restante » : une recherche sur les noms supprimés doit être vide ; `go.mod` monte sur le tag Cf (§7, ligne Cf) |

Ce que Hf fait de chaque mécanisme de rendu et d'argv (inventaire de `core/cli` et `core/host`, relancé en `rg` sur les deux paquets entiers). « Supprimé » veut dire que le code tombe en Hf ; « déplacé » indique où il vit ensuite ; « gardé » indique pourquoi il reste.

| Mécanisme (où) | Sort | Raison |
|---|---|---|
| `Registry.Dispatch` (`core/cli/registry.go:225`) | supprimé | le routage lit `Tree.Lookup`, puis le `Run` du nœud |
| `Text` (`core/cli/registry.go:238`) | supprimé, fusionné dans `Render` | son repli `fmt.Sprint` tombe ; le texte d'une donnée vient du formateur de sa famille, dans le rendu unique (§5) |
| `Render` (`core/cli/registry.go:256`) | gardé | devient l'unique point de rendu, qui reçoit `Input.JSON` (§5) |
| `Localize` (`core/cli/registry.go:597`) | gardé | traduit l'erreur dans la langue de la session : une seule mécanique d'erreur localisée |
| `Handler` (`core/cli/registry.go:638`) | supprimé | adaptait une fonction qui renvoyait du texte ; les commandes renvoient `DataResult` ou `NoticeResult` (§5) |
| `FlagArg` (`core/cli/registry.go:382`, appelé `core/host/approve_hook.go:128`, `mcp_header.go:111`, `seed.go:89`, `session_handoff.go:336` et `serve.go:376`) | supprimé | l'argv vient du nœud : `argvOf`, déplacé, lit les noms de paramètres de l'arbre |
| `argvOf` (`core/host/operator.go:64`) | déplacé dans `core/cli` | il sert à `core/host` et au démarrage (`serve.go`) ; il prend le nœud et l'`Input` |
| `renderedError` (`core/cli/registry.go:587`, aussi `core/cli/usage.go:59`) | gardé | porte un texte déjà rendu avec son erreur : la seule façon de transporter une erreur localisée |
| `orEnglish` (`core/cli/registry.go:580`) | gardé | repli de langue unique, appelé par `Localize` et `renderNoticeText` |
| `usageFailure` (`core/cli/usage.go:31`) | gardé | construit les erreurs d'usage (§4, h) dans chaque langue |
| `command_redact.go`, `command_redact_header.go` (`RedactCommand`, `redactCommand`) | gardés | moteur de masquage des lignes de commande ; `ShownCommand` et `ShownSecret` le pilotent (§2, « Types ») ; appelé par `core/host/turnloop_approval.go:111` |
| `credentials.go` (`redactCredentials`) | gardé | moteur de masquage des URL d'identification, piloté par `ShownCredentialURL` |
| `partial.go` (`PartialError`, `PartialOutputOf`) | gardé | capacité d'une erreur qui porte une sortie partielle, lue par interface |
| `KeptBranchError` (`core/cli/registry.go:613`) | gardé | capacité d'une erreur qui laisse une branche en place, lue par interface |
| test `notice.Code != contracts.CodeSessionCloseDirty` (`core/cli/registry.go:627`) | supprimé | remplacé par le champ `KeptBranch` de la notice, posé par son émetteur (`core/internal/manager/errors.go:274`) |
| `keptBranchOf` (`core/cli/registry.go:618`) | gardé | lit `KeptBranchError` pour `renderNoticeText` |
| `renderNoticeText` (`core/cli/registry.go:625`) | gardé, sans le test de code | lit la capacité portée par la notice |
| `Data` (`core/cli/registry.go:573`) et `Plain` (`:645`) | supprimés | renvoient des sorties déjà rendues ; le rendu unique (§5) les remplace |
| `usageError.render` et `localizedUsage` (`core/cli/usage.go:50` et `:54`) | gardés | rendu des erreurs d'usage dans chaque langue (§4, h) |

Ce tableau ne couvre pas les textes propres à une famille : les fonctions `renderX` et `xText` de `core/host`, et les méthodes `render` des erreurs de `core/host` (`errors.go`, `errors_hosts.go`, `hosts_alternatives.go`, `session_move.go`, `resolver.go`). Chaque famille les migre dans sa PR, avec le rendu unique (§5). Les erreurs de plugin qui disparaissent avec les collisions de §1, ligne 13 (`pluginKindReservedError`, `pluginKindClaimedError`, `pluginPathOverlapError`, `pluginMemoryFamilyError`) partent avec elles. Deux mécanismes de traduction d'erreur existent côté hôte, `Messages.Localize` (`core/host/messages.go:63`) et `localizeHostError` (`core/host/host_error_text.go:373`), en plus de `Localize` de `core/cli` (`registry.go:597`). Ils se fondent dans `Localize` de `core/cli`, qui reste l'unique mécanisme (un seul mécanisme par sujet), et la PR Hf le déclare.

La CI de Hp ne passe qu'une fois les tags des plugins publiés (§6, étape 2), car `go.mod` les pointe.

Ordre des familles natives (H3 à Hn), du risque le plus bas au plus haut. Les 34 familles de §1 y figurent toutes, avec `setup` et `plugin` (§8.3), et `account`, `condense`, `connect` et `proxy` (§1, « Comptes ») :

1. Basses : `ui`, `health`, `whoami`, `commands`, `usage`, `skill`, `models`, `routes`, `worktree`, `project`, `memory`, `set`, `condense`.
2. Droits forts : `env`, `config`, `settings`, `service`, `setup`, `plugin`, `schedule`, `mcp`, `host`, `person`, `role`, `device`, `vault`, `approve`, `org`, `connection`, `account`, `connect`, `proxy`.
3. En dernier, parce qu'ils portent la plus grande part des verbes d'agent : `session`, `agent`.

Le parseur et le rendu se font dans les mêmes PR de famille, pas à part. La PR `connect` déclare au golden le changement de forme de la CLI (§8.16). La PR `proxy` déclare le remplacement du paramètre `channel` par deux feuilles (§8.17).

## 8. Décisions

Chaque point est tranché. Le golden (§4) fait foi pour le comportement actuel ; ce document fait foi pour la forme cible.

1. Accès des plugins. Le plugin doit déclarer une ressource (`Access`) ; le niveau de chacune de ses feuilles vient de son effet. Jusqu'à la PR I8, l'absence d'accès reste une décision d'autorisation : `Undeclared` refuse le plugin sans accès, sauf au propriétaire (`Owner`) ; `RoleNone` ne décide pas, car `Decide` l'accorde avant (`authz.go:390`). Le refus est une erreur de montage, avec le régime des plugins (R6) : le plugin est écarté avec un avertissement, propriétaire compris. Ce refus n'existe que dans la PR I8, listée en §7, et il est écrit dans `Tree.Insert`. Pour les natives, l'accès reste facultatif (§2, « Règle de niveau »).
2. Défauts des racines : `Native()` et `Plugin()` reproduisent les défauts de §2, qui ont été vérifiés contre `permits` et `definitionOf`. Le golden fait foi.
3. Binaires de démarrage et routage. `serve`, `bridge`, `plugin-host`, `update`, `install` et `tools/` restent sur `flag` (preuves en §5). `setup`, `plugin` et `service` sont des nœuds de l'arbre : ils sont montés comme les autres, et leur routage est la propriété `Daemon` et `StateLocked` du nœud. Le routage à la main de `main.go` (`runManageCmd` et `runCommand`) disparaît pour tout ce qui n'est pas un binaire de démarrage, et son choix est extrait dans `core/route` en H1 avant de disparaître.
4. Effets : `contracts.Effect` tel quel (quatre valeurs). Pas de `Request` ni de type nouveau. `approve ask` et `env request` sont `Write`, car ils changent l'état (§2, « Verbes que les sessions lancent aujourd'hui ») ; « l'opérateur tranche » est un accès de session (`SessionAsks`), pas un effet.
5. `Role` déplacé dans `herrscher-contracts`, en `uint8`, valeur zéro invalide, avec `RoleNone` comme valeur explicite (§2, « RoleNone et Holder »). `Access` y est déjà. Un plugin doit pouvoir déclarer un rôle minimum parmi les quatre rôles humains.
6. Contrôle de l'arbre : un seul test, qui appelle `CheckDeclared` dans `core/host` avec l'union des clés de `clitext` et des clés dérivées de l'arbre (§3). `i18ncheck` reste un autre sujet, inchangé.
7. Les `keys_*.go` (placeholders des textes) restent, sauf leurs entrées de commande, supprimées en Hf (§3). Hors périmètre de #581 : ces clés portent les noms de variables du texte, déclarés aussi pour des textes qui ne sont pas des commandes (`keys_tool.go`, `keys_forge.go`). Les supprimer demande un générateur à partir des locales. C'est un autre chantier, à ouvrir séparément.
8. `RoleNone` : le cas d'un humain sans attribution (`RoleOf`, `core/internal/authz/authz.go:507-530`, quand `HoldsHumanAssignment` est faux) est la règle de `authz.Decide` pour l'état « aucun humain n'a de rôle » et pour les passerelles. C'est une règle du produit et une décision de sécurité assumée. Elle ne se justifie par aucune compatibilité avec une version antérieure.
9. Ordre des familles (§7) : retenu.
10. Groupe et feuille : séparation par les types. `FamilyNode`, `GroupNode` et `LeafNode` ne se mélangent pas. R1 reste un filet au montage (`ErrShape`) pour ce que le type ne voit pas (§2, « Groupe et feuille »).
11. Un détenteur `Agent` ou `Steward` n'est pas jugé par le rôle minimum (R5) : il est jugé par `Sessions` ou `Stewards`. Un humain, y compris la personne derrière une session invitée, est jugé par le rang de son rôle.
12. Routage : trois valeurs (`DaemonNone`, `DaemonIfRunning`, `DaemonRequired`) et un booléen (`StateLocked`), déclarés sur le nœud et hérités. La valeur zéro de `Daemon` est invalide : chaque racine fixe `DaemonNone`, qui est aujourd'hui l'exécution locale d'un verbe hors `daemonOwned`.
13. Rendu des paramètres : `Shown` est un champ du paramètre, pas un marquage par chemin. Sa valeur zéro est `ShownPlain`. Un paramètre partagé entre plusieurs commandes garde le même `Shown` partout ; le golden (§4, g) montre le rendu de chaque chemin qui le porte.
14. `Level` devient un type fermé dans `herrscher-contracts` (C1), avec ses quatre valeurs, `ParseLevel` et `String()`. Son texte ne change pas. `Resource` reste ouvert, car un plugin en nomme (`access.go:3`). Le niveau d'une feuille de `Tree` n'est déclaré nulle part : il dérive de l'effet de la feuille. Une native non migrée garde le niveau de son `Builder.Access` jusqu'à sa famille (§2, « Règle de niveau »).
15. Niveaux : la règle de niveau s'applique à tout holder, sessions comprises (sur `master`, `levelsOf` lit déjà `RoleAgent`, `authz.go:309-321`). Une seule source pour le niveau d'une feuille de `Tree` : `Effect.Level()`, sans déclaration sur une famille ni sur une feuille.
16. `connect` : plus de nom dynamique. La forme devient `connect status`, `connect login <provider>` et `connect logout <provider>`. Le fournisseur est un paramètre de `login` et de `logout`, et `logout` n'est plus un mot reçu après le fournisseur. C'est un changement de forme de la CLI : la PR de la famille `connect` le déclare avec son diff au golden. Il n'y a ni alias de l'ancienne forme, ni période où les deux coexistent : il n'y a pas de production ni d'utilisateur à préserver.
17. `proxy` : deux feuilles, `proxy command` (effet `Admin`) et `proxy events` (effet `Read`), rôle `RoleOperator`, routage local. Le paramètre `channel` (`host.ParseProxyChannel`, `core/host/proxy.go:29`, appelé par `proxy_cmd.go:17`) disparaît. `proxy command` a l'effet `Admin` : son relais (`ProxyCommand`, `core/host/proxy.go:15`) porte une requête quelconque du socket opérateur, pour le principal local de la machine. `Admin` est donc le plafond des effets, car ce verbe relaie toute requête opérateur. `proxy events` a l'effet `Read` : c'est un flux d'événements (`ProxyEvents`, `proxy.go:17`), sans écriture. Le relais d'événements garde la copie de stdin (`core/host/proxy_unix.go:73`, `relayRequests`) et ne la retire pas. Le serveur y lit le curseur de reprise : `catchUp` appelle `readCursor` sur la connexion (`core/host/eventsocket.go:131`), puis `watchInbound` (l.177 à 187) jette le reste de l'entrée. Retirer la copie casserait la reprise après un trou. `proxy events` reste `Read`, car cette entrée ne change rien au service. La PR `proxy` ne change donc que le paramètre `channel`. L'argv distant que construit `DialProxy` (`core/host/proxy_dial.go:41`, `ProxyVerb` suivi du nom du canal) suit la nouvelle forme : c'est le chemin de la feuille, `proxy command` ou `proxy events`. Les octets sont les mêmes, mais ils ne viennent plus d'un paramètre. La PR `proxy` déclare ce changement au golden (c) et dans son titre.
18. Extraction du routage de démarrage : `route.Resolve` dans `core/route` est une fonction pure, sans changement de comportement, écrite en H1. Elle disparaît en Hf avec le routage qu'elle décrit.
19. Ouverture aux plugins : une famille native ferme les verbes de plugin, sauf celles qui déclarent `Plugins` (`memory` et `skill`, `memoryOpenFamilies`). Le refus est un contrôle de `Tree.Insert` (la huitième collision).
20. `legacyNode` et `cmdOf` : échafaudages internes, justifiés en §4 ; ils sont supprimés en Hf. Il ne survit à aucune release, car aucun format public ni aucune donnée ne le traverse.
21. `CommandSource` : un seul passage coordonné (Hp, §6). Aucune version de `herrscher-contracts` ne publie les deux formes, et `master` reste sur v0.84.0 jusqu'à Hp.
22. Portée des applications de personne : la portée se déclare sur le nœud et n'est jamais modifiée. `uiAppVerbs` (`core/host/ui_apps.go:393`) disparaît. Une application n'atteint que les verbes de portée `UIReachAll`, parce que `UIReach.All()` (`ui_reach.go:40`) est le seul test qu'`uiAppVerbs` fait. `UIReach.Allows` (`ui_reach.go:43-58`) a trois cas vrais : pour `UIReachAll`, quel que soit l'appelant ; pour `UIReachPlugins`, si l'appelant figure dans la liste ; pour `UIReachOwn`, si le propriétaire est l'appelant. Il est faux pour `UIReachNone`. Le refus d'une portée `UIReachPlugins` qui nomme une application ne peut pas s'écrire dans `Tree.Insert` : la liste des applications vit dans l'hôte, lue depuis le dossier de la personne (`dirOf`, `ui_apps.go:342` ; `stored`, `ui_apps.go:299`). Le contrôle est donc dans l'hôte, au montage de l'application, et il est ajouté dans la PR Hf qui supprime la mutation. Que l'application existe pour la personne est un état : il reste dans `core/host`.
23. Noms d'API : `Command` est l'interface des nœuds qu'une famille porte (`LeafNode`, `GroupNode`), `Node` celle des nœuds de sommet (`FamilyNode`, `LeafNode`). La marque de ligne de commande du `Builder` s'appelle `CommandLine()`, pour que `Command` ne désigne qu'une interface.
24. Noms de commande : un `Name` ne se construit que par `ParseName`, qui refuse un segment invalide à la construction. Les constructeurs prennent un `Name`, et `Tree.Insert` ne vérifie plus les noms (§2, « Validation des noms »).
25. Session invitée : son détenteur est la personne invitée, `Human(RoleViewer)`, et non la session. R5 ne vise que `Agent` et `Steward` (§2, « Les trois voies de `roleOf` »).
26. Nœuds hors registre : `SessionNever` sur les nœuds qu'aucune session ne lance aujourd'hui (`account`, `condense`, `proxy`, `connect login`, `connect logout`, `setup` sans `check`, `update`, `install`). Les verbes d'hôte déjà lancés par les sessions (`connect status`, `setup check`, `plugin list`, `plugin add`, `plugin rm`) gardent leurs décisions de liste (§2, « Nœuds rattachés hors registre »).

## 9. Ce qui est vérifié et ce qui ne l'est pas

Vérifié, en lisant les fichiers cités (`master` à `d52503250`, `herrscher-contracts` v0.84.0) :

- `herrscher-contracts` v0.84.0 : `command_api.go` (`Cmd`, `Param` sans marque de rendu, `Builder`), `ui_reach.go` (`UIReachNone`, zéro = propriétaire), `result.go`, `access.go` (`Access`, `Level` et ses quatre valeurs, `Resource` ouvert, `known()` à l.34), `connector.go` (`Effect` à `iota + 1`, `OperationSpec`), `registry.go` (`CommandSource`, l.70), `protocol/protocol.go` (`CommandRequest`, `CommandResponse`), `i18n/i18ntest` (`CheckDeclared`). Il n'existe ni `Role`, ni `Definition`, ni `Family`, ni `Command`, ni `Sub`, ni `Spec`, ni `Tree`.
- Registre du démon et routage des verbes sans nœud (§2, « Nœuds rattachés hors registre ») : `hostVerbs` (`host_verbs.go:155-170`), ajouté par `serve.go:135` ; `runManageCmd` et `runCommand` (`main.go:229`, `:249`) ; `agentVerbs` et `agentDenies` (`core/internal/authz/authz.go:236`, `:253`) ; le steward admis par `allowAll` (`authz.go:220`).
- Chemins en chaîne (inventaire 19) : `rg` sur `core/host` et `core/internal/authz` (`path[0]`, `path[1]`, `verb ==`, `Join(path, " ")`, `case`), et le rang de `admitted` (`core/host/authz.go:260-267`, qui ne tient que les écritures).
- Herrscher `master` : `core/internal/authz/authz.go` (listes, `permits` l.421, `Decide` l.389 avec le court-circuit `RoleNone` l.390, `Escalable`, `Writes`, `AgentRuns`, `RoleNone` l.29, `RoleOf` l.507, `RoleNone` renvoyé l.524, `HoldsHumanAssignment` l.533, `Undeclared` l.155, `Request.class` l.147, `connectorPermits` l.448, `Describe` l.616, `levelsOf` l.309, `levelRefused` l.322, `RefusalNoLevel` l.180), `core/host/authz.go` (`authorize` l.192, cas `RoleNone` l.202, `sessionArgs` l.72, `notASessionArgs` l.127, `refuseWithoutRoles` l.447, `refuseUnsafeAnswer` l.468, `mayWatchEvents` l.537, test `RoleNone` l.539), `core/host/operator.go` (quatre listes de routage l.11 à 23, `forwarderFor` l.27, `forwardDaemonOwnedCommands` l.33, `localRunRefusal` l.54), `core/host/connector_cmd.go` (dérivation de la classe, l.237), `core/host/connector_host.go` (`freeVerbs` l.63, `verbTakenError` l.78), `core/host/cli.go` (`addContributedVerbs` l.173-192, `setAsideConnectorKinds` l.194, `newRegistry` l.213, `pluginKindClaimedError` levé l.207), `core/host/contrib.go` (`CollectCommands` l.33, `contributionClashError` l.50), `core/host/errors.go` (`pluginKindClaimedError` l.244, `pluginMemoryFamilyError` l.277, rendus l.256 et l.289), `core/cli/registry.go` (`Add`, `Overlap`, `Mark*`, `Text` l.238, `Render` l.256, `Spec` l.464, `Specs` l.473, `Commands()` l.654), `core/cli/clash.go`, `core/clitext/clitext_test.go` (l.16, 33, 37), `main.go` (`runManageCmd` l.229, `runCommand` l.249 et ses 21 cas, `routeWorktree` l.308, `worktreeRoutesToFacade` l.315, `runForwarded` l.319), `connector_cmd.go` à la racine (`terminalConnector` l.46, `parseConnectorAdd` l.152, `flagPrefix` l.27), `serve.go` (flags avant registre), `core/host/memory_cmd.go` (`memoryOpenFamilies` l.45, `commandSpecJSON` l.353, `commandsVerb` l.322), `core/host/session_guards.go` (`guardSessionCall` l.58, `selfRestarts.admit` l.43, `budgetWithinParent` l.87), `core/host/worktree_route.go:6` (`IsWorktreeFacadeSub`), `core/host/plugin_writes.go` (`EnvPluginWrites` l.14, `resolvePluginWrites` l.41, `verbClasses` l.60, `verbClass` l.72), `proxy_cmd.go` (racine) à la ligne 17, qui appelle `host.ParseProxyChannel` (`core/host/proxy.go:29`), `connect_cmd.go` (`dispatchConnect` l.42, sous-commandes `status` et `logout`, l.21-22).
- Décomptes : `contracts.New` (190 occurrences hors tests, 47 fichiers, dont 45 fichiers et 146 occurrences dans `core/host` ; 87 littéraux, 12 générés, 91 par constante), `flag.NewFlagSet` (16 hors tests, dont 2 dans `tools/`), littéraux de familles (17 et 11 constantes), `viewerVerbs` (48), `agentVerbs` (48 littéraux et `connectionRequest`), `memberVerbs` (9), `memberConnectionVerbs` (4), `neverForSessions` (12 entrées explicites dont 4 littéraux, 8 évaluées), `stewardAsks` (6 littéraux, 14 évalués), `sessionLifecycleVerbs` (3), `roleMapVerbs` (3), entrées communes à `viewerVerbs` et `agentVerbs` (36), `cli.help.cmd.*` (202 en `en.json` et en `fr.json`), `CmdHelp*` (110), `keys_*.go` de production (46), `.Reach(` (8 appels), branches `if … JSON` (57 dans `core/`, 77 dans tout le dépôt hors tests), huit contrôles de collision, `RoleNone` (`authz.go:29`, un seul point de définition).
- Appels de `RoleNone` hors tests : `core/internal/authz/authz.go` (l.29, 156, 221, 317, 390, 456, 524, 594), `core/host/authz.go` (l.202, 465, 539), `core/host/whoami.go:93`, `core/host/deviceaudit.go:145`, `core/host/role_cmd.go:55` (texte de la clé `HostRoleNone`, pas `RoleNone`). Le nom `Unassigned` n'existe nulle part dans le dépôt : c'est un nom que cette conception introduit à la place du cas sans attribution, et il n'est pas retenu (§2, « RoleNone et Holder »).
- Le paquet `clitext` n'importe pas `core/cli`, et `core/cli` importe `clitext` (`core/cli/usage.go:7`, `core/cli/registry.go:18`), donc le contrôle i18n des clés dérivées ne peut pas vivre dans `clitext`.
- Les marques de paramètres : `MarkSecret` (`env set`, `config set`, `settings set`, `agent create`, `mcp add`), `MarkCredentialURL` (`session create`, `clone`), `MarkCommand` (`agent create`, `session create`, `session switch`, `session shell`, `approve ask`), posées par `core/host/cli.go:215-225`.
- Le rattachement de `account`, `condense`, `connect` et `proxy` (§1, « Comptes ») : `account` a quatre sous-verbes (`list`, `add`, `remove`, `default`, `account_cmd.go:35-49`) ; `connect` a `status` et la connexion par fournisseur suivie de `logout` (`connect_cmd.go:42-68`) ; `condense` écrit des fichiers condensés (`core/host/condense.go`, `RunCondense` l.30) ; `proxy` relaie le démon distant (`proxy_cmd.go:12`).
- Le type `pluginMemoryFamilyError` est levé par `core/host/memory_cmd.go:37` ; le type `pluginKindClaimedError` par `core/host/cli.go:207`.
- Les trois voies de `roleOf` : `core/host/owner_link.go` (`roleOf` l.33 à 45, `mappedRole` l.47, `actsAsDeclaredOwner` l.57, `linkDeclaredOwner` l.12) ; `IsGuestSession` dans `core/internal/state/people.go:95` ; `Highest` dans `core/internal/authz/authz.go:576` ; `linkDeclaredOwner` appelé à `core/host/authz.go:194`, après `principalOf` l.193.
- Le relais d'événements : `core/host/proxy_unix.go:70` à 86, `core/host/eventsocket.go` (`catchUp` l.130, `readCursor` l.154, `watchInbound` l.177 à 188).
- L'exception de `Writes` (`core/internal/authz/authz.go:649`), `refuseSessionWritesWithoutInstance` (`core/host/cli.go:411-412` et `:425`), `admitted` (`core/host/authz.go:260-267`).
- Le masquage et les rendus de l'inventaire de Hf : `core/cli/command_redact.go`, `command_redact_header.go`, `credentials.go`, `partial.go`, `core/internal/redact`, `core/host/turnloop_approval.go:111`, `core/cli/registry.go` (l.225, 238, 256, 382, 580, 587, 597, 612, 625, 627, 638), `core/cli/usage.go` (l.31, 59), `core/host/operator.go:64`.
- `Known` (`authz.go:610`) ne retourne qu'un booléen ; le repli silencieux vers `viewer` est dans `RoleOf` (`core/internal/authz/authz.go:526-529`).
- Les 36 verbes communs à `viewerVerbs` et à `agentVerbs` d'`authz` : vérifiés un à un sur les listes de `core/internal/authz/authz.go` (l.236 à 251 et l.283 à 298).

Non vérifié :

- Le total exact de commandes au runtime : à mesurer en H1.
- Les clés dérivées de toutes les familles : contrôlées par le test de catalogue, pas encore exécuté sur les clés dérivées.
- Le comportement des plugins externes : leurs dépôts sont séparés et n'ont pas été lus.
- Le total de 34 familles natives : la liste des 28 est comptée, `account`, `condense`, `connect` et `proxy` sont rattachés, mais le décompte n'a pas été exécuté sur le registre.
- Les sessions et stewards de `setup`, `plugin` et `service` au golden : ils n'ont pas de décision dans les listes aujourd'hui ; la PR de famille déclarera le diff (§7, règle de diff).
- Le nombre exact de feuilles exécutables (et donc de clés `cli.help.cmd.*` après suppression des groupes) : à mesurer en H2.
- Les effets des feuilles natives qui n'en ont pas encore déclaré, et le diff complet du golden : chaque PR de famille (H3 à Hn) produit la table d'effets de sa famille et le diff de son golden, sur le fichier golden lui-même.
- Le texte exact des erreurs d'usage après le parseur unique (§4, h) : à comparer ligne à ligne en H2 et dans chaque PR de famille.
