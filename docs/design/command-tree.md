# Arbre de commandes : conception

Conception de l'issue #581. Le document fixe les décisions de conception. Il ne contient pas de code de production.

Référence : `master` à `d52503250`. Contrats : `herrscher-contracts` v0.84.0, la version que herrscher consomme (`go.mod`), vérifiée sur un clone frais du tag.

## 0. Ce que la base contient

`herrscher-contracts` v0.84.0 :

- `Cmd` (`command_api.go`) : `Path`, `Params`, `Help` (clé de catalogue), `Run`, `ReadOnly`, `Access`, `UIReach`. `Cmd` porte donc déjà l'accès et la portée, pas seulement le chemin et le handler.
- `Param` (`Name`, `Help`, `Required`, `ValueRequired`), `Input` (avec `JSON bool`), `Result` (une notice ou des données, `result.go`), et `Builder` (`New`, `Help`, `Param`, `ValueParam`, `Access`, `Reads`, `Reach`, `Do`).
- `Resource` et `Level` (`access.go`) : deux chaînes. `Access` est la paire des deux. `ResourceConnection`, `ResourceFolder`, et quatre niveaux `LevelRead`, `LevelWrite`, `LevelSend`, `LevelAdmin`.
- `UIReach` (`ui_reach.go`) : quatre modes, dont la valeur zéro (le plugin propriétaire seul).
- `Effect` (`connector.go:17`) : `EffectRead`, `EffectWrite`, `EffectSend`, `EffectAdmin`, avec `Level()`. `OperationSpec` (`connector.go:87`) porte son `Effect`.
- `CommandSource` (`registry.go:70`) : `Commands() []Cmd`.

Il n'existe ni `Role`, ni `Definition`, ni `Family`, ni `Command`, ni `Sub`, ni `Spec`, ni `Tree`. Le contrat est donc à créer, pas à étendre.

Le fil de commande (`protocol/protocol.go`) porte `CommandRequest` (`Argv`, `Token`, `Lang`) et `CommandResponse` (`Protocol`, `Ok`, `Err`, `Code`, `Notice`, `Output`). La spec n'y figure pas : elle n'est exposée qu'à l'interface (`ui contributions`, `ui catalog`).

Les commandes contribuées par les plugins sont collectées en process par `core/host/contrib.go:33` (`CollectCommands`), qui impose le préfixe `Kind`. Le plugin ne choisit donc pas sa famille.

## 1. Inventaire

Les décomptes viennent de `rg` sur `master`. Ils n'ont pas été mesurés à l'exécution du registre.

| # | Où | Ce qui est écrit | Copie de quoi |
|---|---|---|---|
| 1 | `contracts.New` : 190 occurrences hors tests, dans 47 fichiers (45 dans `core/host`) | chemin, texte, paramètres, handler | déclaration à remplacer par l'arbre |
| 2 | `core/clitext/keys_help.go` : constantes `CmdHelp*` et `helpKeys()` (l.307), entrées `: nil` | clé d'aide de chaque commande | clé dérivable du chemin |
| 3 | `core/clitext/keys_*.go` : 46 fichiers de production (49 avec les tests) | placeholders de chaque texte (`map[Key][]string`) | hors périmètre (§8.7) |
| 4 | `core/clitext/locales/en.json` et `fr.json` : 202 clés `cli.help.cmd.*` chacun | textes | une entrée par nœud, vérifiée par le contrôle de catalogue (§3) |
| 5 | `core/internal/authz/authz.go` : `viewerVerbs` (l.283, 48 entrées), `memberVerbs` (l.301, 9), `memberConnectionVerbs` (l.305, 4), `agentVerbs` (l.236, 49 entrées : 48 littéraux et `connectionRequest`), `agentDenies` (l.253), `neverForSessions` (l.326, 12 entrées dont 4 littéraux, plus les 8 motifs de `mcpWrites` et `mcpHeader`), `stewardAsks` (l.345, 6 littéraux plus `sessionCreate` et `mcpWrites`, soit 14), `roleMapVerbs` (l.232), `sessionLifecycleVerbs` (l.266) | droits par rôle, écrits en chaînes | le droit d'une commande vit hors de sa déclaration |
| 6 | `authz.go` : `definitionOf` (l.207, allow, deny, exempt par rôle), `readWords` (l.639) utilisé par `Writes` (l.647) | lecture ou écriture devinée sur le dernier mot du verbe | `Cmd.ReadOnly` existe déjà : deux sources pour le même fait |
| 7 | `core/cli/registry.go` : `MarkSecret` (l.77), `MarkCredentialURL` (l.83), `MarkCommand` (l.89), `MarkTool` (l.95), `Families` (l.213), `Overlap` (l.56) ; `core/host/cli.go:215-225` (`newRegistry`) | paramètres secrets, paramètres-commande, outil d'agent, familles réservées | faits par paramètre rangés à part, indexés par chemin |
| 8 | `core/cli/usage.go` (`usageKeys`, l.15), `core/clitext/keys_usage.go` (`usageKeys`, l.62) et `cli.usage.group.*` (l.5 à 13) | regroupement de l'aide | à dériver de la famille |
| 9 | `herrscher-contracts/ui_reach.go` (`UIReach`) : 8 appels `.Reach(` hors tests (les 11 occurrences de `UIReach` incluent les déclarations) ; `core/host/ui_apps.go:398` modifie la portée à l'exécution | portée pour les interfaces de plugin (#471) | propriété du nœud, héritée |
| 10 | `cli.Spec` (`core/cli/registry.go:464`), `commandSpecJSON` (`core/host/memory_cmd.go:353`), `spec` (l.103) et `param` (l.96) de `core/selftools/catalog.go` | la même spec de commande, trois fois | un seul type dans contracts (§6) |
| 11 | branches JSON : 57 lignes `if` … `JSON` hors tests (`git grep -nE '\bif\b.*JSON' -- 'core/*.go'`) | choix du format par chaque commande | un résultat typé et un seul rendu (§5) |
| 12 | parseurs : `Registry.parse` (`core/cli/registry.go:407`), 16 `flag.NewFlagSet` (dont 2 dans `tools/`), et des boucles maison (§5) | plusieurs parseurs | un seul parseur des verbes, avec les exceptions de §5 |
| 13 | collisions de montage, sept contrôles : `contributionClashError` (`core/host/contrib.go:50`, deux chemins égaux chez un même plugin) ; `errDuplicateCommand` (`core/cli/registry.go:200`, dans `Registry.Add`) ; `ContributedClashError` (`core/cli/registry.go:205`, type dans `core/cli/clash.go`, chevauchement d'une commande contribuée) ; `pluginKindReservedError` et `pluginPathOverlapError` (`addContributedVerbs`, `core/host/cli.go:173-183`) ; `pluginKindClaimedError` (`setAsideConnectorKinds`, `core/host/cli.go:194`, levé l.207 ; type `core/host/errors.go:244`) ; `verbTakenError` (`freeVerbs`, `core/host/connector_host.go:63-82`) | sept façons de dire qu'un chemin est pris | un seul `contracts.Tree.Insert` (§6) |
| 14 | `Registry.Commands()` (`registry.go:654`), lu à plat par `core/host/ui_cmd.go:55,62` | liste à plat des commandes | parcours de l'arbre |
| 15 | routage hors registre, par nom : `runManageCmd` (`main.go:229`, quatre verbes : `setup`, `plugin`, `update`, `install`) ; `runCommand` (`main.go:249`, `switch` de vingt et un cas : `bridge`, `serve`, `plugin-host` et dix-huit verbes dont `session`, `agent`, `host`, `approve`, `role`, `memory`, `service`, `vault`, `mcp`, `connect`, `proxy`, `condense`, `health`, `usage`, `whoami`, `worktree`, `account`, `models`), qui appelle aussi `terminalConnector` (`connector_cmd.go` à la racine, l.46, dispatch par nom des connecteurs, `main.go:294`) ; `runForwarded` (`main.go:319`) transmet au démon les verbes inconnus ; `core/host/operator.go` : `forwardedLocally` (l.11), `daemonOnly` (l.15), `stateLockedLocally` (l.19), `daemonOwned` (l.23), et le mécanisme qui les applique, `forwardDaemonOwnedCommands`, `localRunRefusal` et `forwarderFor` (l.27 à 62) | où s'exécute chaque verbe (local, démon, verrou d'état) | propriété déclarée du nœud, héritée (§2) |
| 16 | `core/host/authz.go` : `sessionArgs` (l.72), `notASessionArgs` (l.127) ; `core/host/memory_cmd.go` : `memoryOpenFamilies` (l.45) | quels verbes une session reçoit, quel paramètre nomme la session, et lesquels sont ouverts aux plugins | propriété du nœud |

