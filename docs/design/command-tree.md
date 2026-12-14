# Arbre de commandes : conception

Conception de l'issue #581. Le document tranche les points ouverts. Il ne contient pas de code de production.

Référence : `master` à `d52503250`. Contrats : `herrscher-contracts` v0.84.0, la version que herrscher consomme (`go.mod`), vérifiée sur un clone frais du tag.

## 0. Ce que la base contient

`herrscher-contracts` v0.84.0 :

- `Cmd` (`command_api.go`) : `Path`, `Params`, `Help` (clé de catalogue), `Run`, `ReadOnly`, `Access`, `UIReach`. `Cmd` porte donc déjà l'accès et la portée, pas seulement le chemin et le handler.
- `Param`, `Input` (avec `JSON bool`), `Result` (une notice ou des données, `result.go`), et `Builder` (`New`, `Help`, `Param`, `ValueParam`, `Access`, `Reads`, `Reach`, `Do`).
- `Resource` et `Level` (`access.go`) : deux chaînes. `Access` est la paire des deux. `ResourceConnection`, `ResourceFolder`, et quatre niveaux `LevelRead`, `LevelWrite`, `LevelSend`, `LevelAdmin`.
- `UIReach` (`ui_reach.go`) : quatre modes, dont la valeur zéro (le plugin propriétaire seul).
- `Effect` (`connector.go:17`) : `EffectRead`, `EffectWrite`, `EffectSend`, `EffectAdmin`, avec `Level()`. `OperationSpec` (`connector.go:87`) porte son `Effect`.
- `CommandSource` (`registry.go:70`) : `Commands() []Cmd`.

Il n'existe ni `Role`, ni `Definition`, ni `Family`, ni `Command`, ni `Sub`, ni `Spec`. Le contrat est donc à créer, pas à étendre.

Le fil de commande (`protocol/protocol.go`) porte `CommandRequest` (`Argv`, `Token`, `Lang`) et `CommandResponse` (`Protocol`, `Ok`, `Err`, `Code`, `Notice`, `Output`). La spec n'y figure pas : elle n'est exposée qu'à l'interface (`ui contributions`, `ui catalog`).

Les commandes contribuées par les plugins sont collectées en process par `core/host/contrib.go:33` (`CollectCommands`), qui impose le préfixe `Kind`. Le plugin ne choisit donc pas sa famille.

## 1. Inventaire

Les décomptes viennent de `rg` sur `master`. Ils n'ont pas été mesurés à l'exécution du registre.

| # | Où | Ce qui est écrit | Copie de quoi |
|---|---|---|---|
| 1 | `contracts.New` : 190 occurrences hors tests, dans 47 fichiers (45 dans `core/host`) | chemin, texte, paramètres, handler | déclaration à remplacer par l'arbre |
| 2 | `core/clitext/keys_help.go` : constantes `CmdHelp*` et `helpKeys()` (l.307), entrées `: nil` | clé d'aide de chaque commande | clé dérivable du chemin |
| 3 | `core/clitext/keys_*.go` : 46 fichiers de production (49 avec les tests) | placeholders de chaque texte (`map[Key][]string`) | hors périmètre (§3) |
| 4 | `core/clitext/locales/en.json` et `fr.json` : 205 clés `cli.help.cmd.*` chacun | textes | une entrée par nœud, vérifiée par le test de catalogue existant (§3) |
| 5 | `core/internal/authz/authz.go` : `viewerVerbs` (l.283, 48 entrées), `memberVerbs` (l.301, 9), `memberConnectionVerbs` (l.305, 4), `agentVerbs` (l.236, 48), `agentDenies` (l.253), `neverForSessions` (l.326, 12 littéraux plus les motifs `mcpWrites`), `stewardAsks` (l.345, 6 littéraux plus `sessionCreate` et `mcpWrites`, soit 14) | droits par rôle, écrits en chaînes | le droit d'une commande vit hors de sa déclaration |
| 6 | `authz.go` : `definitionOf` (l.207, allow, deny, exempt par rôle), `readWords` (l.639) utilisé par `Writes` (l.647) | lecture ou écriture devinée sur le dernier mot du verbe | `Cmd.ReadOnly` existe déjà : deux sources pour le même fait |
| 7 | `core/cli/registry.go` : `MarkSecret` (l.77), `MarkCredentialURL` (l.83), `MarkCommand` (l.89), `MarkTool` (l.95), `Families` (l.213), `Overlap` (l.56) ; `core/host/cli.go:215-225` (`newRegistry`) | paramètres secrets, paramètres-commande, outil d'agent, familles réservées | faits par paramètre rangés à part, indexés par chemin |
| 8 | `core/cli/usage.go` (`usageKeys`, l.15), `core/clitext/keys_usage.go` (`usageKeys`, l.62) et `cli.usage.group.*` (l.5 à 13) | regroupement de l'aide | à dériver de la famille |
| 9 | `herrscher-contracts/ui_reach.go` (`UIReach`) : 8 appels `.Reach(` hors tests (les 11 occurrences de `UIReach` incluent les déclarations) ; `core/host/ui_apps.go:398` modifie la portée à l'exécution | portée pour les interfaces de plugin (#471) | propriété du nœud, héritée |
| 10 | `cli.Spec` (`core/cli/registry.go:464`), `commandSpecJSON` (`core/host/memory_cmd.go:353`), `spec` (l.103) et `param` (l.96) de `core/selftools/catalog.go` | la même spec de commande, trois fois | un seul type dans contracts |
| 11 | branches JSON : 51 dans `core/` hors tests (`git grep`, non re-mesuré) | choix du format par chaque commande | un résultat typé et un seul rendu (§5) |
| 12 | parseurs : `Registry.parse` (`core/cli/registry.go:407`), 16 `flag.NewFlagSet` (dont 2 dans `tools/`), et des boucles maison (§5) | plusieurs parseurs | un seul parseur des verbes, avec les exceptions de §5 |
| 13 | collisions de montage, quatre contrôles : `contributionClashError` (`core/host/contrib.go:50`) ; `pluginKindReservedError` et `pluginPathOverlapError` (`addContributedVerbs`, `core/host/cli.go:173-183`) ; `setAsideConnectorKinds` (`core/host/cli.go:194`) ; `freeVerbs` et `verbTakenError` (`core/host/connector_host.go:63-82`) | quatre façons de dire qu'un chemin est pris | un seul `Tree.Insert` |
| 14 | `Registry.Commands()` (`registry.go:654`), lu à plat par `core/host/ui_cmd.go:55,62` | liste à plat des commandes | parcours de l'arbre |
| 15 | routage hors registre : `runManageCmd` (`main.go:231`, `setup`, `plugin`, `update`, `install`) et `runCommand` (`main.go:251` à 300, un `switch` de `bridge`, `serve`, `role`, `memory`, `vault`, `whoami`, `mcp`...) ; `core/host/operator.go` : `forwardedLocally` (l.11), `daemonOnly` (l.15), `stateLockedLocally` (l.19), `daemonOwned` (l.23) | où s'exécute chaque verbe (local, daemon, état verrouillé) | propriété déclarée du nœud, héritée (§2) |
| 16 | `core/host/authz.go` : `sessionArgs` (l.72), `notASessionArgs` (l.127) ; `core/host/memory_cmd.go` : `memoryOpenFamilies` (l.45) | quels verbes une session reçoit, et lesquels sont ouverts aux plugins | propriété du nœud |

