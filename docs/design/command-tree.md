# Arbre de commandes : conception

Conception de l'issue #581. Le document tranche les points ouverts. Il ne contient pas de code de production.

Référence : `master` à `d52503250`. Contrats : `herrscher-contracts` v0.84.0, la version que herrscher consomme (`go.mod`).

## 0. Ce que la base contient

- `herrscher-contracts` v0.84.0 ne contient que `Cmd`, `Param`, `Input`, `Result` et un `Builder` (`command_api.go`, `contracts.New(path...)`). Il n'existe ni `Definition`, ni `Family`, ni `Command`, ni `Sub`. Le contrat est donc à créer, pas à étendre.
- Les commandes contribuées par les plugins passent par `contracts.CommandSource` (`Commands() []Cmd`, `registry.go:70`). `core/host/contrib.go:33` (`CollectCommands`) les collecte en process et impose le préfixe `Kind`. Le plugin ne choisit donc pas sa famille.
- Le protocole de commande (`protocol/protocol.go:17-30`) ne transporte que l'argv en entrée et un texte en sortie. La spec ne traverse pas ce fil : elle n'est exposée qu'à l'interface (`ui contributions`, `ui catalog`).

## 1. Inventaire

Les décomptes viennent de `git grep` sur `master`. Ils n'ont pas été mesurés à l'exécution du registre.

| # | Où | Ce qui est écrit | Copie de quoi |
|---|---|---|---|
| 1 | `contracts.New` : 190 occurrences hors tests, 47 fichiers (45 dans `core/host`) | chemin, texte, paramètres, handler | déclaration à remplacer par l'arbre |
| 2 | `core/clitext/keys_help.go` : constantes `CmdHelp*` et `helpKeys()` (l.307), entrées `: nil` | clé d'aide de chaque commande | clé dérivable du chemin |
| 3 | `core/clitext/keys_*.go` : 49 fichiers | placeholders de chaque texte (`map[Key][]string`) | hors périmètre de la première étape (§3) |
| 4 | `core/clitext/locales/en.json` et `fr.json` : environ 200 clés `cli.help.cmd.*` chacun | textes | une entrée par nœud, vérifiée par test |
| 5 | `core/internal/authz/authz.go` : `viewerVerbs` (l.283, environ 48 verbes), `memberVerbs` (l.301), `memberConnectionVerbs` (l.305), `agentVerbs` (environ 49), `agentDenies` (environ 35), `neverForSessions` (l.326, environ 20), `stewardAsks` (l.345, 14), `roleMapVerbs`, `mcpWrites` | droits par rôle, écrits en chaînes | le droit d'une commande vit hors de sa déclaration |
| 6 | `authz.go` : `definitionOf` (allow, deny, exempt par rôle), `readWords` (l.639) utilisé par `Writes` | lecture ou écriture devinée sur le dernier mot du verbe (`list`, `show`, `get`...) | `Reads()` existe déjà : deux sources pour le même fait |
| 7 | `core/cli/registry.go` : `MarkSecret`, `MarkCredentialURL`, `MarkCommand` (l.77-89), `MarkTool` (l.95), `Families` (l.213), `Overlap` (l.56) ; `core/host/cli.go:215-225` (`newRegistry`) | paramètres secrets, paramètres-commande, outil d'agent, familles réservées | faits par paramètre rangés à part, indexés par chemin |
| 8 | `core/cli/usage.go` (`usageKeys`) et `cli.usage.group.*` dans les locales | regroupement de l'aide | à dériver de la famille |
| 9 | `contracts/ui_reach.go` (`UIReach`, quatre modes), 11 appels `Reach(` ; `core/host/ui_apps.go:398` modifie la portée à l'exécution | portée pour les interfaces de plugin (#471) | propriété du nœud, héritée |
| 10 | `cli.Spec` (`core/cli/registry.go:464`), `commandSpecJSON` (`core/host/memory_cmd.go:353`), `spec` et `param` de `core/selftools/catalog.go` (l.96 et l.103) | la même spec de commande, trois fois | un seul type dans contracts |
| 11 | branches JSON : 51 dans `core/` hors tests | choix du format par chaque commande | un résultat typé et un seul rendu. `contracts.Data(text)` (`registry.go:573`) renvoie du texte déjà rendu |
| 12 | parseurs : `Registry.parse` (`core/cli/registry.go:407`) pour les commandes, 16 `flag.NewFlagSet` (dont 2 dans `tools/`) | deux parseurs | un seul parseur (§5) |
| 13 | collisions de plugins : `addContributedVerbs`, `setAsideConnectorKinds`, `freeVerbs` (`core/host/connector_host.go`), `pluginKindReservedError`, `pluginPathOverlapError`, `verbTakenError` | trois contrôles de collision | un seul `Insert` de l'arbre |
| 14 | `Registry.Commands()` (`registry.go:654`), lu à plat par `core/host/ui_cmd.go:55,62` | liste à plat des commandes | parcours de l'arbre |