Comptes :

- Commandes natives : 190 déclarations littérales, plus les commandes générées (`core/host/connector_cmd.go` et `core/host/connector_add_cmd.go` par connecteur, `ModelsCommands` à `core/host/models_cmd.go:126`). Le total exact est `len(Registry.Commands())` après démarrage. La PR H1 (§7) l'affiche.
- Familles natives : 34. Les 28 littéraux et constantes de la liste suivante : `agent`, `commands`, `connection`, `device`, `health`, `host`, `memory`, `models`, `person`, `project`, `role`, `routes`, `service`, `session`, `set`, `skill`, `whoami` (17 littéraux) ; `approve`, `config`, `env`, `mcp`, `org`, `schedule`, `settings`, `ui`, `usage`, `vault`, `worktree` (11 constantes). S'y ajoutent `setup` et `plugin` (§8.3), et les quatre verbes de `runCommand` absents de cette liste : `account`, `condense`, `connect` et `proxy`, rattachés comme suit. `account` est une famille native : `list` en lecture, `add`, `remove` et `default` en écriture, rôle `Operator`, routage local. `condense` est une famille feuille : effet `Write`, rôle `Operator`, routage local. `connect` est un groupe : sa feuille `status` (rôle `Viewer`, sessions `SessionAll`, effet `Read`), et une feuille à paramètre pour le fournisseur (rôle `Operator`, effet `Write`), où `logout` reste un mot que la feuille reçoit après le fournisseur, sans être une sous-commande. `proxy` est une famille feuille à paramètre `channel` (rôle `Operator`, routage local, effet `Write`). Plus les familles de connecteur, générées par connecteur.
- Commandes contribuées : elles vivent dans les dépôts des plugins. Leur nombre ne se mesure pas dans ce dépôt.

Exemple qui montre le problème : `ui prefs get` est un verbe de lecture (`viewerVerbs`), mais une session ne le lance jamais (`neverForSessions`, motif `ui prefs *`). Sa lecture ne dit donc rien de son accès aux sessions. Ces deux faits sont déclarés sur le nœud, pas déduits.

## 2. Types, effets, accès, routage et règles

### Types

Les types fermés vont dans `herrscher-contracts`, sous forme de types entiers dont la valeur zéro est invalide.

```go
type Role uint8
type SessionAccess uint8
type Daemon uint8
type Shown uint8
```

- `Role` : `Owner`, `Operator`, `Member`, `Viewer`. Il remplace `authz.Role`, qui est aujourd'hui une chaîne. La chaîne reste au bord : la table de rôles lue par `RoleOf` est parsée une fois en `Role` (`Grantable`, `MappableRole`). `Role` n'a pas de valeur « aucun » (§2, « Aucun rôle »).
- `SessionAccess` : `SessionAll` (la session lance le verbe, lecture ou écriture), `SessionReads` (elle ne lance que les lectures), `SessionAsks` (elle le remet à l'opérateur), `SessionNever` (refusé, même avec accord).
- `Daemon` : `DaemonNone` (le verbe s'exécute dans le processus appelant), `DaemonIfRunning` (il est transmis au démon quand le démon tourne, sinon il s'exécute localement), `DaemonRequired` (il est transmis au démon, et refusé sans lui). Il reproduit `daemonOwned` (`DaemonIfRunning`) et `daemonOnly` (`DaemonRequired`) de `core/host/operator.go`.
- Le verrou d'état (`stateLockedLocally`, aujourd'hui `session gateways`) est un booléen `StateLocked` du nœud : le verbe est refusé quand le verrou d'état est tenu par un autre processus.
- `Shown` : ce que le rendu montre d'un paramètre. Ses valeurs sont `ShownPlain`, `ShownSecret` (la valeur n'apparaît jamais), `ShownCredentialURL` (l'URL sans son utilisateur ni son mot de passe) et `ShownCommand` (la ligne de commande, formes secrètes masquées). `Param` porte un champ `Shown`. Le Builder pose `ShownPlain` ; `Secret()`, `CredentialURL()` et `Command()` le remplacent sur le dernier paramètre déclaré. Les faits de `MarkSecret`, `MarkCredentialURL` et `MarkCommand` vivent donc sur le paramètre, plus indexés par chemin.
- `Holder` (§2, « Aucun rôle ») : la somme fermée que reçoivent les fonctions d'autorisation de `authz`. Il est construit dans `core/internal/authz` à H2.
- `RoleAgent` et `RoleSteward` ne sont pas des rôles de nœud : ce sont deux façons, pour une session, d'être traitée. Le nœud les décrit par `SessionAccess`, et l'accès du steward est un second champ (`Stewards`), pas un rôle à part.
- `Effect` : on réutilise `contracts.Effect` (`connector.go:17`), qui a quatre valeurs : `EffectRead`, `EffectWrite`, `EffectSend`, `EffectAdmin`. Pas de second type. « La session demande à l'opérateur » n'est pas un effet, c'est un accès de session (`SessionAsks`).
- `Access`, `Resource` et `Level` restent tels quels. Ils sont déjà dans contracts (`access.go`). `Resource` et `Level` restent des chaînes : aucun changement de type.

**Passage de l'effet à la classe de connecteur.** La classe (`ConnectorClass`, qui reste un type de décision dans `authz`) se calcule déjà à partir de l'effet (`connectorVerbs.class`, `core/host/connector_cmd.go:237-262`) :

| `Effect` ou verbe de l'hôte | Classe | Remarque |
|---|---|---|
| `EffectRead` | `ConnectorRead` | |
| `EffectWrite` | `ConnectorAsk` | une écriture passe à l'opérateur pour une session |
| `EffectSend` | `ConnectorSend` | |
| `EffectAdmin` | `ConnectorOperatorOnly` | |
| hôte : `list`, `log` | `ConnectorRead` | verbes de l'hôte, pas d'effet déclaré |
| hôte : `add`, `remove` | `ConnectorAsk` | idem |
| hôte : `propose` | `ConnectorPropose` | idem |
| autres verbes de l'hôte | `ConnectorOperatorOnly` | idem |
| verbe d'aucun connecteur | `NotConnector` | pas de classe : le nœud porte son rôle et ses sessions (§2, « Règles ») |

La classe `ConnectorPropose` ne vient d'aucun effet : c'est le verbe `propose` de l'hôte. Le tableau de l'arbre la dérive de l'effet, sans liste de noms.

### Les trois niveaux

Un type de base, `Definition`, porte les propriétés. Trois types de nœud l'enveloppent, et chacun n'expose que les méthodes de son niveau. La profondeur de trois est donc imposée par le type : `Sub` n'a pas de méthode `Subcommands`.

```go
type FamilyNode struct{ def Definition; name string; commands []CommandNode; run func(context.Context, Input) (Result, error); effect Effect }
type CommandNode struct{ def Definition; name string; subs []SubNode; run func(context.Context, Input) (Result, error); effect Effect }
type SubNode struct{ def Definition; name string; run func(context.Context, Input) (Result, error); effect Effect }

func Family(name string) FamilyNode
func Command(name string) CommandNode
func Sub(name string) SubNode
```

Les champs `commands`, `subs` d'un côté, `run` et `effect` de l'autre, ne se renseignent pas ensemble : R1 l'impose (voir « Groupe et feuille »).

Noms retenus. Ce sont ceux de l'issue (`Family`, `Command`, `Sub`), sauf deux : la méthode `Agents` de l'issue s'appelle `Sessions`, et `Stewards` s'y ajoute. Raison : une session steward n'est pas un agent (`RoleSteward` est un rôle accordé par l'opérateur, `GrantableToSession`). La méthode `Reads()` disparaît : l'effet est `Effect(contracts.EffectRead)`, un seul moyen de le dire. Les méthodes d'un nœud sont `Role`, `Sessions`, `Stewards`, `Daemon`, `StateLocked`, `Reach`, `Tool`, `Access`, `Effect` et `Run` (feuille seule, famille feuille comprise), plus `Help`, `Param` et `ValueParam` du `Builder` actuel.