Comptes :

- Commandes natives : 190 déclarations littérales, plus les commandes générées (`core/host/connector_cmd.go` et `core/host/connector_add_cmd.go` par connecteur, `ModelsCommands` à `core/host/models_cmd.go:126`). Le total exact est `len(Registry.Commands())` après démarrage. La PR H1 (§7) l'affiche.
- Familles natives : 28 (17 littéraux : `agent`, `commands`, `connection`, `device`, `health`, `host`, `memory`, `models`, `person`, `project`, `role`, `routes`, `service`, `session`, `set`, `skill`, `whoami` ; 11 constantes : `approve`, `config`, `env`, `mcp`, `org`, `schedule`, `settings`, `ui`, `usage`, `vault`, `worktree`). Plus les familles de connecteur, générées par connecteur.
- Commandes contribuées : elles vivent dans les dépôts des plugins. Leur nombre ne se mesure pas dans ce dépôt.

Exemple qui montre le problème : `ui prefs get` est un verbe de lecture (`viewerVerbs`), mais une session ne le lance jamais (`neverForSessions`, motif `ui prefs *`). Sa lecture ne dit donc rien de son accès aux sessions. Ces deux faits doivent être déclarés, pas déduits.

## 2. Types, effets, accès et règles

### Types

Les types fermés vont dans `herrscher-contracts`, sous forme de types entiers dont la valeur zéro est invalide.

```go
type Role uint8
type SessionAccess uint8
```