Comptes :

- Commandes natives : 190 déclarations littérales, plus les commandes générées (`core/host/connector_cmd.go` par connecteur, `ModelsCommands` à `core/host/models_cmd.go:126`). Le total exact est `len(Registry.Commands())` après démarrage. Le test de la PR H1 (§7) l'affiche.
- Commandes contribuées : elles vivent dans les dépôts des plugins. Leur nombre ne se mesure pas dans ce dépôt.

Exemple qui montre le problème : `ui prefs get` est un verbe de lecture (`viewerVerbs`), mais une session ne le lance jamais (`neverForSessions`, motif `ui prefs *`). Sa lecture ne dit donc rien de son accès aux sessions. Ces deux faits doivent être déclarés, pas déduits.

Note : la boucle maison `case "--"` ne se trouve que dans `core/internal/approval/human.go`. Les boucles de `connect_cmd.go`, `connector_cmd.go`, `usage_cmd.go` et `seed_command.go` parsent donc autrement. Leur forme reste à identifier en PR H1.

## 2. Types et règles d'héritage

### Types

Tous les types fermés sont dans `herrscher-contracts`, sous forme de types entiers avec leurs constantes. La valeur zéro est invalide.

```go
type Role uint8          // Viewer, Member, Operator, Owner
type SessionAccess uint8 // SessionAll, SessionReads, SessionAsks, SessionNever
type Effect uint8        // Read, Write, Request
```