Validation des noms. `Family(name)`, `Command(name)` et `Sub(name)` ne renvoient pas d'erreur, et ne valident pas au moment de leur appel. Un nom est un segment : non vide, minuscule, sans espace ni `*`. Un nom invalide est une erreur de montage, rendue par `Tree.Insert` (R6), au montage et non à la construction.

Pas de variable de paquet. Les familles sont produites par des fonctions appelées depuis la racine de composition (`core/host/cli.go`), jamais déclarées en variable de paquet. Les racines (§2, « Racines ») sont des fonctions pour la même raison.

Arbre. `contracts.Tree` est l'ensemble des familles montées, natives et contribuées. `Tree.Insert(family FamilyNode) error` est l'unique point d'entrée du montage : il applique R1 à R6 et les sept contrôles de collision de §1, ligne 13, et renvoie une erreur de montage typée. `Tree` est créé dans `herrscher-contracts` par C1, avec `Insert` et ses tests ; `core/cli` le lit à partir de H2.

### Groupe et feuille

R1 demande qu'un nœud soit un groupe (sous-commandes) ou une feuille (`Run` et `Effect`), famille comprise. Une famille peut donc être une feuille : c'est le cas des verbes de premier niveau sans sous-commande, `whoami`, `commands`, `health`, `routes` et `usage` (lecture, rôle `Viewer`), et de `condense` et `proxy` (§1, « Comptes »). `FamilyNode` porte alors `run` et `effect`, et pas de `commands`, et inversement pour un groupe. Un nœud ne porte jamais les deux à la fois.

Les types ne suffisent pas à le garantir : `Family`, `Command` et `Sub` doivent pouvoir être l'un ou l'autre, et Go n'a pas d'union fermée. Séparer les types (`Group` sans `Run`, `Leaf` avec `Run` et `Effect`) obligerait `Family` à accepter une somme de deux types, ce que Go ne fait pas proprement. R1 est donc une erreur de montage (R6) : un nœud qui a à la fois des sous-commandes et un `run`, ou aucun des deux, fait échouer le montage. Un `effect` nul est aussi une erreur de montage, car la valeur zéro reste représentable.

### Règles

| Propriété | Hérite | Défaut | Déclarée par |
|---|---|---|---|
| Rôle minimum | oui, surchargeable à tout niveau | aucun : une commande sans rôle effectif ne se monte pas | famille (obligatoire pour les natives) |
| Accès des sessions (`Sessions`) | oui | racine native `SessionAsks` ; racine plugin `SessionAll` | famille ou nœud |
| Accès du steward (`Stewards`) | oui | racine native `SessionAll` ; racine plugin `SessionAll` | famille ou nœud |
| Effet (`Effect`) | non | aucun | chaque feuille, famille feuille comprise (obligatoire) |
| Handler (`Run`) | non | aucun | feuille seule |
| Accès (ressource, niveau) | oui, en bloc | absent : facultatif pour une native (§2, « Règle de niveau ») ; obligatoire pour un plugin à partir de I8 (§8.1) | famille ou nœud |
| Portée (`Reach`) | oui | le plugin propriétaire seul (valeur zéro de `UIReach`) | famille ou nœud |
| Outil d'agent (`Tool`) | oui | faux | famille ou nœud |
| Routage (`Daemon`) | oui | `DaemonNone` ; une famille de `daemonOwned` déclare `DaemonIfRunning` ; `session seed` déclare `DaemonNone` | famille ou nœud |
| Verrou d'état (`StateLocked`) | oui | faux | famille ou nœud |
| Paramètres | non | aucun | chaque commande, avec des valeurs `Param` partagées |

R1. Un nœud est soit un groupe (sous-commandes), soit une feuille (`Run` et `Effect`), famille comprise. Un groupe sans `Run` reste valide. Une feuille sans `Run` ou sans `Effect` est refusée au montage, et un nœud qui a des sous-commandes et un `Run` aussi.

R2. Une commande dont le rôle effectif est absent est refusée au montage (`ErrNoRole`). Le rôle effectif est celui du nœud, puis de sa famille, puis de la racine. Une famille native doit déclarer son rôle. Le rôle minimum est un rang : `Owner` au-dessus d'`Operator`, au-dessus de `Member`, au-dessus de `Viewer`. Un humain atteint un nœud si son rôle est égal ou supérieur au rôle minimum du nœud. Un verbe présent dans plusieurs listes de l'état actuel (36 verbes sont à la fois dans `viewerVerbs` et `agentVerbs`) n'a qu'un nœud, donc un seul rôle minimum : le plus bas de ceux que ces listes lui donnent.

R3. Un enfant redéfinit ce qu'il veut dans les deux sens. Exemple de l'issue : `ui prefs set` passe en `Member` sous une famille `Viewer`.

R4. L'effet ne s'hérite pas. Une famille n'en a pas, donc `ui` ne peut pas dire « tout ce qui est dessous est une lecture ».

R5. Les accès des sessions se résolvent par le nœud, puis son parent, puis la racine. Une session n'est pas jugée par le rôle minimum : elle est jugée par son accès (`Sessions` ou `Stewards`), §4.

R6. Une erreur de construction est une erreur de montage, jamais un `panic`. Le montage renvoie l'erreur, et le test de chaque arbre échoue en CI. L'absence d'accès d'un plugin n'est pas une erreur de construction avant la PR I8 : c'est une décision d'autorisation (§8.1).

### Racines

Les défauts vivent sur deux racines, produites par les fonctions `contracts.Native()` et `contracts.Plugin()`. Ce ne sont pas des variables de paquet : une variable partagée se modifie à l'exécution, une fonction produit une valeur neuve. Aucune logique de montage ne porte de défaut en dur.

- `Native()` : pas de rôle par défaut (R2), accès des sessions `SessionAsks`, accès du steward `SessionAll`, routage `DaemonNone`, verrou libre. Une session ne lance que ce qui est déclaré, et l'opérateur tranche le reste.
- `Plugin()` : rôle `Operator`, accès des sessions `SessionAll`, accès du steward `SessionAll`, routage `DaemonNone`. Ce sont les valeurs qu'impose aujourd'hui `permits` : `contributed && def.plugins` vaut vrai pour `Owner`, `Operator`, `Agent` et `Steward`, et faux pour `Member` et `Viewer`. Le golden (§4) doit le confirmer. Le plugin ne choisit pas son routage : sa racine le fixe.
- L'accès obligatoire d'un plugin ne fait pas partie de la racine. Jusqu'à la PR I8, un plugin sans accès se monte, et `Undeclared` le refuse à l'exécution (§8.1).

### Aucun rôle (`Holder`)