- `Role` : `Owner`, `Operator`, `Member`, `Viewer`. Il remplace `authz.Role`, qui est aujourd'hui une chaîne. La chaîne reste au bord : la table de rôles lue par `RoleOf` est parsée une fois en `Role` (`Grantable`, `MappableRole`).
- `SessionAccess` : `SessionAll` (la session lance le verbe, lecture ou écriture), `SessionReads` (elle ne lance que les lectures), `SessionAsks` (elle le remet à l'opérateur), `SessionNever` (refusé, même avec accord).
- `RoleAgent` et `RoleSteward` ne sont pas des rôles de nœud : ce sont deux façons, pour une session, d'être traitée. Le nœud les décrit par `SessionAccess`, et l'accès du steward est un second champ (`Stewards`), pas un rôle à part.
- `RoleNone` reste une règle de `authz.Decide` (§2, « absence de rôle »). Il n'est pas dans `Role`.
- `Effect` : on réutilise `contracts.Effect` (`connector.go:17`), qui a quatre valeurs : `EffectRead`, `EffectWrite`, `EffectSend`, `EffectAdmin`. Pas de second type. « La session demande à l'opérateur » n'est pas un effet, c'est un accès de session (`SessionAsks`).
- `Access`, `Resource` et `Level` restent tels quels. Ils sont déjà dans contracts (`access.go`). `Resource` et `Level` restent des chaînes : aucun changement de type.

Passage de l'effet à la classe de connecteur. La classe (`ConnectorClass`, qui reste un type de décision dans `authz`) se calcule déjà à partir de l'effet (`connectorVerbs.class`, `core/host/connector_cmd.go:237-262`) :

| `Effect` | Classe | Remarque |
|---|---|---|
| `EffectRead` | `ConnectorRead` | |
| `EffectWrite` | `ConnectorAsk` | une écriture passe à l'opérateur pour une session |
| `EffectSend` | `ConnectorSend` | |
| `EffectAdmin` | `ConnectorOperatorOnly` | |
| hôte : `list`, `log` | `ConnectorRead` | verbes de l'hôte, pas d'effet déclaré |
| hôte : `add`, `remove` | `ConnectorAsk` | idem |
| hôte : `propose` | `ConnectorPropose` | idem |
| autres verbes de l'hôte | `ConnectorOperatorOnly` | idem |

La classe `ConnectorPropose` ne vient d'aucun effet : c'est le verbe `propose` de l'hôte. Le tableau de l'arbre la dérive de l'effet, sans liste de noms.

### Les trois niveaux

Un type de base, `Definition`, porte les propriétés. Trois types de nœud l'enveloppent, et chacun n'expose que les méthodes de son niveau. La profondeur de trois est donc imposée par le type : `Sub` n'a pas de méthode `Subcommands`.

```go
type FamilyNode struct{ def Definition; name string; commands []CommandNode }
type CommandNode struct{ def Definition; name string; subs []SubNode }
type SubNode struct{ def Definition; name string }

func Family(name string) FamilyNode
func Command(name string) CommandNode
func Sub(name string) SubNode
```

Noms retenus. Ce sont ceux de l'issue (`Family`, `Command`, `Sub`), sauf deux : la méthode `Agents` de l'issue s'appelle `Sessions`, et `Stewards` s'y ajoute. Raison : une session steward n'est pas un agent (`RoleSteward` est un rôle accordé par l'opérateur, `GrantableToSession`). La méthode `Reads()` disparaît : l'effet est `Effect(contracts.EffectRead)`, un seul moyen de le dire. Les méthodes d'un nœud sont `Role`, `Sessions`, `Stewards`, `Reach`, `Tool`, `Access`, `Effect` et `Run` (feuille seule), plus `Help`, `Param` et `ValueParam` du `Builder` actuel.

Groupe et feuille. R1 demande qu'une commande soit un groupe (sous-commandes) ou une feuille (handler et effet). Les types ne suffisent pas à le garantir : `Command` doit pouvoir être l'un ou l'autre, et Go n'a pas d'union fermée. Séparer les types (`Group` sans `Run`, `Leaf` avec `Run` et `Effect`) obligerait `Family` à accepter une somme de deux types, ce que Go ne fait pas proprement. R1 est donc une erreur de montage (R6) : un nœud qui a à la fois des sous-commandes et un `Run`, ou aucun des deux, fait échouer le montage. Un `Effect` nul est aussi une erreur de montage, car la valeur zéro reste représentable.

Les noms de nœud (`Family`, `Command`, `Sub`) sont des segments validés : non vides, minuscules, sans espace ni `*`.

Pas de variable de paquet. L'exemple de l'issue utilise `var UI = contracts.Family(...)`. Ici les familles sont produites par des fonctions appelées depuis la racine de composition (`core/host/cli.go`), jamais déclarées en variable de paquet.

### Règles

| Propriété | Hérite | Défaut | Déclarée par |
|---|---|---|---|
| Rôle minimum | oui, surchargeable à tout niveau | aucun : une commande sans rôle effectif ne se monte pas | famille (obligatoire pour les natives) |
| Accès des sessions (`Sessions`) | oui | racine native `SessionAsks` ; racine plugin `SessionAll` | famille ou nœud |
| Accès du steward (`Stewards`) | oui | racine native `SessionAll` ; racine plugin `SessionAll` | famille ou nœud |
| Effet (`Effect`) | non | aucun | chaque feuille (obligatoire) |
| Handler (`Run`) | non | aucun | feuille seule |
| Accès (ressource, niveau) | oui, en bloc | absent pour les natives ; obligatoire pour les plugins | famille ou feuille |
| Portée (`Reach`) | oui | le plugin propriétaire seul (valeur zéro de `UIReach`) | famille ou nœud |
| Outil d'agent (`Tool`) | oui | faux | famille ou nœud |
| Routage (local, daemon, état verrouillé) | oui | daemon | famille ou nœud |
| Paramètres | non | aucun | chaque commande, avec des valeurs `Param` partagées |

R1. Un nœud est soit un groupe (sous-commandes), soit une feuille (handler et effet). Un groupe sans handler reste valide. Une feuille sans handler ou sans effet est refusée au montage.

R2. Une commande dont le rôle effectif est absent est refusée au montage (`ErrNoRole`). Le rôle effectif est celui du nœud, puis de sa famille, puis de la racine. Une famille native doit déclarer son rôle.