- `Role` remplace `authz.Role`, qui est aujourd'hui une chaîne dans herrscher. Les rôles `RoleNone`, `RoleAgent` et `RoleSteward` ne sont pas des rôles de nœud : `RoleNone` reste un garde-fou d'`authz.Decide`, et les sessions sont décrites par `SessionAccess`.
- `SessionAccess` décrit ce qu'une session fait d'un nœud : `SessionAll` (elle lance le verbe, lecture ou écriture), `SessionReads` (elle ne lance que les lectures), `SessionAsks` (elle le remet à l'opérateur), `SessionNever` (refusé, même avec accord).
- `Effect` dit ce que fait une feuille : `Read` ne change rien, `Write` change quelque chose, `Request` ne change rien en direct et laisse l'opérateur trancher (`approve ask`, `env request`).
- `Access` (ressource et niveau) existe déjà dans `access.go`. `Param` gagne `Secret` et sa nature (`command`, `subject`, `credential URL`), qui remplacent les tables `Mark*`.

### Les trois niveaux

Un seul type de base, `Definition`, porte les propriétés. Trois types de nœud l'enveloppent, et chacun n'expose que les méthodes de son niveau. La profondeur de trois est donc imposée par le type : `SubNode` n'a pas de méthode `Subcommands`.

```go
type FamilyNode struct{ def Definition; name string; commands []CommandNode }
type CommandNode struct{ def Definition; name string; subs []SubNode }
type SubNode struct{ def Definition; name string }

func Family(name string) FamilyNode
func Command(name string) CommandNode
func Sub(name string) SubNode
```

`Reads()` et `Writes()` n'existent que sur `CommandNode` et `SubNode`. Une famille ne peut donc pas porter d'effet.

### Règles

| Propriété | Hérite | Défaut | Déclarée par |
|---|---|---|---|
| Rôle minimum | oui, surchargeable à tout niveau | aucun : une famille native sans rôle ne se monte pas | famille (obligatoire) |
| Accès des sessions (`Agents`) | oui | racine native `SessionAsks` ; racine plugin `SessionAll` | famille ou nœud |
| Accès du steward (`Stewards`) | oui | racine native `SessionAll` ; racine plugin `SessionAll` | famille ou nœud |
| Effet (`Reads`, `Writes`, `Requests`) | non | aucun | chaque feuille (obligatoire) |
| Handler (`Run`) | non | aucun | feuille seule |
| Accès (ressource, niveau) | oui, en bloc | absent pour les natives ; obligatoire pour les plugins | famille ou feuille |
| Portée (`Reach`) | oui | le plugin propriétaire seul (valeur zéro) | famille ou nœud |
| Outil d'agent (`Tool`) | oui | faux | famille ou nœud |
| Paramètres | non | aucun | chaque commande, avec des valeurs `Param` partagées |

R1. Un nœud est soit un groupe (famille, ou commande avec sous-commandes), soit une feuille (handler et effet). Un groupe sans handler reste valide. Une feuille sans handler ou sans effet est refusée.

R2. Une commande dont le rôle effectif est absent est refusée au montage (`ErrNoRole`). Le rôle effectif est celui du nœud, puis de sa famille, puis de la racine. Une famille native doit déclarer son rôle. C'est le sens de « une commande ne peut pas exister sans rôle ».

R3. Un enfant redéfinit ce qu'il veut dans les deux sens. Exemple de l'issue : `ui prefs set` passe en `Member` sous une famille `Viewer`.

R4. L'effet ne s'hérite pas. Une famille ne l'a pas, donc `ui` ne peut pas dire « tout ce qui est dessous est lecture ».

R5. Les accès des sessions se résolvent par le nœud, puis son parent, puis la racine.

R6. Une erreur de construction est une erreur de montage, jamais un `panic`. Le montage renvoie l'erreur et le test de chaque arbre échoue en CI.

### Racines

Les défauts vivent sur deux racines, `contracts.Native` et `contracts.Plugin`. Aucune logique de montage ne porte de défaut en dur.

- `Native` : pas de rôle par défaut (R2), accès des sessions `SessionAsks`, accès du steward `SessionAll`. Une session ne lance que ce qui est déclaré, et l'opérateur tranche le reste.
- `Plugin` : rôle `Operator`, accès des sessions `SessionAll`, accès du steward `SessionAll`, accès obligatoire sur chaque feuille. Ce sont les valeurs actuelles pour les contribués, qui passent par `plugins: true` dans `definitionOf`. Le test d'équivalence doit le confirmer (§4).

### Commandes des connecteurs

Une opération de connecteur ne déclare pas de rôle. Elle déclare un `Effect` (`OperationSpec`, `connector.go:87`). Le montage en dérive le nœud par une seule table, qui remplace `connectorPermits` et `isNeverForSessions` :

| Classe (`ConnectorClass`) | Rôle | Sessions | Steward | Vérification dans `authz.go` |
|---|---|---|---|---|
| Read | `Viewer` | `SessionReads` | `SessionAll` | `connectorPermits` : viewer, member, agent, steward autorisés |
| Propose | `Operator` | `SessionAll` | `SessionAll` | `connectorPermits` : agent et steward seuls |
| Send | `Operator` | `SessionAll` | `SessionAll` | idem |
| Ask | `Operator` | `SessionAsks` | `SessionAsks` | refusé pour agent et steward, pas `isNeverForSessions` donc escalable |
| OperatorOnly | `Operator` | `SessionNever` | `SessionNever` | `isNeverForSessions` vaut vrai pour cette classe |

Règle cachée à reproduire : `Request.class()` (`authz.go:~150`) classe comme `OperatorOnly` toute commande contribuée au niveau `administrer`. Le montage d'un plugin dérive donc `Role Operator` et `SessionNever` de son accès `administrer`, une seule fois.

## 3. Clé d'aide et contrôle i18n

- La clé se déduit du chemin : `cli.help.cmd.` suivi des segments joints par `.`, avec `-` remplacé par `_`. Les clés existantes (`cli.help.cmd.agent.set_soul`) suivent cette forme. Le test de PR H1 vérifie chaque famille : un seul écart fait échouer la PR.
- Une valeur `Param` est déclarée une fois et réutilisée par toutes les commandes qui la portent. Les clés `CmdParam*` partagées (`cli.help.param.agent.name`) gardent donc une seule source (loi 1).
- `i18ncheck` ne parcourt pas l'arbre. Il scanne les phrases affichées dans les paquets de présentation (`tools/i18ncheck/main.go`). Le contrôle des nœuds est donc un test dans `core/cli`. Il parcourt l'arbre et échoue si une clé manque dans `en.json` ou `fr.json`, ou si les placeholders d'un texte ne correspondent pas à ceux de sa clé.
- À supprimer quand la migration est finie : les constantes `CmdHelp*` et leurs entrées `: nil` de `keys_help.go`, les entrées de commande des `keys_*.go`, et les `cli.usage.group.*` remplacés par la famille.
- Les `keys_*.go` portent aussi les noms de variables de chaque texte (`map[Key][]string`). Ce fait n'est pas une copie de la déclaration. Il reste en place, et sa dérivation est une question ouverte (§8).

## 4. Lecture par authz

Les listes disparaissent. `authz.permits` lit le nœud du chemin, et le rôle ou la session décide. Pour un humain, la décision suit l'ordre des rôles :

- `Owner` : tout, sans règle supplémentaire.
- `Operator` : nœud de rôle au plus `Operator`.
- `Member` : nœud de rôle au plus `Member`, ou nœud que la session lancerait seule (accès `SessionAll`, ou `SessionReads` avec un effet `Read`). Cette seconde branche remplace la liste `agentVerbs` que `member` reprenait. Le membre ne reçoit donc que ce qu'une session obtient sans demander.
- `Viewer` : nœud de rôle au plus `Viewer`.

Pour une session :

- agent : `SessionAll`, ou `SessionReads` avec un effet `Read`, lancé. `SessionAsks` est escaladé à l'opérateur. `SessionNever` est refusé.
- steward : `SessionAll` lancé. `SessionAsks` est escaladé. `SessionNever` est refusé.

Le rôle `Operator` garde la même forme que `allowAll` moins les deny : les nœuds `Owner` sont exactement `role *`, `device approve`, `vault *`, `settings set` et les écritures MCP, et les nœuds `role map` restent `Operator` malgré leur famille (ce que fait l'exempt).

Trois fonctions dérivent du même nœud et doivent rester à l'équivalence :

- `Escalable` (`authz.go:~365`) : déjà dérivé de `permits` et de `isNeverForSessions`. Il lit les accès des sessions.
- `Writes` (`authz.go:647`) : lit l'effet, plus de `readWords`.
- `Describe` (`authz.go:616`) : produit le texte des droits à partir des listes. Il doit être dérivé de l'arbre (loi 5), sinon le texte reste une copie.

Test d'équivalence, écrit en PR H1 avant tout passage à l'arbre :

- Parcourir chaque nœud monté, pour chaque rôle (owner, operator, member, viewer, agent, steward), avec et sans `contributed`, et pour chaque classe de connecteur.
- Comparer `Decide`, `Escalable`, `Writes` et `AgentRuns` entre les listes et l'arbre.
- Les wildcards (`ui prefs *`, `role *`, `set *`, `service *`...) ne concernent que les nœuds montés sous leur famille. Le test liste ces nœuds pour chaque wildcard et prouve qu'il ne reste aucun verbe non monté à protéger.
- Une comparaison verte est la condition de la bascule. Elle reste en place jusqu'à la suppression des listes.

## 5. Parseur unique et rendu unique

Parseur :

- Garder `Registry.parse` (`core/cli/registry.go:407`), qui est déjà générique. C'est le seul parseur des commandes.
- Basculer sur lui les `flag.NewFlagSet` de verbes : `core/host/worktree_cmd.go:77` (`worktree <sub>`), `core/host/vault_export_file.go:60`, `core/host/connector_cmd.go:156` (`<kind> add`), `manage/setup.go:67`, `manage/setup_check.go:148`, `manage/manage.go:56` (`plugin`), `service.go:51` et `:107`.
- Garder `flag` pour les binaires d'amorçage : `serve.go:82` et `:487`, `bridge.go:43`, `pluginhost.go:121`, `manage/lifecycle.go:23` (`update`) et `:130` (`install`). Ils tournent avant ou hors du registre, donc sans arbre à interroger. Les outils de `tools/` restent hors périmètre. C'est une décision à confirmer (§8).
- Les boucles maison de `connect_cmd.go`, `connector_cmd.go`, `usage_cmd.go` et `seed_command.go` sont à localiser en PR H1 (§1).

Rendu :

- Une commande renvoie `contracts.DataResult(v)` ou `NoticeResult`. Elle ne choisit jamais le format.
- `--json` est déjà lu dans `Input.JSON`. Un seul rendu (`cli.Render`, `registry.go:256`) choisit JSON ou texte.
- Les 51 branches `if asJSON` disparaissent. Chaque famille le fait dans sa PR de migration.
- `contracts.Data(text)` (`registry.go:573`) et `Plain` (`registry.go:645`) sont des sorties déjà rendues. Elles deviennent des données typées.

## 6. Forme exposée aux plugins

Ce qui change :

- `contracts.CommandSource` renvoie `[]CommandNode`, construits sous la racine `Plugin`. Le plugin ne donne pas son nom de famille : l'hôte monte ses nœuds sous le `Kind` de son manifeste. C'est déjà le cas aujourd'hui (`contrib.go:33`), et la règle est conservée.
- Une seule collision de montage, `Tree.Insert`, remplace les trois contrôles actuels (`pluginKindReservedError`, `pluginPathOverlapError`, `verbTakenError`, §1 ligne 13).
- Une seule spec, `contracts.Spec` : chemin, texte rendu, paramètres, effet, accès, outil. Elle remplace `cli.Spec`, `commandSpecJSON` et le `spec` de `selftools`.

Ce qui ne change pas :

- Le fil de commande ne porte que l'argv et la réponse. Le plugin ne voit jamais son rôle, ses accès ni sa portée. Ces droits restent côté hôte (lois 2 et 7). `Spec` n'en contient pas non plus.

Déclarer sa famille, pour un plugin : il n'en déclare pas. Son `Kind` de manifeste est sa famille, imposée par l'hôte. Ce choix évite qu'un plugin prenne le nom d'un autre, et il garde le mécanisme déjà en place.

## 7. Découpage en PR

Chaque PR se fusionne seule, avec ses tests. Le référencement reste `Part of #581` jusqu'à la dernière.

| PR | Dépôt | Contenu | Condition |
|---|---|---|---|
| C1 | herrscher-contracts | types (§2), builders, erreurs de montage, `Role.Levels()`, `Spec`, tests R1 à R6 et profondeur trois. `contracts.New` reste en place | tag vérifié libre avant publication (les tags sont pris par d'autres sessions) |
| H1 | herrscher | bascule de `go.mod` sur la version de C1 ; adaptateur `legacyNode(path)` qui produit un nœud depuis les listes actuelles (vit dans `authz`, supprimé en Hf) ; test d'équivalence (§4) ; mesure du total de commandes | test vert, sans changement de décision |
| H2 | herrscher | `authz` lit l'arbre à la place des listes | équivalence verte, rien d'autre |
| H3 à Hn | herrscher | migration famille par famille : chaque famille déclare ses nœuds, retire ses verbes des listes, retire ses constantes `CmdHelp*`, et passe son `asJSON` au rendu unique | un test interdit qu'un chemin soit à la fois dans une liste et dans l'arbre ; les clés dérivées égalent les clés existantes |
| Hp | herrscher et dépôts de plugins | `CommandSource` renvoie `CommandNode` ; migration des plugins ; `Insert` remplace les contrôles de collision | coordination avec les dépôts de plugins, aucun utilisateur à préserver |
| Hf | herrscher | suppression : listes, adaptateur `legacyNode`, `contracts.New`, `Mark*`, `cli.Spec`, `commandSpecJSON`, `selftools.spec`, `readWords`, `keys_help.go` | aucune référence restante (test) |

Ordre dans le détail : les familles basses en risque d'abord (`ui`, `health`, `whoami`, `commands`, `usage`, `skill`, `models`), les familles à droits forts ensuite (`role`, `device`, `vault`, `approve`, `org`, `connection`), `session` et `agent` en dernier, parce qu'ils portent la plus grande part des verbes d'agent.

Le parseur et le rendu se font dans les mêmes PR de famille, pas à part.

## 8. Décisions à valider

1. Accès obligatoire pour les natives ? Recommandation : non. Il reste optionnel comme aujourd'hui. Il est obligatoire pour les plugins, où `Undeclared` le refuse à tout sauf au propriétaire. Le montage refusera désormais ces plugins, y compris pour le propriétaire : c'est un changement de comportement assumé.
2. Défauts des racines : reproduire l'existant (§2). Le test d'équivalence fait foi, pas ce document.
3. Binaires d'amorçage sur `flag` (§5). Recommandation : oui.
4. Trois effets (`Read`, `Write`, `Request`). Recommandation : oui, car `approve ask` et `env request` ne sont ni des lectures ni des écritures.
5. `Role` et `Access` déplacés dans `herrscher-contracts`. Recommandation : oui, car un plugin doit pouvoir les déclarer.
6. Contrôle de l'arbre : test dans `core/cli`, et `i18ncheck` inchangé. Alternative : étendre `i18ncheck`. Recommandation : le test.
7. Les `keys_*.go` (placeholders des textes) restent. Les supprimer demande un générateur à partir des locales ; c'est une étape ultérieure.
8. Repli de `RoleNone` : garde-fou de `authz.Decide`, hors de l'arbre. Une install sans rôles configurés garde son comportement.

## 9. Ce qui est vérifié et ce qui ne l'est pas

Vérifié, en lisant les fichiers cités :

- `herrscher-contracts` v0.84.0 : `command_api.go`, `ui_reach.go`, `result.go`, `access.go`, `connector.go` (`OperationSpec`, `Effect`), `registry.go` (`CommandSource`, `GatewaySet`), `protocol/protocol.go`.
- Herrscher `master` : `core/internal/authz/authz.go` (listes et `permits`), `core/cli/registry.go`, `core/cli/usage.go`, `core/host/contrib.go`, `core/host/cli.go`, `core/host/connector_host.go`, `core/selftools/catalog.go`, `core/host/memory_cmd.go`.
- Les décomptes de `contracts.New` (190 hors tests, 47 fichiers), de `flag.NewFlagSet` (16) et de branches JSON (51) viennent de `git grep` sur `master`.

Non vérifié :

- Le total exact de commandes au runtime : à mesurer en PR H1.
- Les clés dérivées de toutes les familles : contrôlé par le test de H1, pas encore exécuté.
- Les boucles maison de parsing (§1, §5) : à localiser.
- Le comportement des plugins externes : leurs dépôts sont séparés et n'ont pas été lus.
- Les compteurs de listes d'authz (environ 48, 49, 35, 20) sont des décomptes lus à la main sur le fichier. Le test de H1 les confirme.

Écart avec le brief : celui-ci supposait `Definition`, `Family`, `Command` et `Sub` présents dans `herrscher-contracts`. Ils sont absents en v0.84.0. La v0.66.1 du clone local est antérieure et n'a pas été utilisée.