Une installation sans attribution humaine n'a pas de rôle à appliquer. `Role` n'a donc pas de valeur « aucun » : sa valeur zéro est invalide. Les fonctions d'autorisation de `authz` (`Decide`, `Describe`, `Undeclared`, `Escalable`) reçoivent un `Holder`, somme fermée à quatre cas : un `Role` humain (les quatre de contracts), `SessionAgent`, `SessionSteward`, et `Unassigned`. `RoleOf` ne reçoit pas de `Holder` : elle établit le rôle d'un principal à partir de la table d'attributions, et en est la source. La somme est scellée : seul `authz` la construit et la consomme, par une interface à méthode non exportée.

`Unassigned` est le cas qu'écrit aujourd'hui `RoleNone` (`core/internal/authz/authz.go:24`, valeur `""`). `RoleOf` (`authz.go:507`) le renvoie pour un principal humain, c'est-à-dire ni le socket local, ni une session, ni un appareil, quand la table ne donne aucune attribution à un humain (`HoldsHumanAssignment`, `authz.go:533`, faux). C'est l'état d'une installation où personne n'a de rôle, et celui des passerelles. C'est une règle du produit et une décision de sécurité assumée : herrscher ne fixe aucun droit à un appelant sans rôle, et la passerelle applique ses propres règles. `Decide` accorde alors la demande sans regarder le verbe.

Usages hôte de `Unassigned` :

- `authorize` (`core/host/authz.go:202`) : il refuse les verbes `device`, `role`, `person` et `connection` à un appelant qui n'est pas le socket local (`refuseWithoutRoles`, l.447), et réduit la décision aux réponses aux approbations (`refuseUnsafeAnswer`, l.468, appelé avec `Unassigned` par `refuseWithoutRoles`, l.465).
- `mayWatchEvents` (`core/host/authz.go:539`) : il renvoie faux.
- `whoami` (`core/host/whoami.go:93`) : il affiche « none ».
- `deviceaudit` (`core/host/deviceaudit.go:145`) : il traite ce cas à part.
- `role_cmd.go:55` n'utilise que le texte du cas.

### Règle de niveau

La règle de niveau est une seconde vérification, à l'exécution, après le rôle minimum : un humain doit atteindre à la fois le rôle minimum du nœud et le niveau de l'accès effectif de la feuille. Elle reproduit `levelRefused` (`core/internal/authz/authz.go:322`). Un accès se déclare sur un nœud, famille ou feuille, et se hérite en bloc comme les autres propriétés : l'accès effectif d'une feuille est celui du nœud le plus proche qui le déclare. Le montage ne vérifie pas sa cohérence avec le rôle minimum. Une feuille native sans accès n'a pas de niveau à vérifier.

L'ensemble des niveaux de chaque holder est `Role.Levels()` (C1). Il remplace `levelsOf` :

- `Owner`, `Operator`, `SessionSteward` : les quatre niveaux ;
- `Member`, `SessionAgent` : `LevelRead`, `LevelWrite`, `LevelSend` ;
- `Viewer` : `LevelRead`.

Un refus de niveau est `RefusalNoLevel`. Il ne s'applique pas aux plugins (`Contributed`) : la racine `Plugin()` donne déjà le rôle minimum `Operator`, et le niveau `LevelAdmin` d'un plugin donne la classe `ConnectorOperatorOnly` (`Request.class`, `core/internal/authz/authz.go:147`), que seuls `Owner` et `Operator` exécutent.

Les natives déclarent aujourd'hui un `Access` sur quelques feuilles : `session create` (`core/internal/manager/commands.go:15`, `LevelWrite`), `session send` (`core/host/session_cmd.go:130`, `LevelSend`), `session issue comment` (`core/host/session_issue_cmd.go:79`, `LevelSend`), `session pr reply` (`core/host/session_pr_cmd.go:173`, `LevelSend`). Le déclarer reste facultatif.

### Verbes que les sessions lancent aujourd'hui

Ces verbes sont dans `agentVerbs` (`core/internal/authz/authz.go:236`) ou dans `sessionLifecycleVerbs` (`authz.go:266`) : une session les lance sans demander. La table reproduit cette décision, avec le routage de chaque nœud.

| Nœud | Rôle minimum | Sessions | Steward | Effet | Routage | Pourquoi |
|---|---|---|---|---|---|---|
| `approve ask` | `Member` | `SessionAll` | `SessionAll` | `Read` | `DaemonRequired` (`daemonOnly`, sous `approve`) | `Writes` renvoie faux (l.647) ; l'opérateur répond ensuite |
| `env request` | `Member` | `SessionAll` | `SessionAll` | `Read` | `DaemonNone` (hors `daemonOwned`) | idem ; non listé dans `stewardAsks` |
| `connection request` | `Member` | `SessionAll` | `SessionNever` | `Write` | `DaemonNone` (hors `daemonOwned`) | agent exempté de `agentDenies` ; steward refusé, car `neverForSessions` porte `connection *` sans exemption |
| `session close` | `Operator` | `SessionAll` | `SessionAll` | `Write` | `DaemonIfRunning` (sous `session`, `daemonOwned`) | `sessionLifecycleVerbs` : l'agent et le steward les lancent, `Member` et `Viewer` non ; `Operator` les lance par `allowAll` |
| `session archive` | `Operator` | `SessionAll` | `SessionAll` | `Write` | `DaemonIfRunning` (sous `session`, `daemonOwned`) | idem |
| `session interrupt` | `Operator` | `SessionAll` | `SessionAll` | `Write` | `DaemonIfRunning` (sous `session`, `daemonOwned`) | idem |

`approve ask` et `env request` ne sont pas des effets distincts : ils ne changent rien eux-mêmes, donc `Read`. Le caractère « demande » est porté par l'opérateur qui répond, pas par l'effet.

### Connecteurs

