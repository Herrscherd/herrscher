# Arbre de commandes : famille, commande, sous-commande

Document de conception pour la première case de l'issue #581 (« API de commandes : un arbre famille, commande, sous-commande qui porte droits, textes et portée »). Il ne contient aucun code. Il fixe l'état actuel, le type partagé, la manière dont l'autorisation lit l'arbre, la clé d'aide, la forme exposée aux plugins, puis le découpage en PR. Les décisions qui demandent un arbitrage sont regroupées en fin de document (section 8).

Référence de version : `go.mod` pointe `github.com/Herrscherd/herrscher-contracts v0.84.0`. La dernière étiquette publiée est `v0.85.0`, et le fichier `command_api.go` est identique dans les deux (même empreinte de blob `a8fd453f`). Toutes les mesures de la section 1 portent sur `origin/master` et sur ce module en v0.84.0.

## 1. État actuel

### 1.1 Le contrat figé (herrscher-contracts v0.84.0)

`command_api.go` déclare le seul concept de commande que la plateforme expose :

- `Cmd` porte `Path`, `Params`, `Help` (une clé de catalogue), `Run`, `ReadOnly`, `Access` et `UIReach`. Il n'y a ni rôle minimum, ni accès des sessions d'agent, ni parent, ni enfants.
- Le `Builder` ne propose que `New(path...)`, `Help(key)`, `Param`, `ValueParam`, `Access(resource, level)`, `Reads()`, `Reach(reach)` et `Do(fn)`.
- Les noms `Family`, `Command`, `Sub`, `Definition`, `Role`, `Agents`, `AgentsRead`, `AgentsNever`, `Run` et `Member` n'existent pas dans cette version. L'exemple de l'issue utilise une API qui n'est pas encore écrite : la forme réelle est `Do` pour le handler, et aucun rôle n'est déclarable.

Deux autres types du même module décrivent déjà des droits :

- `access.go` : `Resource` (`connexion`, `dossier`) et `Level` (`lire`, `écrire`, `envoyer`, `administrer`). `Access` n'est pas un accès d'agent : c'est la ressource touchée et le niveau atteint.
- `ui_reach.go` : `UIReach` vaut « le plugin propriétaire seul » par défaut (valeur zéro, `uiReachOwn`), ou `UIReachAll`, `UIReachPlugins(kinds...)` et `UIReachNone`. Le contrôle des interfaces de plugin se fait dans `ui_validate.go`, `CheckVerbs` (lignes 569 à 591), qui renvoie `ErrUIReach`.
- `connector.go:87` : `OperationSpec` est une quatrième déclaration parallèle pour les opérations de connecteur (`Name`, `Help`, `Resource`, `Effect`, `Params`, `Proposable`, etc.). Son `Access()` dérive la même `Access` à partir de l'effet. Ce modèle ne passe pas par `Cmd`.

### 1.2 Les déclarations côté herrscher

- 199 appels `contracts.New(` hors tests, répartis dans 47 fichiers (recherche textuelle sur `origin/master`). Exemples : `core/host/ui_cmd.go:75` à `:77` (`ui prefs get`, `set`, `reset`), `core/host/connection_cmd.go:290`.
- La clé d'aide est une constante écrite à la main : 110 constantes `CmdHelp*` et 190 constantes `CmdParam*` dans `core/clitext/keys_help.go`, et 292 entrées `nil` dans `helpKeys()` (ligne 307) qui les déclarent au catalogue.
- Les textes sont dans `core/clitext/locales/en.json` et `fr.json`, 517 lignes `cli.help` dans chacun.
- 156 références à `clitext.CmdHelp*` dans `core/host` hors tests.
- Une famille n'existe pas comme objet : c'est le premier mot du `Path` de chaque `Cmd`, et `Registry.Families()` (`core/cli/registry.go:213`) la recalcule à la demande.

### 1.3 Le registre : `core/cli/registry.go`

- `Registry` (ligne 31) garde une liste plate de `contracts.Cmd` et des tables de marquage séparées : secrets, identifiants d'URL, commandes, outils (`MarkSecret`, `MarkCredentialURL`, `MarkCommand`, `MarkTool`, lignes 77 à 95). Douze appels à ces marqueurs hors tests : une cinquième liste de chemins à tenir à la main.
- `Add` (ligne 194) refuse les doublons et les chevauchements avec une commande contribuée (`ContributedClashError`).
- `match` (ligne 342) prend le plus long préfixe. `Intercept` (ligne 332) enveloppe un préfixe.
- `parse` (ligne 407), `parseFlag` (427) et `checkRequired` (449) : analyseur maison, avec `--json` traité en dur (ligne 412).
- `Spec` (ligne 464) et `Specs` (ligne 473) produisent la forme sans `Run` : `Path`, `Help`, `Params`, `Tool`, `Access`.
- `Help` (ligne 538) rend l'aide humaine à partir des mêmes faits.