R3. Un enfant redéfinit ce qu'il veut dans les deux sens. Exemple de l'issue : `ui prefs set` passe en `Member` sous une famille `Viewer`.

R4. L'effet ne s'hérite pas. Une famille n'en a pas, donc `ui` ne peut pas dire « tout ce qui est dessous est une lecture ».

R5. Les accès des sessions se résolvent par le nœud, puis son parent, puis la racine.

R6. Une erreur de construction est une erreur de montage, jamais un `panic`. Le montage renvoie l'erreur, et le test de chaque arbre échoue en CI.

### Racines

Les défauts vivent sur deux racines, `contracts.Native` et `contracts.Plugin`. Aucune logique de montage ne porte de défaut en dur.

- `Native` : pas de rôle par défaut (R2), accès des sessions `SessionAsks`, accès du steward `SessionAll`. Une session ne lance que ce qui est déclaré, et l'opérateur tranche le reste.
- `Plugin` : rôle `Operator`, accès des sessions `SessionAll`, accès du steward `SessionAll`, accès obligatoire sur chaque feuille. Ce sont les valeurs qu'impose aujourd'hui `permits` : `contributed && def.plugins` vaut vrai pour `Owner`, `Operator`, `Agent` et `Steward`, et faux pour `Member` et `Viewer`. Le golden (§4) doit le confirmer.

### Rôle absent (`RoleNone`)

`RoleNone` (`core/internal/authz/authz.go:29`) n'est pas un rôle. C'est l'état d'une installation où aucun humain n'a de rôle dans la table (`RoleOf`, l.524). Ce qu'il fait aujourd'hui, mesuré dans le code :

- `authz.Decide` renvoie « permis » sans regarder le verbe (l.390).
- `authorize` (`core/host/authz.go:202`) refuse, pour un appelant qui n'est pas le socket local, les verbes `device`, `role`, `person` et `connection`, et les réponses aux approbations (`refuseWithoutRoles`, l.447, avec `refuseUnsafeAnswer`, l.468).
- `whoami` affiche « none » (`core/host/whoami.go:93`) et `mayWatchEvents` renvoie faux (`core/host/authz.go:539`).
- `Undeclared` (l.156) exclut `RoleNone`.

La règle est gardée telle quelle dans `authz.Decide`, décrite comme l'état « aucun humain n'a de rôle », et non comme une compatibilité. La phrase du commentaire actuel (« so an upgrade changes nothing for them ») justifie une compatibilité : elle disparaît avec le commentaire, qui ne doit pas rester dans le code.

### Verbes que les sessions lancent aujourd'hui (I1)

Ces trois verbes sont dans `agentVerbs` (l.236) : une session les lance sans demander. La table reproduit cette décision.

| Nœud | Rôle minimum | Sessions | Steward | Effet | Pourquoi |
|---|---|---|---|---|---|
| `approve ask` | `Member` | `SessionAll` | `SessionAll` | `Read` | `Writes` renvoie faux (l.647) ; l'opérateur répond ensuite |
| `env request` | `Member` | `SessionAll` | `SessionAll` | `Read` | idem ; non listé dans `stewardAsks` |
| `connection request` | `Member` | `SessionAll` | `SessionNever` | `Write` | agent exempté de `agentDenies` ; steward refusé, car `neverForSessions` porte `connection *` sans exemption |

`approve ask` et `env request` ne sont pas des effets distincts : ils ne changent rien eux-mêmes, donc `Read`. Le caractère « demande » est porté par l'opérateur qui répond, pas par l'effet.

### Connecteurs