Une opération de connecteur ne déclare pas de rôle. Elle déclare un `Effect` (`OperationSpec`). Le montage en dérive le nœud par une seule table (§2, « Types », passage de l'effet à la classe), qui remplace `connectorPermits` et `isNeverForSessions`.

| Classe (`ConnectorClass`) | Rôle | Sessions | Steward | Vérification dans `authz.go` |
|---|---|---|---|---|
| `NotConnector` | n'est pas une classe de connecteur : le nœud porte son propre rôle et ses sessions | selon le nœud | selon le nœud | `Request.Connector` vaut `NotConnector` : la règle s'applique au nœud seul |
| Read | `Viewer` | `SessionReads` | `SessionAll` | `connectorPermits` : Owner, Operator, Viewer, Member, Agent, Steward |
| Propose | `Operator` | `SessionAll` | `SessionAll` | `connectorPermits` : Agent et Steward seuls, en plus de Owner et Operator |
| Send | `Operator` | `SessionAll` | `SessionAll` | idem |
| Ask | `Operator` | `SessionAsks` | `SessionAsks` | refusé pour Agent et Steward, escaladé par `Escalable` |
| OperatorOnly | `Operator` | `SessionNever` | `SessionNever` | `isNeverForSessions` vaut vrai pour cette classe |

`connectorPermits` autorise aussi `Owner` et `Operator` pour toute classe, ce que la table traduit par le rôle minimum `Operator` et le droit de l'opérateur.

Règle reproduite : `Request.class()` (`authz.go:147`) classe comme `OperatorOnly` toute commande contribuée au niveau `administrer`. Le montage d'un plugin dérive donc `Operator` et `SessionNever` de son accès `administrer`, une seule fois.

### Routage

Le routage est une propriété du nœud (`Daemon`, `StateLocked`). Un seul intercepteur, posé par `core/host` dans `newRegistry` (`core/host/cli.go`, l.213) à partir de l'arbre, le lit pour chaque verbe. Il remplace `forwardDaemonOwnedCommands`, `localRunRefusal` et `forwarderFor` (`core/host/operator.go`, l.27 à 62), qui sont supprimés en Hf. Il est créé en H2 : à ce moment il lit le routage du nœud, et le routage des listes `operator.go` pour les familles pas encore migrées. Le routage des verbes que `runCommand` et `runManageCmd` traitent par nom disparaît dans leur famille (§7).

## 3. Clé d'aide et contrôle i18n

- La clé se déduit du chemin : `cli.help.cmd.` suivi des segments joints par `.`, avec `-` remplacé par `_`. Les clés existantes (`cli.help.cmd.agent.set_soul`) suivent cette forme.
- Le contrôle existe déjà, sous un seul mécanisme : `i18ntest.CheckDeclared` de `herrscher-contracts/i18n/i18ntest`. Il vérifie que chaque clé déclarée a son texte dans chaque langue, avec les mêmes placeholders, et que chaque clé présente dans le catalogue est déclarée.
- Aujourd'hui, `core/clitext/clitext_test.go:33` (`TestEveryDeclaredKeyHasItsTextInEveryLanguage`) appelle `CheckDeclared` sur `declaredByName()`, qui inclut `helpKeys()`. `TestEveryKeyFileIsDeclaredOnce` (l.37) vérifie qu'une clé n'est déclarée qu'une fois, `helpKeys()` compris dans ses groupes.
- Le test ne peut pas vivre dans `clitext` pour les clés dérivées de l'arbre. `core/cli` importe `clitext` (`core/cli/usage.go`, `core/cli/registry.go`), donc `clitext` ne peut pas importer l'arbre. L'arbre des natives est construit par `core/host`, qui est donc le seul paquet qui peut le passer au contrôle.
- Le contrôle des clés dérivées vit donc dans `core/host`. Il appelle `CheckDeclared` une seule fois, avec l'union de deux ensembles : les clés déclarées de `clitext`, et les clés dérivées de l'arbre. Pour cela, `clitext` exporte deux accès, sans logique : `Declared()` (les clés de `declaredKeys()`, `clitext.go:40`) et `Locales()` (le système de fichiers des catalogues, aujourd'hui `fs.Sub(locales, "locales")` dans `clitext_test.go:16`).
- Calendrier. H2 (l'arbre existe) ajoute le test de `core/host`. Il remplace `TestEveryDeclaredKeyHasItsTextInEveryLanguage` (clitext_test.go:33) en Hf, qui le supprime de `clitext`. En Hf, `TestEveryKeyFileIsDeclaredOnce` (l.37) perd son groupe `helpKeys()`, car `helpKeys()` disparaît.
- `i18ncheck` (`tools/i18ncheck/main.go:1`) est un autre sujet : il cherche des phrases écrites en dur dans le code des paquets de présentation. Son entrée est l'AST Go, et il ne lit ni clé ni catalogue. Il reste inchangé, car étendre un scanner de phrases pour y mettre des clés de catalogue mélangerait deux sujets.
- À supprimer en Hf : les constantes `CmdHelp*` et leurs entrées `: nil` dans `keys_help.go`, les entrées de commande des `keys_*.go`, les `cli.usage.group.*` remplacés par la famille. Les clés partagées (`cli.help.param.*`, `CmdParam*`) restent : une seule source par paramètre.

## 4. Lecture par authz

Les listes disparaissent. `authz.permits` lit le nœud du chemin, et le rôle ou la session décide. Pour un humain, la décision suit le rang des rôles (R2) :

- `Owner` : tout, sans règle supplémentaire.
- `Operator` : nœud de rôle minimum au plus `Operator`. Les exceptions d'aujourd'hui (`role *`, `device approve`, `vault *`, `settings set` et les écritures MCP, refusés à `Operator`) sont des nœuds de rôle minimum `Owner`. `role map` reste permis : c'est un enfant de `role` qui redéfinit son rôle minimum à `Operator` (R3).
- `Member` : nœud de rôle minimum au plus `Member`. Les nœuds que les sessions lancent (`agentVerbs`) reçoivent le rôle minimum `Member` dans l'arbre. Un verbe refusé aux sessions (`agentDenies`) reçoit le rôle minimum `Operator`, car `Member` a les mêmes refus que les sessions.
- `Viewer` : nœud de rôle minimum au plus `Viewer`.

Pour une session (`SessionAgent`, `SessionSteward`), le rôle minimum ne s'applique pas (R5) :

- agent : `Sessions` à `SessionAll`, ou `SessionReads` avec un effet `Read`, lancé. `SessionAsks` est escaladé à l'opérateur. `SessionNever` est refusé.
- steward : `Stewards` à `SessionAll` lancé. `Stewards` à `SessionAsks` est escaladé. `SessionNever` est refusé.

Conséquence pour les plugins : la racine `Plugin` donne `Sessions` et `Stewards` à `SessionAll`, et le rôle minimum `Operator`. Un agent ou un steward lance donc un verbe de plugin, et un humain `Member` ou `Viewer` ne le lance pas. C'est la décision que reproduit `permits` aujourd'hui.

Ce que la table des listes devient, pour les exceptions d'un rôle :

- `ui prefs *`, `ui apps *`, `settings get`, `settings set`, `role *`, `device *`, `person *`, `connection *`, `org *`, `approve allow`, `approve deny`, `vault *` et les écritures MCP (`neverForSessions`) : `Sessions` et `Stewards` à `SessionNever`, sauf les exemptions déclarées sur le nœud.
- `approve rule`, `approve mode`, `session create`, `config set`, `config unset`, `env set`, `env unset` (`stewardAsks`) : `Stewards` à `SessionAsks`.

Fonctions qui dérivent du même nœud :

- `Escalable` (`authz.go:365`) : lit les accès des sessions (`Sessions`, `Stewards`). Il ne lit pas le routage.
- `Writes` (`authz.go:647`) : lit l'effet, et plus `readWords`. Un verbe `Read` est une lecture ; `Write`, `Send` et `Admin` changent quelque chose.
- `Describe` (`authz.go:616`) : produit le texte des droits à partir de l'arbre (une seule source). Il entre dans le golden. La PR qui le dérive de l'arbre (H2, §7) déclare dans son titre le diff de texte attendu, comme la PR I8 déclare son changement de décision.

### Golden

Le test d'équivalence contre une liste recopiée ne prouve rien, puisque la liste est l'oracle et la sortie du même code. Il est remplacé par un golden committé, produit par `master` avant tout changement de code d'autorisation.

Le golden couvre tout ce que la migration remplace, pas seulement les nœuds montés. Il contient :

- a) chaque nœud monté, avec son chemin, `ReadOnly`, `Access`, `Contributed` ; et chaque chemin figurant dans une liste d'authz, monté ou non (par exemple `plugin list`, `setup check`, `plugin add`, `plugin rm`, qui n'ont pas de nœud aujourd'hui). Pour une entrée de motif (`ui prefs *`), le golden évalue le motif lui-même et un verbe qu'il couvre. Les listes sont `viewerVerbs`, `memberVerbs`, `memberConnectionVerbs`, `agentVerbs`, `agentDenies`, `neverForSessions`, `stewardAsks`, `roleMapVerbs`, `mcpWrites` et `sessionLifecycleVerbs` ;
- b) pour chaque chemin de a), la décision de `Decide` pour chaque valeur de `Holder` (`Unassigned`, les quatre rôles humains, `SessionAgent`, `SessionSteward`), chaque valeur de `contributed` et chaque classe de connecteur (les six de `ConnectorClass`, `NotConnector` compris), avec le genre de refus (`RefusalKind`) ; ainsi que `Escalable`, `Writes` et `AgentRuns` ;
- c) le routage de chaque chemin : `Daemon` et `StateLocked` des nœuds, et les valeurs des listes `forwardedLocally` (l.11), `daemonOnly` (l.15), `stateLockedLocally` (l.19) et `daemonOwned` (l.23) de `core/host/operator.go`, ainsi que les cas des deux `switch` de `main.go` (§1, ligne 15), et le dispatch par nom de `terminalConnector` (`connector_cmd.go` à la racine, l.46), appelé par `runCommand` ;
- d) `sessionArgs` (l.72) et `notASessionArgs` (l.127) de `core/host/authz.go`, pour chaque chemin : le paramètre qui nomme la session ; et `memoryOpenFamilies` (`core/host/memory_cmd.go:45`) ;
- e) les décisions d'hôte : `refuseWithoutRoles` (`core/host/authz.go:447`) pour chaque chemin, `refuseUnsafeAnswer` (l.468) pour chaque chemin de réponse à une approbation, chaque rôle et chaque portée, et `mayWatchEvents` (l.539) pour chaque `Holder` ; `Describe` pour chaque `Holder`, texte compris ;
- f) la règle de niveau : `levelsOf` pour chaque rôle, `levelRefused` pour chaque couple rôle et niveau, et `RefusalNoLevel` ;
- g) le rendu : pour chaque chemin qui porte un paramètre `Shown` non plain (aujourd'hui `env set`, `config set`, `settings set` et `agent create` pour `mcp`, `mcp add` pour `paramMCPEnv`, `session create` pour `clone` (URL) et pour `paramCommand`, `agent create`, `session switch` et `session shell` pour `paramCommand`, `approve ask` pour `subject`), la valeur d'exemple rendue ; et la sortie de `cli.Spec` (`Specs`, `core/cli/registry.go:473`), de `commandSpecJSON` et des `spec` et `param` de `selftools`, pour chaque chemin.

Les rôles de référence sont `Unassigned` (écrit `""` dans le golden), `owner`, `operator`, `member`, `viewer`, `agent` et `steward`. Les rôles de session reçoivent les mêmes cas que les humains.

- Mesure : le total de nœuds est `len(Registry.Commands())` au démarrage de `master`, et il est écrit dans le golden.
- Production : un générateur sous `core/internal/authz` (fichier de test uniquement) écrit le golden sur `master`. La première PR de la série (H1) ne contient que ce générateur et ce fichier, rien d'autre. Un contrôle CI régénère le golden et exige un diff vide.
- Usage : H2 et chaque PR de famille relancent le même test sur le même fichier. Seul le fichier golden est figé : le harnais de test peut changer avec les types (`Holder`, `Daemon`, `Role`, `Shown`), à condition que les valeurs écrites dans le golden restent identiques. Une PR qui modifie le golden change une décision de sécurité ou un rendu, et le dit dans son titre.

`legacyNode(path)` est le pont entre les listes et l'arbre. Il est nécessaire de H2 à Hn, puisque les familles ne sont pas encore migrées, et il est supprimé en Hf. Il n'est plus l'oracle du test : le golden l'est.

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

- `serve.go:82` (`serveWith`) et `serve.go:487` (`serveFlagSet`). Preuve : `runServe` (`serve.go:35`) lit `--config` par `scanFlag` avant `host.LoadConfig` (l.36) ; `stateFlagPath` (l.447) lit `--state` avant que le registre existe. Le flag est donc la source des deux valeurs qui permettent de construire le registre. Le serveur ne migre donc pas.
- `bridge.go:43` et `pluginhost.go:121` (`plugin-host`) : routés par `runCommand` (`main.go:249`) avant le registre, et démarrés avant lui. Ils restent sur `flag`.
- `manage/lifecycle.go:23` (`update`) et `:130` (`install`) : routés par `runManageCmd` (`main.go:229`) avant le registre. Ils restent sur `flag`.
- `tools/contextab/main.go:99` et `tools/membench/config.go:135` : outils, hors périmètre.

Seuls `serve`, `bridge`, `plugin-host`, `update`, `install` et `tools/` restent hors de l'arbre, sur `flag`. Tous les autres verbes que `main.go` route par nom (§1, ligne 15) deviennent des nœuds, et leur routage est la propriété `Daemon` et `StateLocked` du nœud (§2). Les deux `switch` de `main.go` disparaissent dans leur PR de famille, puis en Hf.

Boucles maison de parsing, localisées (chemins depuis la racine du dépôt) :

- `connect_cmd.go` : `parseConnectArgs` (l.106) et `applyConnectArg` (l.121) ;
- `usage_cmd.go` : `parseUsageArgs` (l.80), `usageFlagValue` (l.106), `applyUsageArg` (l.127) ;
- `health_cmd.go` : `parseHealthArgs` (l.188) ;
- `session_watch.go` : `parseWatchArgs` (l.85) et `watchOptions.set` (l.117) ;
- `serve.go` : `scanFlagIn` (l.496), qui relit les flags avant le registre (ci-dessus) ;
- `connector_cmd.go` : `parseConnectorAdd` (l.152), avec `flagPrefix` (l.27).

Hors périmètre, à ne pas confondre avec un parseur de verbes : `core/gitenv/gitenv.go` (options de `git` elles-mêmes), et `core/host/seed_command.go` (qui devine le binaire d'une ligne de commande de backend, `envCommandAt` l.130, sans verbes). Le « seed » de l'issue est le verbe `session seed` (`serve.go:376`, `core/host/vocab.go`), qui reste exécuté localement malgré son ancêtre `session` : son routage est `DaemonNone`, qui remplace `DaemonIfRunning` hérité de `session` (§2, `forwardedLocally`). Le parseur ne traite pas `--` à part.

### Rendu

- Une commande renvoie `contracts.DataResult(v)` ou `contracts.NoticeResult(n)`. Elle ne choisit jamais le format.
- `Input.JSON` (`command_api.go`) porte le `--json`. Un seul rendu (`cli.Render`, `core/cli/registry.go:256`) choisit JSON ou texte.
- Les 57 branches `if` … `JSON` (§1, ligne 11) disparaissent. Chaque famille le fait dans sa PR.
- `cli.Data(text, err)` (`core/cli/registry.go:573`) et `cli.Plain(res, err)` (l.645) renvoient des sorties déjà rendues. Ils sont supprimés en Hf avec les usages qui les appellent, car le rendu unique les remplace.

## 6. Forme exposée aux plugins

Ce qui change :

- `contracts.CommandSource` renvoie `[]CommandNode`, construits sous la racine `Plugin()`. Le plugin ne donne pas son nom de famille : l'hôte monte ses nœuds sous le `Kind` de son manifeste. C'est déjà le cas (`contrib.go:33`).
- Une seule collision de montage, `contracts.Tree.Insert`, remplace les sept contrôles de collision de §1, ligne 13, y compris `contributionClashError`, `errDuplicateCommand` et `ContributedClashError`.
- Une seule spec, `contracts.Spec` : chemin, texte rendu, paramètres, effet, accès, outil. Elle remplace `cli.Spec`, `commandSpecJSON` et les `spec` et `param` de `selftools`.

Ce qui ne change pas, et ce qui est précisé :

- Le plugin déclare ses droits (rôle minimum, accès, portée, accès des sessions) dans sa déclaration Go, `CommandNode`, comme il déclare son handler. Cette déclaration est en process : `CollectCommands` la lit dans le même processus.
- Le plugin ne déclare pas son routage : la racine `Plugin()` fixe `DaemonNone` et le verrou libre, comme aujourd'hui pour un verbe hors `daemonOwned`.
- Ce qui ne traverse pas le fil : `CommandRequest` (`Argv`, `Token`, `Lang`) et `CommandResponse` (`Protocol`, `Ok`, `Err`, `Code`, `Notice`, `Output`) ne portent ni le rôle effectif, ni la session appelante, ni une décision. Le plugin déclare, l'hôte décide. La décision d'autorisation reste côté hôte (une seule source : l'arbre de l'hôte).

Déclarer sa famille : il n'en déclare pas. Son `Kind` de manifeste est sa famille, imposée par l'hôte. Ce choix évite qu'un plugin prenne le nom d'un autre, et il garde le mécanisme déjà en place.

Fenêtre de coordination : `herrscher-contracts` change `CommandSource` de `[]Cmd` vers `[]CommandNode` dans un seul tag (Cp, §7), qui casse les plugins compilés contre l'ancien. Il n'y a pas d'adaptateur de compatibilité. L'ordre est : (1) tag Cp de `herrscher-contracts` avec le nouveau `CommandSource` ; (2) tags des dépôts de plugins compilés contre ce tag ; (3) la PR Hp de herrscher, qui relève `go.mod` vers les deux et supprime l'ancien `CommandSource` dans le même merge. `master` reste sur l'ancien tag jusqu'à Hp. Aucun plugin n'est tagué contre un contrat qui n'a pas encore été publié.

## 7. Découpage en PR

Chaque PR se fusionne seule, avec ses tests. Le référencement reste `Part of #581` jusqu'à la dernière.

| PR | Dépôt | Contenu | Condition |
|---|---|---|---|
| C1 | herrscher-contracts | types `Role`, `SessionAccess`, `Daemon` et `Shown`, `Role.Levels()`, champ `Shown` sur `Param`, avec les méthodes du Builder `Secret()`, `CredentialURL()` et `Command()`, nœuds `Family`, `Command`, `Sub`, `Definition`, fonctions racines `Native()` et `Plugin()`, `Tree` et `Tree.Insert` (erreurs de montage, R1 à R6 et les sept collisions), `contracts.Spec`, tests R1 à R6 et profondeur trois, dont le test R1 sur la famille feuille (une famille avec sous-commandes et `run` est refusée, une feuille sans `effect` est refusée). `contracts.New` reste en place. `Effect` est réutilisé, rien ne lui est ajouté | tag vérifié libre avant publication (les tags sont pris par d'autres sessions) |
| Cp | herrscher-contracts | tag qui porte le nouveau `CommandSource` (`Commands() []CommandNode`), sous les racines de C1. Il casse les plugins compilés contre l'ancien tag (§6) | après C1 ; tag vérifié libre ; `master` reste sur l'ancien tag jusqu'à Hp |
| H1 | herrscher | golden (§4) produit par `master`, sans aucun autre changement ; mesure du total de nœuds ; aucun `go.mod` modifié | le golden est régénéré en CI sur `master` avec un diff vide |
| H2 | herrscher | bascule de `go.mod` sur C1 ; `Holder` dans `authz` ; `legacyNode(path)` dans `authz` (pont, supprimé en Hf) ; `authz` lit l'arbre à la place des listes ; intercepteur de routage unique (§2, « Routage ») ; contrôle i18n de `core/host` (§3) | golden vert, décisions inchangées ; `Describe` dérivé de l'arbre, son diff de texte est déclaré dans le titre de la PR |
| H3 à Hn | herrscher | une PR par famille (ordre ci-dessous) : la famille déclare ses nœuds, son routage et son verrou d'état, retire ses verbes des listes, retire ses `CmdHelp*`, passe son `asJSON` au rendu unique, et passe son parseur par `Registry.parse` | un test interdit qu'un chemin soit à la fois dans une liste et dans l'arbre ; les clés dérivées égalent les clés existantes |
| Hc | herrscher | familles de connecteur (générées par `connector_cmd.go`, `connector_add_cmd.go`, `connector_proposals.go`) | après les familles natives |
| I8 | herrscher | refus au montage des plugins sans accès déclaré, propriétaire compris (R6) ; `Undeclared` disparaît | après H2 ; une PR à part, car c'est un changement de décision : le golden change, et le titre de la PR le dit |
| Hp | herrscher et dépôts de plugins | `CommandSource` renvoie `CommandNode` ; migration des plugins ; `Tree.Insert` remplace les contrôles de collision | fenêtre de coordination de §6, avec le tag Cp |
| Hf | herrscher | suppression : listes d'authz (`viewerVerbs`, `memberVerbs`, `memberConnectionVerbs`, `agentVerbs`, `agentDenies`, `neverForSessions`, `stewardAsks`, `roleMapVerbs`, `mcpWrites`, `sessionLifecycleVerbs`), `definitionOf`, `levelsOf` et `legacyNode` ; `sessionArgs`, `notASessionArgs`, `forwardedLocally`, `daemonOnly`, `stateLockedLocally`, `daemonOwned`, `memoryOpenFamilies` ; `forwardDaemonOwnedCommands`, `localRunRefusal` et `forwarderFor` (`core/host/operator.go`) ; `MarkContributed` et `Contributed` (remplacés par l'origine du nœud, racine `Plugin`) ; `usageKeys` (`core/cli` et `core/clitext`), `cli.usage.group.*` ; les constantes `CmdHelp*`, `helpKeys()` et les entrées de commande des `keys_*.go` ; `Registry.Commands()` à plat ; `Registry.Add`, `errDuplicateCommand`, `ContributedClashError` (`core/cli/clash.go`) ; `Cmd.ReadOnly`, `Cmd.Access`, `Cmd.UIReach` et les méthodes du `Builder` remplacées ; `contracts.New` ; `MarkSecret`, `MarkCredentialURL`, `MarkCommand`, `MarkTool`, et leurs lectures `Secretive`, `Redacted`, `Masks` ; `Overlap`, `Families` ; `cli.Spec`, `commandSpecJSON`, `selftools.spec` et `param` ; `cli.Data` et `cli.Plain` ; `readWords` ; `connectorPermits` et `isNeverForSessions` ; `freeVerbs`, `verbTakenError`, `addContributedVerbs`, `setAsideConnectorKinds`, `contributionClashError`, `pluginKindReservedError`, `pluginKindClaimedError` et `pluginPathOverlapError` ; `TestEveryDeclaredKeyHasItsTextInEveryLanguage` (clitext, remplacé par le test de `core/host`) ; `main.go` `runManageCmd` et `runCommand`, pour les verbes routés par nom, ainsi que `terminalConnector` (`connector_cmd.go` à la racine) et `runForwarded` quand plus aucun verbe n'y arrive ; seuls `serve`, `bridge`, `plugin-host`, `update` et `install` restent sur `flag` | un test « aucune référence restante » : une recherche sur les noms supprimés doit être vide |

Ordre des familles natives (H3 à Hn), du risque le plus bas au plus haut. Les 34 familles de §1 y figurent toutes, avec `setup` et `plugin` (§8.3), et `account`, `condense`, `connect` et `proxy` (§1, « Comptes ») :

1. Basses : `ui`, `health`, `whoami`, `commands`, `usage`, `skill`, `models`, `routes`, `worktree`, `project`, `memory`, `set`, `condense`.
2. Droits forts : `env`, `config`, `settings`, `service`, `setup`, `plugin`, `schedule`, `mcp`, `host`, `person`, `role`, `device`, `vault`, `approve`, `org`, `connection`, `account`, `connect`, `proxy`.
3. En dernier, parce qu'ils portent la plus grande part des verbes d'agent : `session`, `agent`.

Le parseur et le rendu se font dans les mêmes PR de famille, pas à part.

## 8. Décisions

Chaque point est tranché. Le golden (§4) fait foi pour le comportement actuel ; ce document fait foi pour la forme cible.

1. Accès des plugins. Le plugin doit déclarer un accès (ressource, niveau). Jusqu'à la PR I8, l'absence d'accès reste une décision d'autorisation : `Undeclared` refuse le plugin sans accès, sauf au propriétaire (`Owner`, et `Unassigned` qui ne décide pas), jamais une erreur de montage. Le refus au montage, propriétaire compris, n'existe que dans la PR I8, listée en §7. Pour les natives, l'accès reste facultatif (§2, « Règle de niveau »).
2. Défauts des racines : `Native()` et `Plugin()` reproduisent les défauts de §2, qui ont été vérifiés contre `permits` et `definitionOf`. Le golden fait foi.
3. Binaires de démarrage et routage. `serve`, `bridge`, `plugin-host`, `update`, `install` et `tools/` restent sur `flag` (preuves en §5). `setup`, `plugin` et `service` sont des nœuds de l'arbre : ils sont montés comme les autres, et leur routage est la propriété `Daemon` et `StateLocked` du nœud. Le routage à la main de `main.go` (`runManageCmd` et `runCommand`) disparaît pour tout ce qui n'est pas un binaire de démarrage.
4. Effets : `contracts.Effect` tel quel (quatre valeurs). Pas de `Request` ni de type nouveau. `approve ask` et `env request` sont `Read` ; « l'opérateur tranche » est un accès de session (`SessionAsks`).
5. `Role` déplacé dans `herrscher-contracts`, en `uint8`, valeur zéro invalide. `Access` y est déjà. Un plugin doit pouvoir déclarer un rôle.
6. Contrôle de l'arbre : un seul test, qui appelle `CheckDeclared` dans `core/host` avec l'union des clés de `clitext` et des clés dérivées de l'arbre (§3). `i18ncheck` reste un autre sujet, inchangé.
7. Les `keys_*.go` (placeholders des textes) restent. Hors périmètre de #581 : ces clés portent les noms de variables du texte, déclarés aussi pour des textes qui ne sont pas des commandes (`keys_tool.go`, `keys_forge.go`). Les supprimer demande un générateur à partir des locales. C'est un autre chantier, à ouvrir séparément.
8. Aucun rôle : le cas `Unassigned` du `Holder` (§2) est la règle de `authz.Decide` pour l'état « aucun humain n'a de rôle » et pour les passerelles. C'est une règle du produit et une décision de sécurité assumée. Elle ne se justifie par aucune compatibilité avec une version antérieure.
9. Ordre des familles (§7) : retenu.
10. Groupe et feuille : pas de séparation par les types. R1 est une erreur de montage (R6), pour la raison donnée en §2, et s'applique aux familles feuilles.
11. Les sessions ne sont pas jugées par le rôle minimum (R5) : une session est jugée par `Sessions` ou `Stewards`. Un humain est jugé par le rang de son rôle.
12. Routage : trois valeurs (`DaemonNone`, `DaemonIfRunning`, `DaemonRequired`) et un booléen (`StateLocked`), déclarés sur le nœud et hérités. Le défaut est `DaemonNone`, qui est aujourd'hui l'exécution locale d'un verbe hors `daemonOwned`.
13. Rendu des paramètres : `Shown` est un champ du paramètre, pas un marquage par chemin. Un paramètre partagé entre plusieurs commandes garde le même `Shown` partout ; le golden (§4, g) montre le rendu de chaque chemin qui le porte.

## 9. Ce qui est vérifié et ce qui ne l'est pas

Vérifié, en lisant les fichiers cités (`master` à `d52503250`, `herrscher-contracts` v0.84.0) :

- `herrscher-contracts` v0.84.0 : `command_api.go` (`Cmd`, `Param` sans marque de rendu, `Builder`), `ui_reach.go` (`UIReachNone`, zéro = propriétaire), `result.go`, `access.go` (`Access`, `Level` et ses quatre valeurs), `connector.go` (`Effect` à `iota + 1`, `OperationSpec`), `registry.go` (`CommandSource`, l.70), `protocol/protocol.go` (`CommandRequest`, `CommandResponse`), `i18n/i18ntest` (`CheckDeclared`). Il n'existe ni `Role`, ni `Definition`, ni `Family`, ni `Command`, ni `Sub`, ni `Spec`, ni `Tree`.
- Herrscher `master` : `core/internal/authz/authz.go` (listes, `permits`, `Decide`, `Escalable`, `Writes`, `AgentRuns`, `RoleNone`, `RoleOf`, `HoldsHumanAssignment`, `Undeclared`, `Request.class`, `connectorPermits`, `Describe`, `levelsOf`, `levelRefused`, `RefusalNoLevel`), `core/host/authz.go` (`authorize`, `sessionArgs`, `notASessionArgs`, `refuseWithoutRoles`, `refuseUnsafeAnswer`, `mayWatchEvents`), `core/host/operator.go` (quatre listes de routage, `forwardDaemonOwnedCommands`, `localRunRefusal`, `forwarderFor`), `core/host/connector_cmd.go` (dérivation de la classe), `core/host/connector_host.go` (`freeVerbs`, `verbTakenError`), `core/host/cli.go` (`addContributedVerbs`, `setAsideConnectorKinds`, `newRegistry`), `core/host/contrib.go`, `core/host/errors.go`, `core/cli/registry.go` (`Add`, `Overlap`, `Mark*`, `Intercept`, `Spec`, `Render`, `parse`), `core/cli/clash.go`, `core/clitext/clitext_test.go` (l.16, 33, 37), `main.go` (`runManageCmd`, `runCommand` et ses 21 cas, `runForwarded`), `connector_cmd.go` à la racine (`terminalConnector`, `parseConnectorAdd`), `serve.go` (flags avant registre), `core/internal/manager/commands.go`, `core/host/session_cmd.go`, `core/host/session_issue_cmd.go`, `core/host/session_pr_cmd.go`.
- Décomptes : `contracts.New` (190 hors tests, 47 fichiers, 45 dans `core/host`), `flag.NewFlagSet` (16, dont 2 dans `tools/`), littéraux de familles (17 et 11 constantes), `viewerVerbs` (48), `agentVerbs` (49 : 48 littéraux et `connectionRequest`), `memberVerbs` (9), `memberConnectionVerbs` (4), `neverForSessions` (12 entrées dont 4 littéraux), `stewardAsks` (6 littéraux), `sessionLifecycleVerbs` (3), entrées communes à `viewerVerbs` et `agentVerbs` (36), `cli.help.cmd.*` (202 en `en.json` et en `fr.json`), `keys_*.go` de production (46), `UIReach.Reach(` (8), branches `if … JSON` hors tests (57), sept contrôles de collision.
- Appels de `RoleNone` hors tests : `core/internal/authz/authz.go`, `core/host/authz.go` (l.202, 465, 539), `core/host/whoami.go:93`, `core/host/deviceaudit.go:145`, `core/host/role_cmd.go:55` (texte).
- Le paquet `clitext` n'importe pas `core/cli`, et `core/cli` importe `clitext` : le contrôle i18n des clés dérivées ne peut pas vivre dans `clitext`.
- Les marques de paramètres : `MarkSecret` (`env set`, `config set`, `settings set`, `agent create`, `mcp add`), `MarkCredentialURL` (`session create`, `clone`), `MarkCommand` (`agent create`, `session create`, `session switch`, `session shell`, `approve ask`), posées par `core/host/cli.go:215-225`.
- Le rattachement de `account`, `condense`, `connect` et `proxy` (§1, « Comptes ») : `account` a quatre sous-verbes (`list`, `add`, `remove`, `default`, `account_cmd.go:35-49`) ; `connect` a `status` et le fournisseur suivi de `logout` (`connect_cmd.go:42-68`) ; `condense` écrit des fichiers condensés (`core/host/condense.go`) ; `proxy` relaie le démon distant (`proxy_cmd.go`).

Non vérifié :

- Le total exact de commandes au runtime : à mesurer en H1.
- Les clés dérivées de toutes les familles : contrôlées par le test de catalogue, pas encore exécuté sur les clés dérivées.
- Le comportement des plugins externes : leurs dépôts sont séparés et n'ont pas été lus.
- Le total de 34 familles natives : la liste des 28 est comptée, `account`, `condense`, `connect` et `proxy` sont rattachés, mais le décompte n'a pas été exécuté sur le registre.