### 1.4 Les erreurs d'usage : `core/cli/usage.go`

`usageKeys()` relie quatre causes d'erreur à des clés de `clitext` : commande inconnue, paramètre manquant, drapeau inconnu, drapeau sans valeur. Ce fichier ne réserve pas de famille, contrairement à ce que dit l'issue. La réservation est dans `core/host/cli.go` :

- `addContributedVerbs` (ligne 173) : une commande contribuée dont la première case est une famille native, et qui n'est pas ouverte, est refusée (`pluginKindReservedError`), lignes 174 à 179. Le chevauchement de chemin est refusé juste après.
- `pluginFamilies` (ligne 475) relit `Families()`.

### 1.5 L'autorisation : `core/internal/authz/authz.go`

Six rôles sont définis (lignes 29 à 44) : `owner`, `operator`, `member`, `viewer`, `agent` et `steward`, plus `RoleNone`. Les droits de chaque rôle sont des listes de chaînes :

| Liste | Emplacement | Nombre de chaînes littérales | Rôle |
|---|---|---|---|
| `viewerVerbs()` | l. 284 | 51 | lecture, rôle viewer et au-delà |
| `memberVerbs()` | l. 303 | 17, plus 4 via `memberConnectionVerbs()` (l. 307) | écriture, rôle member |
| `agentVerbs()` | l. 237 | 48, plus `connectionRequest` (constante) | ce qu'une session d'agent exécute sans demander |
| `agentDenies()` | l. 254 | 19, plus 2 identifiants de `approve`, 6 familles, `sessionCreate`, `mcpWrites()` (7) et `mcpHeader` | refus explicites pour les sessions |
| `neverForSessions()` | l. 328 | 4, plus 9 identifiants de familles, `mcpWrites()` et `mcpHeader` | jamais pour une session, steward compris |
| `stewardAsks()` | l. 347 | 6, plus `sessionCreate` et `mcpWrites()` | le steward doit demander |
| `sessionLifecycleVerbs()` | l. 267 | 3 | close, archive, interrupt |
| `roleMapVerbs()` | l. 233 | 3 | exception pour l'opérateur |
| `readWords()` | l. 641 | 16 | heuristique de lecture (suffixe du dernier mot) |

Les constantes de familles (`roleFamily = "role *"`, `device *`, `vault *`, `person *`, `connection *`, `org *`, `project *`, lignes 47 à 58) et les constantes `mcp*` (lignes 332 à 340) sont des chaînes de la même nature.

Trois fonctions d'évaluation s'appuient sur ces listes :

- `definitionOf(role)` (ligne 208) assemble, pour chaque rôle, `allowAll`, `allow`, `deny`, `exempt`, `plugins`.
- `permits(role, verb, contributed, class)` (ligne 423) applique dans l'ordre : connecteur, deny (sauf exempt), `allowAll`, `contributed && plugins`, puis allow.
- `match(pattern, verb)` (ligne 489) accepte la correspondance exacte ou le motif `X *` pour la famille. Le motif est une chaîne lue à l'exécution, sans contrôle à la déclaration.

Les autres points de décision : `Decide` (ligne 391), `Escalable` (ligne 367), `isNeverForSessions` (ligne 351), `StewardAct` (ligne 280), `levelsOf` (ligne 311), `levelRefused` (ligne 324), `Writes` (ligne 649), `AgentRuns` (ligne 665). `Writes` décide qu'un verbe est une lecture par son dernier mot (`readWords`), sauf s'il est déclaré en lecture seule. Les appelants hors tests sont `core/host/cli.go`, `core/host/capabilities.go`, `core/host/role_cmd.go`, `core/host/authz.go` et `core/internal/state/people.go`.

Le rôle par défaut d'une commande absente des listes n'est écrit nulle part : une commande que ne cite aucune liste n'est accessible qu'à `owner`, `operator` (sauf refus) et à `steward` (sauf refus). Un verbe contribué est accessible à l'agent et au steward s'il n'est pas refusé, et refusé aux `member` et `viewer`.