Une opération de connecteur ne déclare pas de rôle. Elle déclare un `Effect` (`OperationSpec`). Le montage en dérive le nœud par une seule table (§2, « Passage de l'effet à la classe »), qui remplace `connectorPermits` et `isNeverForSessions`.

| Classe (`ConnectorClass`) | Rôle | Sessions | Steward | Vérification dans `authz.go` |
|---|---|---|---|---|
| Read | `Viewer` | `SessionReads` | `SessionAll` | `connectorPermits` : Owner, Operator, Viewer, Member, Agent, Steward |
| Propose | `Operator` | `SessionAll` | `SessionAll` | `connectorPermits` : Agent et Steward seuls, en plus de Owner et Operator |
| Send | `Operator` | `SessionAll` | `SessionAll` | idem |
| Ask | `Operator` | `SessionAsks` | `SessionAsks` | refusé pour Agent et Steward, escaladé par `Escalable` |
| OperatorOnly | `Operator` | `SessionNever` | `SessionNever` | `isNeverForSessions` vaut vrai pour cette classe |

`connectorPermits` autorise aussi `Owner` et `Operator` pour toute classe, ce que la table traduit par le rôle minimum `Operator` et le droit de l'opérateur.

Règle cachée à reproduire : `Request.class()` (`authz.go:147`) classe comme `OperatorOnly` toute commande contribuée au niveau `administrer`. Le montage d'un plugin dérive donc `Operator` et `SessionNever` de son accès `administrer`, une seule fois.

## 3. Clé d'aide et contrôle i18n

- La clé se déduit du chemin : `cli.help.cmd.` suivi des segments joints par `.`, avec `-` remplacé par `_`. Les clés existantes (`cli.help.cmd.agent.set_soul`) suivent cette forme.
- Le contrôle existe déjà. `core/clitext/clitext_test.go:33` (`TestEveryDeclaredKeyHasItsTextInEveryLanguage`) appelle `i18ntest.CheckDeclared` sur `declaredByName()`, qui couvre toutes les clés déclarées, `helpKeys()` compris, et vérifie que chaque texte a ses placeholders dans chaque langue. `TestEveryKeyFileIsDeclaredOnce` (l.37) vérifie qu'une clé n'est déclarée qu'une fois.
- Un seul mécanisme : le montage de l'arbre ajoute chaque clé dérivée à `declaredKeys()`, et le test existant la vérifie. Il n'y a pas de second test dans `core/cli`. À la suppression de `helpKeys()` (Hf), le test suit `declaredKeys()` sans être modifié.
- `i18ncheck` (`tools/i18ncheck/main.go:1`) est un autre sujet : il cherche des phrases écrites en dur dans le code des paquets de présentation. Son entrée est l'AST Go, et il ne lit ni clé ni catalogue. Il reste inchangé, car étendre un scanner de phrases pour y mettre des clés de catalogue mélangerait deux sujets.
- À supprimer quand la migration est finie : les constantes `CmdHelp*` et leurs entrées `: nil` dans `keys_help.go`, les entrées de commande des `keys_*.go`, les `cli.usage.group.*` remplacés par la famille. Les clés partagées (`cli.help.param.*`, `CmdParam*`) restent : une seule source par paramètre.
- Les `keys_*.go` portent aussi les noms de variables de chaque texte (`map[Key][]string`). Hors périmètre de #581, voir §8.

## 4. Lecture par authz

Les listes disparaissent. `authz.permits` lit le nœud du chemin, et le rôle ou la session décide. Pour un humain, la décision suit l'ordre des rôles :

- `Owner` : tout, sans règle supplémentaire.
- `Operator` : nœud de rôle au plus `Operator`. Ce rôle a les mêmes exceptions que `allowAll` aujourd'hui : `role *`, `device approve`, `vault *`, `settings set` et les écritures MCP sont refusés, et `role map` reste permis (exempt).
- `Member` : nœud de rôle au plus `Member`, ou nœud que la session lancerait seule (`Sessions` à `SessionAll`, ou `SessionReads` avec un effet `Read`). Cette seconde branche remplace la liste `agentVerbs` que `member` reprenait.
- `Viewer` : nœud de rôle au plus `Viewer`.

Pour une session :

- agent : `SessionAll`, ou `SessionReads` avec un effet `Read`, lancé. `SessionAsks` est escaladé à l'opérateur. `SessionNever` est refusé.
- steward : `Stewards` à `SessionAll` lancé. `Stewards` à `SessionAsks` est escaladé. `SessionNever` est refusé.

Fonctions qui dérivent du même nœud :

- `Escalable` (`authz.go:365`) : lit les accès des sessions et `isNeverForSessions`.
- `Writes` (`authz.go:647`) : lit l'effet, et plus `readWords`. Un verbe `Read` est une lecture ; `Write`, `Send` et `Admin` changent quelque chose.
- `Describe` (`authz.go:616`) : produit le texte des droits à partir de l'arbre (une seule source). Son texte change par construction à la PR qui le dérive ; il est donc couvert par un test de rendu écrit dans cette PR, pas par le golden.

### Golden (B2)

Le test d'équivalence contre une liste recopiée ne prouve rien, puisque la liste est l'oracle et la sortie du même code. Il est remplacé par un golden committé, produit par `master` avant tout changement de code d'autorisation.

- Contenu : pour chaque nœud monté, avec son chemin, `ReadOnly`, `Access` et `Contributed`, et pour chaque rôle (`""`, `owner`, `operator`, `member`, `viewer`, `agent`, `steward`), chaque valeur de `contributed` et chaque classe de connecteur (les six de `ConnectorClass`) : la sortie de `Decide` (permis et genre de refus), `Escalable`, `Writes` et `AgentRuns`. Les rôles de session (`agent`, `steward`) reçoivent les mêmes cas que les humains.
- Mesure : le total de nœuds est `len(Registry.Commands())` au démarrage de `master`, et il est écrit dans le golden.
- Production : un générateur sous `core/internal/authz` (fichier de test uniquement) écrit le golden sur `master`. La première PR de la série (H1) ne contient que ce générateur et ce fichier, rien d'autre. Un contrôle CI régénère le golden et exige un diff vide.
- Usage : H2 et chaque PR de famille relancent le même test sur le même fichier, qui ne doit pas être modifié. Une PR qui modifie le golden change une décision de sécurité et doit le dire dans son titre.
- `Describe` n'entre pas dans le golden (§4, plus haut).

`legacyNode(path)` est le pont entre les listes et l'arbre. Il est nécessaire de H2 à Hn, puisque les familles ne sont pas encore migrées, et il est supprimé en Hf. Il n'est plus l'oracle du test : le golden l'est.

## 5. Parseur unique et rendu unique

### Parseur

Garder `Registry.parse` (`core/cli/registry.go:407`), qui est déjà générique, comme seul parseur des verbes.

Basculer sur lui les `flag.NewFlagSet` de verbes :

- `core/host/worktree_cmd.go:77` (`worktree <sub>`) ;
- `core/host/vault_export_file.go:60` (`vault export`) ;
- `connector_cmd.go:156` (`<kind> add`) : fichier à la racine du dépôt, pas dans `core/host` ;
- `manage/setup.go:67`, `manage/setup_check.go:148`, `manage/manage.go:56` (`plugin`) : voir la note sur `runManageCmd` ci-dessous ;
- `service.go:51` et `:107` : voir la même note sur `runCommand`.

Garder `flag` pour les binaires d'amorçage, qui tournent avant le registre :

- `serve.go:82` (`serveWith`) et `serve.go:486` (`serveFlagSet`). Preuve : `runServe` (`serve.go:36`) lit `--config` par `scanFlag` avant `host.LoadConfig` ; `stateFlagPath` (l.447) lit `--state` avant que le registre existe. Le flag est donc la source des deux valeurs qui permettent de construire le registre. C'est la réponse à I5 : le serveur ne migre pas.
- `bridge.go:43`, `pluginhost.go:121` : routés par `runCommand` (`main.go:251`) avant le registre.
- `manage/lifecycle.go:23` (`update`) et `:130` (`install`) : routés par `runManageCmd` (`main.go:231`) avant le registre.
- `tools/contextab/main.go:99` et `tools/membench/config.go:135` : outils, hors périmètre.

Note sur `runManageCmd` et `runCommand` : `main.go` route des verbes avant le registre, par un `switch` sur le nom. C'est un second mécanisme de routage, que l'arbre remplace par la propriété « routage » du nœud (§2). Les verbes de `setup`, `plugin`, `update`, `install` et `service` ne passent pas par le registre aujourd'hui, et `plugin list`, `setup check`, `service *` figurent dans les listes d'authz. Savoir s'ils deviennent des nœuds de l'arbre est une décision ouverte (§8).

Boucles maison de parsing, localisées (chemins depuis la racine du dépôt) :

- `connect_cmd.go` : `parseConnectArgs` (l.106) et `applyConnectArg` (l.121) ;
- `usage_cmd.go` : `parseUsageArgs` (l.80), `usageFlagValue` (l.106), `applyUsageArg` (l.127) ;
- `health_cmd.go` : `parseHealthArgs` (l.188) ;
- `session_watch.go` : `parseWatchArgs` (l.85) et `watchOptions.set` (l.117) ;
- `serve.go` : `scanFlagIn` (l.496), qui relit les flags avant le registre (ci-dessus) ;
- `connector_cmd.go` : `parseConnectorAdd` (l.152), avec `flagPrefix` (l.27).

Hors périmètre, à ne pas confondre avec un parseur de verbes : `core/gitenv/gitenv.go` (options de `git` elles-mêmes), et `core/host/seed_command.go` (qui devine le binaire d'une ligne de commande de backend, `envCommandAt` l.130, sans verbes). Le « seed » de l'issue est le verbe `session seed` (`serve.go:376`, `core/host/vocab.go`).

Le fichier `core/host/connect_cmd.go` cité par l'issue n'existe pas : c'est `connect_cmd.go` à la racine.

Il n'existe pas de `case "--"` dans `core/internal/approval/human.go` ni ailleurs : l'affirmation de la version précédente était fausse.

### Rendu

- Une commande renvoie `contracts.DataResult(v)` ou `contracts.NoticeResult(n)`. Elle ne choisit jamais le format.
- `Input.JSON` (`command_api.go`) porte le `--json`. Un seul rendu (`cli.Render`, `core/cli/registry.go:256`) choisit JSON ou texte.
- Les 51 branches `if asJSON` disparaissent. Chaque famille le fait dans sa PR.
- `cli.Data(text, err)` (`core/cli/registry.go:573`) et `cli.Plain(res, err)` (l.645) renvoient des sorties déjà rendues. Ils sont supprimés en Hf avec les usages qui les appellent, car le rendu unique les remplace.

## 6. Forme exposée aux plugins

Ce qui change :

- `contracts.CommandSource` renvoie `[]CommandNode`, construits sous la racine `Plugin`. Le plugin ne donne pas son nom de famille : l'hôte monte ses nœuds sous le `Kind` de son manifeste. C'est déjà le cas (`contrib.go:33`).
- Une seule collision de montage, `Tree.Insert` (`core/cli`), remplace les quatre contrôles de §1, ligne 13, y compris `contributionClashError`.
- Une seule spec, `contracts.Spec` : chemin, texte rendu, paramètres, effet, accès, outil. Elle remplace `cli.Spec`, `commandSpecJSON` et les `spec` et `param` de `selftools`.

Ce qui ne change pas, et ce qui est précisé :

- Le plugin déclare ses droits (rôle minimum, accès, portée) dans sa déclaration Go, `CommandNode`, comme il déclare son handler. Cette déclaration est en process : `CollectCommands` la lit dans le même processus.
- Ce qui ne traverse pas le fil : `CommandRequest` (`Argv`, `Token`, `Lang`) et `CommandResponse` (`Protocol`, `Ok`, `Err`, `Code`, `Notice`, `Output`) ne portent ni le rôle effectif, ni la session appelante, ni une décision. Le plugin déclare, l'hôte décide. La décision d'autorisation reste côté hôte (une seule source : l'arbre de l'hôte).

Déclarer sa famille : il n'en déclare pas. Son `Kind` de manifeste est sa famille, imposée par l'hôte. Ce choix évite qu'un plugin prenne le nom d'un autre, et il garde le mécanisme déjà en place.

Fenêtre de coordination (I10) : `herrscher-contracts` change `CommandSource` de `[]Cmd` vers `[]CommandNode` dans un seul tag, qui casse les plugins compilés contre l'ancien. Il n'y a pas d'adaptateur de compatibilité. L'ordre est : (1) tag de `herrscher-contracts` avec le nouveau `CommandSource` ; (2) tags des dépôts de plugins compilés contre ce tag ; (3) la PR Hp de herrscher, qui relève `go.mod` vers les deux et supprime l'ancien `CommandSource` dans le même merge. `master` reste sur l'ancien tag jusqu'à Hp. Aucun plugin n'est tagué contre un contrat qui n'a pas encore été publié.

## 7. Découpage en PR

Chaque PR se fusionne seule, avec ses tests. Le référencement reste `Part of #581` jusqu'à la dernière.

| PR | Dépôt | Contenu | Condition |
|---|---|---|---|
| C1 | herrscher-contracts | types `Role` et `SessionAccess`, nœuds `Family`, `Command`, `Sub`, `Definition`, racines `Native` et `Plugin`, erreurs de montage, `Role.Levels()`, `contracts.Spec`, tests R1 à R6 et profondeur trois. `contracts.New` reste en place. `Effect` est réutilisé, rien ne lui est ajouté | tag vérifié libre avant publication (les tags sont pris par d'autres sessions) |
| H1 | herrscher | golden (§4) produit par `master`, sans aucun autre changement ; mesure du total de nœuds ; aucun `go.mod` modifié | le golden est régénéré en CI sur `master` avec un diff vide |
| H2 | herrscher | bascule de `go.mod` sur C1 ; `legacyNode(path)` dans `authz` (pont, supprimé en Hf) ; `authz` lit l'arbre à la place des listes | golden vert, sans modification du fichier ni changement de décision |
| H3 à Hn | herrscher | une PR par famille (ordre ci-dessous) : la famille déclare ses nœuds, retire ses verbes des listes, retire ses `CmdHelp*`, passe son `asJSON` au rendu unique, et passe son parseur par `Registry.parse` | un test interdit qu'un chemin soit à la fois dans une liste et dans l'arbre ; les clés dérivées égalent les clés existantes |
| Hc | herrscher | familles de connecteur (générées par `connector_cmd.go`, `connector_add_cmd.go`, `connector_proposals.go`) | après les familles natives |
| I8 | herrscher | refus des plugins sans accès, y compris pour le propriétaire (aujourd'hui `Undeclared` refuse tout sauf `Owner`) | une PR à part, après H2 : c'est un changement de décision, il ne se mélange pas aux migrations |
| Hp | herrscher et dépôts de plugins | `CommandSource` renvoie `CommandNode` ; migration des plugins ; `Tree.Insert` remplace les contrôles de collision | fenêtre de coordination de §6 |
| Hf | herrscher | suppression : listes d'authz (`viewerVerbs`, `memberVerbs`, `memberConnectionVerbs`, `agentVerbs`, `agentDenies`, `neverForSessions`, `stewardAsks`, `roleMapVerbs`, `mcpWrites`, `sessionLifecycleVerbs`), `definitionOf` et `legacyNode` ; `sessionArgs`, `notASessionArgs`, `forwardedLocally`, `daemonOnly`, `stateLockedLocally`, `daemonOwned`, `memoryOpenFamilies` ; `usageKeys` (`core/cli` et `core/clitext`), `cli.usage.group.*` ; les constantes `CmdHelp*`, `helpKeys()` et les entrées de commande des `keys_*.go` ; `Registry.Commands()` à plat ; `Cmd.ReadOnly`, `Cmd.Access`, `Cmd.UIReach` et les méthodes du `Builder` remplacées ; `contracts.New` ; `MarkSecret`, `MarkCredentialURL`, `MarkCommand`, `MarkTool` ; `Overlap`, `Families` ; `cli.Spec`, `commandSpecJSON`, `selftools.spec` et `param` ; `cli.Data` et `cli.Plain` ; `readWords` ; `connectorPermits` et `isNeverForSessions` ; `freeVerbs`, `addContributedVerbs`, `setAsideConnectorKinds` et les quatre erreurs de collision ; `main.go` `runManageCmd` et `runCommand` pour les verbes routés par nom | un test « aucune référence restante » : une recherche sur les noms supprimés doit être vide |

Ordre des familles natives (H3 à Hn), du risque le plus bas au plus haut. Les 28 familles de §1 y figurent toutes :

1. Basses : `ui`, `health`, `whoami`, `commands`, `usage`, `skill`, `models`, `routes`, `worktree`, `project`, `memory`, `set`.
2. Droits forts : `env`, `config`, `settings`, `service`, `schedule`, `mcp`, `host`, `person`, `role`, `device`, `vault`, `approve`, `org`, `connection`.
3. En dernier, parce qu'ils portent la plus grande part des verbes d'agent : `session`, `agent`.

Puis `Hc` (familles de connecteur).

Le parseur et le rendu se font dans les mêmes PR de famille, pas à part.

## 8. Décisions à valider

1. Accès obligatoire pour les natives ? Recommandation : non, comme aujourd'hui. Il est obligatoire pour les plugins. `Undeclared` (l.156) refuse aujourd'hui tout plugin sans accès sauf à son propriétaire. Le refus pour le propriétaire est la PR I8, séparée, après H2.
2. Défauts des racines : reproduire l'existant (§2). Le golden fait foi, pas ce document.
3. Binaires d'amorçage sur `flag` : oui pour `serve`, `bridge`, `plugin-host`, `update`, `install` (preuves en §5). Ouvert pour `setup`, `plugin`, `service` : ils sont routés hors registre (`main.go:231`, `:273`) mais figurent dans les listes d'authz. Décision à prendre avant leur migration.
4. Effets : `contracts.Effect` tel quel (quatre valeurs). Pas de `Request` ni de type nouveau. `approve ask` et `env request` sont `Read` ; « l'opérateur tranche » est un accès de session (`SessionAsks`). Changement par rapport à la version précédente de ce document.
5. `Role` déplacé dans `herrscher-contracts`, en `uint8`. `Access` y est déjà. Recommandation : oui, car un plugin doit pouvoir déclarer un rôle.
6. Contrôle de l'arbre : étendre `TestEveryDeclaredKeyHasItsTextInEveryLanguage` (§3). `i18ncheck` reste un autre sujet, inchangé.
7. Les `keys_*.go` (placeholders des textes) restent. Hors périmètre de #581 : ces clés portent les noms de variables du texte, déclarés aussi pour des textes qui ne sont pas des commandes (`keys_tool.go`, `keys_forge.go`). Les supprimer demande un générateur à partir des locales. C'est un autre chantier, à ouvrir séparément.
8. `RoleNone` : règle de `authz.Decide` pour l'état « aucun humain n'a de rôle », décrite comme telle (§2). Elle n'est pas une compatibilité, mais la justification actuelle, qui en est une, disparaît avec le commentaire.
9. Ordre des familles (§7) : recommandation retenue, à relire par Shan.
10. Groupe et feuille : pas de séparation par les types. R1 est une erreur de montage (R6), pour la raison donnée en §2.

## 9. Ce qui est vérifié et ce qui ne l'est pas

Vérifié, en lisant les fichiers cités :

- `herrscher-contracts` v0.84.0 (clone frais du tag) : `command_api.go`, `ui_reach.go`, `result.go`, `access.go`, `connector.go` (`Effect`, `OperationSpec`), `registry.go` (`CommandSource`), `protocol/protocol.go` (`CommandRequest`, `CommandResponse`). Il n'existe ni `Role`, ni `Definition`, ni `Family`, ni `Command`, ni `Sub`, ni `Spec`.
- Herrscher `master` : `core/internal/authz/authz.go` (listes, `permits`, `Decide`, `Escalable`, `Writes`, `AgentRuns`, `RoleNone`, `Request.class`, `connectorPermits`, `Describe`), `core/cli/registry.go`, `core/host/contrib.go`, `core/host/cli.go`, `core/host/connector_host.go`, `core/host/connector_cmd.go` (dérivation de la classe), `core/host/authz.go`, `core/host/operator.go`, `core/host/memory_cmd.go`, `core/clitext/clitext_test.go` (test de catalogue existant), `main.go` (routage hors registre), `serve.go` (flags avant registre).
- Décomptes : `contracts.New` (190 hors tests, 47 fichiers, 45 dans `core/host`), `flag.NewFlagSet` (16), littéraux de familles (28), `agentVerbs` (48), `viewerVerbs` (48), `keys_*.go` de production (46).

Non vérifié :

- Le total exact de commandes au runtime : à mesurer en H1.
- Les clés dérivées de toutes les familles : contrôlées par le test de catalogue, pas encore exécuté sur les clés dérivées.
- Le comportement des plugins externes : leurs dépôts sont séparés et n'ont pas été lus.
- Les 51 branches JSON : décompte `git grep` non re-mesuré.
- La décision de routage de `setup`, `plugin` et `service` (§5, §8.3) : elle dépend de leur place dans l'arbre, à décider.