### 1.6 Le texte de capacité des sessions

`CapabilityEnvPair` et `agentVerbs` dans `core/host/capabilities.go` (lignes 22 et 30) rejouent `authz.Decide` pour chaque `cli.Spec` et l'injectent dans l'environnement de chaque session. Ce texte est donc une sortie de l'autorisation, pas seulement une aide : l'arbre devra le reproduire à l'identique.

### 1.7 Les formes de spécification en trois exemplaires

- `cli.Spec` (`core/cli/registry.go:464`) : `Path`, `Help`, `Params`, `Tool`, `Access`.
- `commandSpecJSON` (`core/host/memory_cmd.go:377`), construit par `commandSpecsJSON` (ligne 384) : une copie de `cli.Spec` qui ne porte pas `Access`, avec un `paramJSON` maison.
- `spec` et `param` dans `core/selftools/catalog.go` (lignes 96 à 108) : une troisième forme, désérialisée depuis la sortie JSON du démon (`refresh`, ligne 129). Elle a ses propres balises JSON.

### 1.8 Les analyseurs d'arguments maison

- `flag.NewFlagSet` : 16 occurrences hors tests. `serve.go` (2), `service.go` (2), `bridge.go`, `pluginhost.go`, `connector_cmd.go`, `core/host/worktree_cmd.go`, `core/host/vault_export_file.go`, cinq dans `manage/` (`setup_check.go`, `manage.go`, `setup.go`, `lifecycle.go` deux fois), deux dans `tools/` (`contextab`, `membench`).
- Boucles d'arguments à la main, hors `Registry.parse` : `connect_cmd.go:111`, `connector_cmd.go:80` (et ses `switch` lignes 122 et 210), `usage_cmd.go:82`.
- `seed_command.go`, cité dans l'issue, n'existe pas sur `origin/master`. Aucune autre boucle de ce genre n'a été identifiée à ce stade : la liste est à compléter en PR 7.

### 1.9 Le rendu du résultat

On compte 54 branches sur le mode JSON hors tests (recherche `JSON {`, `in.JSON`, `input.JSON`, `if asJSON`), dont 16 `if asJSON` précis. Chaque commande choisit elle-même son rendu. `Result` est défini dans le contrat et `Render`/`Text`/`Plain` (`registry.go`, lignes 238 à 273 et 654) rendent après coup.

### 1.10 La portée pour les interfaces de plugin (#471)

`UIReach` est porté par `Cmd`. `core/host/ui_cmd.go:296` copie `cmds[index].UIReach` dans `UIVerb` pour le catalogue d'interface. `core/host/ui_apps.go:399` à `:400` remet `UIReachNone()` pour une application qui n'est pas ouverte à tout le monde. `UIReachAll()` est déclaré sur huit commandes natives (`connection_cmd.go:290`, `memory_cmd.go:195` et `:299`, `session_changes_cmd.go:28`, `worktree_list_cmd.go:51`, `health_cmd.go:14`, `session_cmd.go:191`, `internal/manager/commands.go:133`).

## 2. Le type `Definition`

### 2.1 Principe

Une seule structure, `Definition`, décrit un nœud de l'arbre. Une famille, une commande et une sous-commande sont trois niveaux du même type, qui ne diffèrent que par leur place. Les règles de droits et de textes ne vivent plus dans des listes séparées : elles vivent sur le nœud qui les concerne, et un nœud hérite de son parent.

Le contrat exporte les constructeurs `Family(name)`, `Command(name)` et `Sub(name)` qui renvoient tous des `Definition` et se composent (une famille porte des commandes, une commande porte des sous-commandes). La construction des nœuds se fait dans le module herrscher-contracts. Elle ne touche ni au registre ni à l'autorisation.

### 2.2 Champs

| Champ | Type proposé | Hérité du parent | Rôle |
|---|---|---|---|
| `Name` | segment de chemin, minuscules, tirets autorisés | non | le nom du nœud. Le chemin complet est la suite des noms de la racine à la feuille. |
| `Role` | rôle humain minimum : `Viewer`, `Member`, `Operator` ou `Owner` | oui, sauf redéfinition | le rôle humain le plus bas qui peut exécuter la feuille. |
| `Agents` | `Run`, `Ask` ou `Never` | oui, sauf redéfinition | ce qu'une session d'agent peut faire : exécuter sans demander, demander au steward ou à l'opérateur, ou jamais. |
| `Reach` | `UIReach` | oui, sauf redéfinition | les interfaces de plugin qui peuvent utiliser la feuille. Voir la décision D4 sur la distinction entre « non renseigné » et « propriétaire seul ». |
| `Reads` | booléen | non | la feuille ne modifie rien. Déclaré explicitement sur chaque feuille. |
| `Access` | `Resource` et `Level` | oui | la ressource touchée et le niveau atteint, pour le contrôle des connecteurs et des plugins. |
| `Params` | liste de `Param` | non | les paramètres de la feuille. Un paramètre partagé se déclare explicitement (décision D5). |
| `Run` | fonction de handler | non | le handler. Seules les feuilles en ont un. |
| `Children` | liste de `Definition` | non | les enfants : une famille porte des commandes, une commande porte des sous-commandes, une sous-commande n'en porte pas. |

Le texte d'aide n'est pas stocké : la clé est dérivée du chemin (section 4). Le champ `Origin` (native ou contribuée) n'est pas déclaré : il est fixé par l'endroit d'où vient l'arbre (le cœur ou un plugin).

### 2.3 Héritage et redéfinition

1. Un champ hérité non renseigné prend la valeur du parent le plus proche qui le renseigne, jusqu'à la famille. `Reads`, `Params` et `Name` ne s'héritent jamais : lire est une propriété de la feuille, pas de la famille.
2. Un enfant peut redéfinir `Role`, `Agents` et `Reach`. Relever un rôle (exiger plus) est toujours permis sans geste particulier.
3. Abaisser un rôle (permettre à un rôle plus bas que celui du parent) doit être un geste explicite dans le code, distinct de la simple redéfinition. Le cas réel est `role map` : `role *` est réservé à `owner` (`RoleOwner` ; l'opérateur est refusé par `deny`, sauf les `roleMapVerbs` qui sont exemptés, `authz.go:213` et `:233`). Dans l'arbre, `role map` redescend à `Operator`. Décision D1.
4. La redéfinition d'un champ dans un enfant est locale : elle ne modifie pas les frères.
5. Profondeur maximale : trois niveaux (famille, commande, sous-commande), comme dans l'issue. Une sous-commande ne peut pas porter d'enfant.

### 2.4 Invariants vérifiés à la construction

La construction de l'arbre renvoie une erreur (et non un `panic`) ; le registre refuse alors la contribution, comme il le fait déjà pour les chevauchements. Les invariants suivants sont vérifiés :

- I1. Chaque feuille a un `Role` effectif, hérité ou déclaré. Une commande sans rôle n'existe pas.
- I2. Chaque feuille a un `Agents` effectif. L'absence de valeur à la racine vaut `Never` : une session ne peut exécuter que ce qui est déclaré.
- I3. Chaque feuille a un `Run` non nul.
- I4. Chemins uniques : aucun doublon, aucun chevauchement avec une commande contribuée (reprend `Add`).
- I5. Une famille racine n'est déclarée qu'une fois, et la réservation de famille de `core/host/cli.go` s'appuie sur cette liste.
- I6. Profondeur au plus trois ; une sous-commande n'a pas d'enfant.
- I7. `Reads` vrai implique que `Access.Level`, si renseigné, vaut `lire`.
- I8. Une commande contribuée porte un `Access` valide (règle déjà présente dans le registre).
- I9. Noms de paramètres uniques par nœud, et noms de segments conformes.
- I10. Non retenu à ce stade : l'idée d'un plafond de rôle pour les sessions (`Agents = Run` impose un `Role` au plus égal à `Member`) entre en conflit avec le défaut des contributions (décision D7). Voir D8.

Les invariants textuels (présence des textes en anglais et en français) ne sont pas à la construction : ils sont portés par les tests de la section 4, car le catalogue est dans `clitext`.

## 3. L'autorisation lit l'arbre

### 3.1 Index

Au démarrage, le registre construit un index `chemin vers nœud effectif` : chaque feuille reçoit ses valeurs effectives (héritage résolu une fois). `Decide` ne lit plus aucune liste. La recherche d'une feuille reprend le plus long préfixe de `match` (`registry.go:342`).

### 3.2 Règle de décision

Pour une requête `(principal, chemin, contribué, classe connecteur, sujet)` :

1. Si la classe est un connecteur, la règle `connectorPermits` existante s'applique sans changement. Les connecteurs ne sont pas encore dans l'arbre (décision D6).
2. Si le principal est un humain (`owner`, `operator`, `member`, `viewer`) : accès si le rôle humain de la session est au moins `Role` de la feuille, dans l'ordre `Viewer < Member < Operator < Owner`. `local` vaut `owner` comme aujourd'hui.
3. Si le principal est une session : `Agents` détermine la réponse. `Run` permet, `Ask` renvoie au steward ou à l'opérateur (ce que fait déjà `Escalable`), `Never` refuse sans escalade. La session est ensuite soumise aux règles de sous-arbre (`Subject.InSubtree`, `IsUnnamedRefused`), inchangées.
4. Si le principal est `steward` : `Never` refuse ; `Ask` oblige à demander ; sinon accès.
5. Une feuille contribuée est accessible à `operator` et `owner`, et à la session selon `Agents` (défaut `Run` pour une contribution, décision D7). Elle est refusée à `member` et `viewer`. Ce comportement est exactement celui de `permits` aujourd'hui (`plugins: true` pour `owner`, `operator`, `agent`, `steward`).
6. `Writes` et `AgentRuns` lisent `Reads` et `Agents`. La dérivation par suffixe (`readWords`) disparaît.
7. Le niveau d'accès (`levelRefused`) reste une règle de `Access`, lue sur le nœud.

### 3.3 Dérivation des valeurs actuelles

La table suivante explique comment chaque liste devient une propriété de nœud. Elle sert de consigne de migration : un nœud reçoit la valeur la plus restrictive qui reproduit la décision.

| Liste actuelle | Propriété de nœud |
|---|---|
| `viewerVerbs()` | `Role = Viewer` |
| `memberVerbs()` et `memberConnectionVerbs()` | `Role = Member` |
| `agentVerbs()` non présents dans `viewerVerbs` | `Role = Member` (le membre a tout ce qu'a l'agent), `Agents = Run` |
| `agentDenies()`, `neverForSessions()` | `Agents = Never` pour les sessions. Pour les humains, le rôle est celui que la liste refuse au membre, soit `Operator`, ou `Owner` pour les familles `role`, `device` (approve), `vault`, `settings set` et les `mcp` écrits |
| `stewardAsks()` | `Agents = Ask` |
| `sessionLifecycleVerbs()` | `Agents = Run` (`close`, `archive`, `interrupt`) |
| `roleMapVerbs()` | redéfinition de `Role` à `Operator` sous la famille `role` (décision D1) |
| `connectionRequest` | `Agents = Run`, `Role = Member` (exempt de `agentDenies`) |
| `readWords()` et `Writes` | `Reads = true` déclaré à la main sur chaque feuille lecture |

Deux points à vérifier pendant la migration, parce que la lecture par mot-clé et la liste ne coïncident pas toujours : les verbes lecture qui n'ont pas de mot de lecture (`session get-mode`, `org members`, `worktree branches`) ; et les verbes de `agentVerbs` qui sont aussi refusés au membre par `agentDenies` (`set *`, `service *`).

### 3.4 Le test d'équivalence

Le test d'équivalence prouve qu'après migration, l'autorisation renvoie le même résultat qu'avant sur toutes les commandes. Il se construit en trois étapes.

1. Oracle. Pendant la migration, l'ancien `Decide`, `permits`, `Writes`, `AgentRuns`, `StewardAct`, `Escalable`, `isNeverForSessions` et `levelsOf` restent dans un fichier de test. Ils servent de référence et ne sont pas utilisés par le code de production. Ils sont supprimés avec les listes (PR 10).
2. Univers. Le test couvre :
   - toutes les commandes enregistrées par le démon, natives et contribuées (un registre construit comme au démarrage) ;
   - des verbes synthétiques : un préfixe inconnu, une famille inconnue, un verbe qui ne correspond à aucun motif, un verbe d'une famille avec motif `X *` ;
   - toutes les combinaisons de rôle (`owner`, `operator`, `member`, `viewer`, `agent`, `steward`, aucun), de contribution (vrai et faux), de classe de connecteur (chaque `ConnectorClass`), de sujet (session dans le sous-arbre, hors sous-arbre, autre personne) et de niveau d'accès (absent et chaque `Level`).
3. Critère. Pour chaque combinaison, `Decide` (résultat et motif de refus), `Writes`, `AgentRuns`, `StewardAct` et `Escalable` renvoient la même valeur avec l'ancien et le nouveau chemin. Le test échoue au premier écart. Toute divergence volontaire est listée dans un fichier relu, et le critère pour la fusion est zéro écart non listé. Les tests `core/internal/authz/authz_test.go`, `authz_access_answer_test.go`, `authz_connection_request_test.go`, `authz_gateway_test.go` et `authz_mcp_test.go` restent en place et doivent passer sans modification.

Le texte de capacité injecté aux sessions (`CapabilityEnvPair`, section 1.6) fait partie de l'équivalence : un test de capture compare la chaîne produite avant et après pour un même build.

Les tests tournent en CI, pas en local. Ce document ne prescrit aucune exécution locale.

## 4. La clé d'aide déduite du chemin

### 4.1 Règle de dérivation

- Texte de commande : `cli.help.cmd.` suivi des segments du chemin, joints par `.`, avec les tirets remplacés par `_`. Exemples vérifiés dans `keys_help.go` : `session set-budget` vaut `cli.help.cmd.session.set_budget` (ligne 121), `session get-mode` vaut `cli.help.cmd.session.get_mode` (ligne 103).
- Texte de paramètre : `cli.help.param.` suivi du chemin dérivé, puis du nom du paramètre. Exemple vérifié : `cli.help.param.agent.set_budget.memory_recall` (ligne 26).
- Le texte du paramètre sans chemin (`ParamAgentName`, `ParamAgentValue`, etc.) n'a pas de dérivation simple : décision D5 et section 8.

La clé n'est plus une constante ni une entrée `nil` : elle est calculée par le nœud. Les constantes `CmdHelp*` et `CmdParam*` restent jusqu'à la PR de nettoyage, le temps que les 156 références de `core/host` migrent.

### 4.2 Le contrôle associé

Le contrôle a deux parties.

1. Un test de complétude, qui parcourt l'arbre construit et vérifie que chaque nœud qui a un texte a une clé présente dans `en.json` et dans `fr.json`, avec une valeur non vide et les mêmes espaces réservés dans les deux langues. Il tourne dans le paquet qui construit l'arbre, en CI.
2. `tools/i18ncheck` (analyse AST, `main.go`) : `sinktable.go:137` traite déjà `Help` comme un puits de texte. Il faut étendre la règle pour interdire toute nouvelle constante `CmdHelp*` ou entrée `nil` dans `helpKeys()`, et tout `Help` à partir d'une chaîne littérale. Le contrôle reprend ce qui se fait aujourd'hui à l'exécution (`Specs` collecte les échecs de `helpText` et de `localizedParams`, `registry.go:473`).

Le repli sur l'anglais existe déjà (`orEnglish`, `usage.go` et `registry.go:580`). Il est conservé pour l'usage, mais un nœud sans texte français échoue le test de complétude : le repli ne doit pas masquer un texte manquant.

## 5. La forme exposée aux plugins et la passerelle

### 5.1 Ce que voient les plugins aujourd'hui

Les commandes contribuées arrivent au cœur comme `[]contracts.Cmd` (`core/host/cli.go:173`, `addContributedVerbs`), et sont enregistrées après contrôle de réservation et de chevauchement. Le plugin déclare donc ses commandes avec les mêmes constructeurs que le cœur, `contracts.New(...)`. Le transport exact (processus séparé ou en processus) n'a pas été vérifié dans cette étape : à confirmer avant PR 6, décision D9. D'autres modules dépendent déjà de `herrscher-contracts` (par exemple `herrscher-antigravity-backend`, présent dans le cache de modules), donc un changement de contrat est une rupture pour eux.

### 5.2 Forme proposée

- Un plugin déclare une famille racine (son nom de type, `Kind`) et ses commandes avec `Family`, `Command` et `Sub`, exactement comme le cœur.
- La famille racine d'un plugin reste réservée au plugin. La réservation de `core/host/cli.go` (I5) s'applique à la liste des racines déclarées.
- Le plugin ne déclare pas de texte : la clé est dérivée. Il fournit le texte dans son propre catalogue, dont le format reste à fixer (décision D9).
- Le plugin ne choisit pas ses droits sans limite : `Access` reste obligatoire pour une contribution, et `Reach` est borné par `UIReach`. Un plugin ne peut pas déclarer `Role = Owner` pour s'octroyer le contrôle ; c'est la même règle que pour `Access`, à vérifier à la construction (I8).
- La forme exposée est sérialisable : `Spec` (section 1.7) est l'unique forme de description. Elle contient chemin, textes, paramètres, rôle, agents, lecture, accès et portée. Elle sert au catalogue, aux capacités des sessions et à `selftools`, qui ne gardent plus leurs propres copies.

### 5.3 La passerelle `contracts.New` pendant la migration

- `contracts.New(path...)` continue de produire un `Cmd` pendant toute la migration. Son chemin devient un nœud feuille de l'arbre à la construction, avec un rôle et des agents pris dans les listes actuelles (la table de 3.3), par la même fonction que l'oracle. Ainsi `New` ne change aucun droit avant que les familles ne soient migrées.
- Une commande déclarée avec `New` et migrée ensuite porte la même décision : seule la façon de la déclarer change.
- Le couple `New` et `Cmd` est déprécié dans une version intermédiaire du contrat, puis retiré quand les plugins ont migré. Le retrait est une rupture de version majeure si un module externe l'utilise encore : l'ordre est donc contrat ajouté, cœur migré, plugins migrés, contrat retiré.

## 6. Ce qui n'est pas dans le périmètre

- `OperationSpec` des connecteurs (`connector.go:87`) : un quatrième modèle. Il n'est pas fusionné ici (décision D6).
- Les règles de sous-arbre et d'escalade (`Subject`, `InSubtree`, `Escalable`, `isUnnamedRefused`) : elles restent dans `authz`, elles lisent l'arbre pour les droits de base mais leur logique ne change pas.
- Le texte de l'aide humaine (`Help`) : il est rendu à partir des mêmes nœuds, sans changer de format.

## 7. Découpage en PR

Une PR par case de l'issue, dans cet ordre. La première case, celle de ce document, est la PR de conception. Chaque PR porte « Refs #581 » dans son corps. La fermeture de l'issue reste une décision du mainteneur, pas une étape automatique.

| N | Dépôt | Contenu | Case de l'issue | Prérequis |
|---|---|---|---|---|
| 0 | herrscher | ce document | 1 | aucun |
| 1 | herrscher-contracts | `Definition`, `Family`, `Command`, `Sub`, `Role` (humain), `Agents`, constructeur `Build` avec les invariants I1 à I9, `Reach` hérité ; `New` et `Cmd` inchangés ; tests unitaires du contrat ; étiquette mineure (`v0.86.0`) | 2 | PR 0 acceptée |
| 2 | herrscher | `go.mod` vers la version de la PR 1 ; le registre construit l'arbre ; `contracts.New` devient une feuille à droits pris dans les listes actuelles ; aucun changement de comportement | 2 | PR 1 publiée |
| 3 | herrscher | Oracle de l'ancienne autorisation dans un fichier de test ; test d'équivalence (section 3.4) ; ajout seul, aucun appelant changé | 3 (partie) | PR 2 |
| 4 | herrscher | `Decide` et `Writes`/`AgentRuns` lisent l'arbre ; `readWords` et les listes restent comme oracle ; équivalence verte | 3 | PR 3 |
| 5 | herrscher | Clé d'aide dérivée ; test de complétude i18n ; extension d'`i18ncheck` ; les constantes restent, sans nouvelle entrée | 4 | PR 2 |
| 6 | herrscher | Migration des familles natives, une PR par groupe de familles (`ui`, `session`, `connection`, `org`, `project`, `role`, `device`, `person`, `vault`, `settings`, `approve`, `host`, `mcp`, `memory`, etc.). La liste exacte, avec le nombre de sites par famille, sort de la mesure faite au début de la PR 6 | 4 | PR 4 et PR 5 |
| 7 | herrscher | Migration des plugins : commandes contribuées construites avec `Family`, réservation et `Access` inchangés | 5 | PR 6 et décision D9 |
| 8 | herrscher | Un seul analyseur : `flag.NewFlagSet` (16 sites) et les boucles maison (au moins `connect_cmd.go`, `connector_cmd.go`, `usage_cmd.go`) passent par les drapeaux de l'arbre | 7 | PR 6 |
| 9 | herrscher | Un seul rendu : la commande renvoie une valeur, l'arbre choisit JSON ou texte ; les 54 branches disparaissent | 8 | PR 6 |
| 10 | herrscher | Un seul type de spec : `cli.Spec`, `commandSpecJSON` et `selftools/catalog.go` deviennent la même forme | 9 | PR 8 |
| 11 | herrscher | Suppression : `authz` ne garde plus ses listes ni son oracle, `readWords` disparaît, les constantes `CmdHelp*` et les `nil` disparaissent, `New` appelle `Build` sans la passerelle | 6 | PR 10 |
| 12 | herrscher-contracts | Retrait de `New` et de `Cmd` (si décision D11 le prévoit) | 6 | PR 11 et plugins migrés |

Les PR 6 et 7 peuvent se faire en parallèle avec la PR 8 à condition de ne pas toucher les mêmes fichiers. Les PR 8 et 9 ne touchent pas l'autorisation.

## 8. Décisions ouvertes qui demandent un arbitrage

Ces points changent le contenu du code. Chacun a une recommandation.

- D1. Abaisser un rôle dans l'arbre. Le cas `role map` l'exige. Recommandation : un geste explicite dédié (par exemple un appel distinct de `Role`), relu par la PR 1 et couvert par un test de l'oracle, pour qu'un abaissement ne passe jamais par une simple redéfinition.
- D2. Forme de `Agents`. L'exemple de l'issue utilise `AgentsRead` et `AgentsNever`. Recommandation : trois valeurs (`Run`, `Ask`, `Never`) et la lecture seule portée par `Reads()`, pour ne pas dupliquer le même fait en deux endroits.
- D3. Rôles humains ou rôles tout court. Recommandation : `Role` ne contient que les quatre rôles humains. `agent` et `steward` ne sont pas des rôles de l'arbre mais des principaux dont la règle est `Agents`. `local` reste `owner`.
- D4. Héritage de `Reach`. La valeur zéro de `UIReach` signifie « propriétaire seul », pas « non renseigné ». Recommandation : un drapeau de présence, ou un type à trois états, pour distinguer « hérite » de « propriétaire seul ». Sinon l'héritage ne peut pas être exprimé.
- D5. Paramètres. Recommandation : pas d'héritage par défaut ; un paramètre commun se déclare sur chaque sous-commande, ou sur un bloc `Shared` explicite. Les textes de paramètres sans chemin (`ParamAgentName`, etc.) gardent une clé nommée à part.
- D6. Connecteurs. Recommandation : hors périmètre de cette série. `OperationSpec` reste séparé, mais son `Access` doit être construit à partir du même type `Access` que l'arbre. Une PR ultérieure traitera leur fusion.
- D7. Contributions sans déclaration. Recommandation : reproduire aujourd'hui le comportement (`Role = Operator`, `Agents = Run`, pour que les plugins existants gardent leurs droits), et rendre la déclaration obligatoire dans une version ultérieure annoncée.
- D8. Plafond de rôle pour les sessions. Aujourd'hui, une session n'exécute que des verbes de `agentVerbs`, tous au niveau `Member` ou en dessous, mais elle exécute aussi toute contribution non refusée, quel que soit le rôle de la contribution. Question : faut-il un plafond (`Agents = Run` impose `Role` au plus égal à `Member`), au prix d'une déclaration explicite pour les contributions ? Recommandation : pas de plafond automatique en PR 1, et une liste des feuilles concernées produite par l'oracle avant toute décision.
- D9. Transport vers les plugins. Il faut confirmer si les commandes contribuées voyagent en mémoire (Go) ou en JSON, et quel format de catalogue porte le texte d'un plugin. Recommandation : la forme `Spec` sérialisée sert de contrat stable, et la déclaration Go reste une facilité de construction.
- D10. Lecture seule. Recommandation : supprimer l'heuristique `readWords` et déclarer `Reads()` sur chaque feuille, avec un audit des verbes qui lisent sans mot-clé (`session get-mode`, `org members`, `worktree branches`). L'audit est une PR à part, pour qu'une erreur sorte dans l'oracle et non dans le produit.
- D11. Retrait de `New` et `Cmd`. Recommandation : garder la passerelle au moins une version après la migration des plugins, puis retirer en version majeure du contrat si un module externe l'utilise encore.
- D12. Corrections à apporter à l'issue (à faire par le mainteneur de l'issue si voulu, sans commentaire de ma part sur l'issue) : `seed_command.go` n'existe pas ; la réservation de famille est dans `core/host/cli.go`, pas dans `usage.go` ; les exemples `contracts.Family(...)`, `.Run(...)`, `contracts.Viewer`, `contracts.Member`, `AgentsRead` et `AgentsNever` ne correspondent pas à l'API v0.84.0, où le handler se pose avec `Do`.
