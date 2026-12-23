# Plugins

Plugins compile **into** the binary, the xcaddy pattern: add a blank import,
rebuild. `herrscher update` bumps every unpinned compiled-in plugin, rebuilds and
reinstalls the binary. Restart the service afterwards to run it.

| Category | Port | Official plugin |
|----------|------|-----------------|
| Gateway | `Gateway` | [herrscher-discord-gateway], [herrscher-telegram-gateway], in-tree `terminal` |
| Backend | `Backend` | [herrscher-claude-backend], [herrscher-codex-backend], [herrscher-cursor-backend], [herrscher-grok-backend], [herrscher-antigravity-backend], [herrscher-pixellab-backend] |
| Memory | `Memory` | [herrscher-obsidian-memory] |
| Orchestrator | `Orchestrator` | [herrscher-orchestrator] |
| Skills | playbooks only | [herrscher-superset-skills] |
| Compactor | `Compactor` | [herrscher-jev-compactor] |
| Connector | `Connector` | [herrscher-rclone-drive] |

## Versions and pins

Each plugin carries its own version. `herrscher plugin list` reports, per module,
the version installed, whether it is pinned, and the newest published. That last
one needs the network and reads `?` without it.

```bash
herrscher plugin add grok@<version>       # install a chosen version
herrscher plugin pin grok [<version>]     # move there first if given, then pin
herrscher plugin unpin grok               # drop the record
```

`herrscher update` skips every pinned module and names each one it skipped, so a
pin never looks like a silent no-op. The pins live in `.herrscher-pins` beside
`plugins.go`: one module path per line, `#` comments ignored, no versions, since
`go.mod` already holds those and a second copy could disagree.

## Every change is a transaction

Before writing, the CLI reports what can be known against the change (that it
moves a module backwards, or that it wants a different `herrscher-contracts` than
the composition resolves) and asks to proceed. It then saves `go.mod`, `go.sum`
and `plugins.go`, and runs `go get`, `go mod tidy`, `go build ./...`,
`go install .`.

When the build refuses, it prints the compiler's own error and offers two
outcomes: restore the three files and leave the tree exactly as it was, or keep
it as it is to repair by hand. A run with `--yes`, or with no terminal to ask,
takes the safe branch at both. It proceeds, and it restores.

The same flow is available from the UI's `/plugins` screen, where both questions
are select menus and a successful change ends on a line saying it applies at the
next restart.

## Contributed commands and skills

A plugin may also contribute commands of its own and the skills that teach an
agent to use them. The daemon namespaces each contributed verb under the plugin's
kind, so the Discord gateway declares `channel read` and an operator types
`discord channel read`. The prefix is imposed by the host, and two plugins can
never collide.

A plugin's skills install only when that plugin is in the build, so a Discord
playbook never sits in the context of a machine that has no Discord. Skills are a
category of their own too: a plugin may contribute nothing but playbooks, and it
is added, listed, pinned and removed by the same commands as any other.

What a plugin hands over is decided at startup rather than at compile time. A
factory that looks at the machine and finds the tool its playbook describes is
not installed returns nothing, and the daemon says which plugin declined and why.

## Declaring the resource and the level of a verb

A contributed verb says what it touches through its name. The table in
`herrscher-contracts` (`AccessOf`) maps each declared verb to the resource it
reaches and the level it asks for:

| Resource   | Level | Verbs                                                        |
|------------|-------|--------------------------------------------------------------|
| folder     | read  | `drive ls`, `drive read`                                     |
| folder     | write | `drive write`                                                |
| mailbox    | read  | `mail ls`, `mail labels`, `mail read`                        |
| mailbox    | write | `mail draft`                                                 |
| mailbox    | send  | `mail send`                                                  |
| connection | read  | `calendar calendars`, `calendar events`, `calendar free`, `channel read` |
| connection | write | `calendar create`, `message delete`, `message edit`, `message react`, `message unreact` |
| connection | send  | `channel post`, `message reply`                              |
| connection | admin | `calendar invite`                                            |

The level `admin` is the operator's alone: a session never runs it, whatever its
role, as the connector effect `admin` says. A declared level always matches the
effect of its connector operation, and a test in the root package fails when they
differ.

The host declares its own verbs the same way: `session create` reaches its session
at the `write` level, and `session send`, `session pr reply`, `session pr ready`,
`session pr resolve`, `session pr comment-line` and `session issue comment` reach
theirs at the `send` level. The level a role reaches is fixed in
the table of `core/internal/authz`: a role that does not reach the declared level
is refused, with the level and the role it holds named. That table only refuses.
It never grants a verb that the role lists refuse, a declared resource never
opens another resource, and a role missing from it is refused.

A verb outside this table is undeclared. An undeclared verb of a gateway runs for
the owner alone: `operator`, `member`, `viewer`, `agent` and `steward` are refused
it, and a session cannot put it to the operator either. The refusal says the verb
declares no resource or level. The compiled-in connectors declare every
operation: `TestEveryCompiledConnectorOperationIsDeclaredInTheAccessTable` in
`plugins_access_test.go` fails on one that is missing. Then the connector class
(read, write, send or admin) and the grant on the instance decide who runs it.
An operation the table does not hold is decided the same way, so an undeclared
read runs for a member under a read grant and is refused under none:
`TestAnUndeclaredConnectorReadIsBoundedByTheInstanceGrant` proves it.

A grant is set per instance, never per folder: every folder of an instance gets
the same level for an agent, so a folder that needs another level is another
instance. The drive tests in `drive_access_test.go` use one instance per grant.

A read-only device (a `viewer`) that holds no grant on an instance gets no read
from it: the read is refused, as a member under no grant is refused.

For a verb of a connector, `connectors.Service.Admit` checks the level the verb
declares against the grant the agent holds on the instance: a read needs a read
grant, a write needs a write grant, a send needs a send grant, and admin is the
operator's alone. A missing level is refused with the level and the instance
named, before any question reaches the operator.

A subject that holds the send grant on an instance sends without asking per call, the
steward included: the grant is the operator's consent to the sends of that instance.
A write grant never passes a send, and only the operator runs an admin verb.

For a verb of a gateway, the declared level is informative until a grant store
exists for gateways: only the role rule decides who runs it.


A new verb, one the table does not hold yet, is added to `herrscher-contracts`
first, with its resource and level, and a test that fails until it is there. Until
then the daemon refuses it to every role but the owner.

### Worked example: a connector verb that writes into a folder

Say a drive connector adds `drive rename`, which renames a file inside a folder
and therefore needs the write level on that folder.

1. Declare the verb in `herrscher-contracts`, in `AccessOf` (`access.go`):

   ```go
   case "drive rename":
       return Access{ResourceFolder, LevelWrite}, true
   ```

   The connector operation must carry the `write` effect, which
   `TestTheDeclaredLevelOfEveryConnectorOperationMatchesItsEffect` in
   `plugins_access_test.go` checks.

2. Pin the released contracts version in herrscher, then write the refusal
   test in `core/host`. It goes through the same dispatch as a live call, so the
   role rule, the declared level and the instance grant are all decided before
   the connector runs:

   ```go
   func TestDriveRenameNeedsWriteOnTheFolder(t *testing.T) {
       rig := newDriveRig(t, connectors.Instance{
           Name:    "gdrive",
           Kind:    connectorstest.KindLinked,
           Folders: []string{"Neublox"},
           Agents:  map[string]connectors.Access{"karamon": connectors.AccessRead},
       })
       rig.fake.Put(t, "gdrive", "Neublox/a.md", "x")

       if _, err := rig.dispatch(t, "drive", "rename", "gdrive", "Neublox/a.md", "Neublox/b.md"); err == nil {
           t.Fatal("a rename by an agent that only reads the folder ran")
       }
       if got := rig.fake.Get(t, "gdrive", "Neublox/a.md"); got != "x" {
           t.Fatalf("the file changed to %q", got)
       }
   }
   ```

   The acceptance half is the same test with `connectors.AccessWrite` in place
   of `connectors.AccessRead`: the rename runs and the file is gone from its old
   name.

## Declaring the setup

A plugin shows in `herrscher setup run` through `Plugin.Setup`. The host draws the
screen, saves the settings, runs the checks and the trial, and names no plugin.

- `Module`, `About`, `Order` and `Recommended` place it in the modules screen.
- `Screen` is the screen that configures it: one or more modes to pick from, each
  with its fields, its button and its check. A field with no `Env` is lent to the
  check and never saved. A mode whose `Form` is a login runs the login command of
  the backend declaration.
- A check receives only the fields named in `Reads`, has 20 seconds, and gets an
  HTTP GET and a command runner from the host. The host hides every secret field
  from what it shows of the answer, and runs the commands without the variables of
  `StatusEnvDrop`. `Background` lets `herrscher setup check --probe` run it.
- `Trial` is the command that asks the CLI one prompt at the end of the setup.

Every text is a key of the plugin's own catalog. `contracts.ValidateSetup` checks
the declaration at startup, and the host also refuses a kind that is already a
section, a module declared twice, and a field that writes a variable of its own.

`manage/modules.json` lists the modules that can be installed. It is what lets a
binary built without a module still offer it: the module shows by its path, and
its screen appears once it is compiled in. A test compares the list with what the
plugins of this build declare.

## Declaring an interface

A plugin that has something to show in the desktop app ships a `ui/` folder and
hands it to the registry as `Plugin.UI`: a `ui.json` that places its views, rail
entries, settings pages, panels, menus, palette actions, status items, notice
categories and widgets, and an `icons/` folder of SVG files. A plugin with no
screen sets nothing. The format and its rules are in the README of
herrscher-contracts, under "Interface contributed by a plugin".

A `ui.json` may name, in its `brand` field, the SVG of the plugin's mark: the
desktop app shows it beside the plugin's name in the follow menu, and falls back
to a generic icon without it. The field needs herrscher-contracts v0.94.0 or
later: an older host reads `ui.json` strictly and leaves the whole interface out
when it finds `brand`.

At startup, `contracts.ValidateSettings` runs on every plugin next to the other
declarations, and an invalid setting refuses the start with the plugin named. A
screen never stops the daemon: once the registry is complete, `herrscher ui
contributions` loads every interface with `contracts.LoadUI` and checks its
verbs. A verb belongs to a plugin when the plugin contributes it under its kind
(`["drive", "list"]`) or when it is a verb of the plugin's connector, whatever
the connector's family, as long as the daemon hosts that connector. A native
verb belongs to no plugin, even when a plugin's kind is the native family. Each
verb declares its reach, the plugin interfaces allowed to use it: `UIReachAll()`
opens it to every plugin, `UIReachPlugins(kinds...)` names the plugin kinds, and
`UIReachNone()` opens it to none. The zero value opens it to the owning plugin
only. A binding may read a verb only when the verb is read-only and its reach
includes the interface's plugin, and an action may run a verb only when its
reach includes that plugin. A native verb without a declared reach is usable by
no interface. The native verbs opened to all are `health`, `skill list`, `memory
search`, `connection list`, `worktree list`, `session list`, `session overview`,
`session changes`, `session commits`, `session git`, `session follow`, `session
unfollow`, `session commit`, `session push`, `session revert`, and the review verbs
`session pr ready`, `session pr resolve`, `session pr comment-line`, `session pr
approve`, `session pr request-changes` and `session pr merge`. Opening a verb to all
interfaces does not run it for them: the holder check decides who may run it, so an
interface whose holder is refused the verb stays refused. A broken `ui.json`, an unsafe
icon, a text missing from the catalog, an English catalog that cannot be read or
exceeds 256 KiB, or a verb out of reach leaves that interface out, and the
others are still served. Each left-out interface gets a warning in the log the
first time `ui contributions` runs, and a degraded check in the `interfaces`
group of `herrscher health`, which names the reason (declaration, icon, text,
catalog or verb). The desktop Health view shows the same checks. The host names
no plugin.

`herrscher ui contributions --json` prints the list, the `UIContributions` message
of the protocol. Every role may read it.

The client receives the catalogs of those plugins through `herrscher ui catalog
--json`, which prints the `UICatalog` message: one bundle per plugin that `ui
contributions` serves, holding its messages in the language of the caller (the
language of the request, else the daemon's own). Each message gives the text of
every plural form the catalog defines. A key the caller's language lacks is
given in English, one key at a time. The fallback to the English file applies
only to a message with no `other` form, which replaces the caller's file as a
whole with a warning in the log. The English file is checked with the interface,
so a broken English file leaves the whole interface out. A file in another
language that does not parse leaves only that plugin's bundle out of the catalog,
with a warning in the log. Every role may read it.

`herrscher ui prefs get`, `ui prefs set --profile <json>` and `ui prefs reset`
keep the interface profile of the caller: one JSON value per person, at most
256 KiB, that the app writes and reads back. The host checks that it is JSON and
never reads it further. The local socket keeps the profile of the person it is
linked to, `local` when it is linked to none; a remote caller linked to no person
has no profile. A viewer reads the profile, a member and above also write it,
and a session agent or steward may read the contributions but never touches a
profile, not even through an approval. Staging files a crash left in the
`interface` folder of the state directory are swept at startup.

The profile has a revision: the SHA-256, in hex, of the bytes stored. It
survives a restart, and two writers that hold the same content hold the same
revision. `ui prefs get --revision` prints it with the profile in one JSON
object, `{"revision": "...", "profile": ...}`, where `profile` is `null` when
none is stored. The daemon checks only that the stored bytes are valid JSON and
never reads their content, so it still answers when they are not: the envelope
then has `"profile": null` and `"unreadable": true`, with the revision of those
bytes. The field is absent otherwise. Without the flag, `get` prints the bare
profile, as it always has. An absent profile has the revision of no bytes:

    e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855

so a first write can be guarded like any other. `ui prefs set` prints the
revision of the profile it saved.

`ui prefs set --profile <json> --if-revision <rev>` saves only when the stored
profile still has the revision `<rev>`. Otherwise the host writes nothing,
refuses, and says that the profile changed since it was read, without echoing
the profile. The comparison and the write run under one lock in the daemon, so
two writers that send the same revision cannot both succeed. Without
`--if-revision`, `set` overwrites as it always did.

`ui prefs reset --if-revision <rev>` deletes the profile only when its stored
revision is still `<rev>`. It takes the same lock as `set`, so a reset cannot
slip between a `set` guard and its write. A stale revision is refused with the
same message and the file stays intact. Without the flag, `reset` deletes as it
always did.

A client that is refused reads the profile again with `get --revision`, merges
its own changes into it, and retries `set` with the new revision. It never
retries with the revision it had.

`herrscher settings describe <plugin>`, `settings get <plugin>` and
`settings set <plugin> <key> <value>` expose the settings a plugin declares in its
manifest, as JSON. `describe` returns each setting's key, kind, label and group
keys of the plugin catalog, help, choices, its `required`, `restart` and
`advanced` flags, and its default, except for a secret. `get` returns the current
value of each setting; a secret only says whether it is set, and its value never
leaves the vault. `set` checks the value against the declared kind (a number is
finite, a URL is absolute http or https, a choice is one of the declared values,
no value holds a line break) and refuses a key the plugin does not declare. The
variable a setting names is routed by its name, exactly as `env set` routes it: a
name that marks a secret, such as one ending in `_TOKEN`, goes to the vault, and any
other name goes to the daemon's env file. A setting of kind `secret` whose name marks
no secret is refused, so its value never sits in clear in the env file. An empty
value clears the setting. The daemon loads the vault and then its env file at
startup, and the process environment wins over both, so a change takes effect at the
next start of the daemon. Every role reads the declarations; a member and above
read the values, and only the owner sets one. A viewer, an agent and a steward
read the declarations only, and no session agent or steward reads or sets a value,
not even through an approval.

### User apps

`herrscher ui apps` lets a person add interfaces of their own next to the plugin
ones: `list`, `get --id <id>`, `set --id <id> --app <json>`, and `delete --id <id>`.
An app is declared with the same contract as a plugin `ui.json`, and the host checks
it with `contracts.LoadUI` before it is stored, so a declaration the contract refuses
is never kept. The document is one JSON object, `{"declaration": ..., "catalog":
{"en": [...], "fr": [...]}}`: the declaration is a `ui.json`, and the catalog holds
the texts the app shows, with an `en` entry required. Each identifier of the
declaration begins with the app's id and a dot.

The id is 1 to 48 lowercase letters, digits and hyphens, and it must not be the kind
of an installed plugin nor sit inside its namespace. A person keeps at most 32 apps,
and a document is at most 256 KiB. The `--app` argument is one command-line argument,
so it is also bounded by the operating system, 128 KiB on Linux.

Apps belong to the person linked to the caller, as the interface profile does. A
viewer reads them, a member and above writes them, and a session agent or steward
cannot write them, since `ui apps set` and `ui apps delete` are kept from sessions
like `ui prefs`. `set` and `delete` take `--if-revision`, and a stale revision is
refused with nothing written, as for the profile.

`set` without `--if-revision` only creates. When an app with that identifier already
exists, the command is refused with the message that the person already has an app with
this identifier, and nothing is written. Replacing an app takes `--if-revision` with the
revision that `get` returned.
`list` gives each app a `served` boolean: `true` only when the app is served in the
person's bundles (valid, and without a collision with an installed plugin of the same
kind), `false` when it is left out. The verb reuses the per-person cache and the
collision check of the load.

Only the apps the contract accepts are served: `ui contributions` and `ui catalog`
list the apps of the caller next to the plugin interfaces, and an app that the
contract now refuses is left out with a warning in the log. The desktop cannot yet
tell a user app from a plugin one, since the contract's bundle has no source field.

An app runs no verb: an action with `run` is refused, so an app shows what it reads and
changes nothing itself. A binding may read only a read-only verb whose reach is
`UIReachAll()`, as `UIReach.All` tells: a binding to a write verb, or to a verb with
any other reach, is refused, even when `UIReachPlugins` names a kind equal to the
app's identifier. To refuse an identifier that collides with an installed plugin,
the host reads the plugin list, and its error names no plugin. The validated apps are
cached per person and dropped on each `set` and `delete`. The verbs and their reach are read once
per process. The plugin list is read again each time the cache is rebuilt, at the first
call and after an app write, so a plugin installed or removed is seen at the latest after
a daemon restart.

The skill `skills/ui-apps` is installed with the other shipped skills. A session agent
drafts the document and hands it to the person, who installs it from their own shell:
a session is refused every `ui apps` verb.

### The listing of a connector family

A binding on `<family> list` reads the JSON that `<family> list --json` prints: an
array with one object per instance the caller may see, in catalogue order. With no
instance it is `[]`, never `null`. Each object has these fields:

| Field | Type | Present | Meaning |
|---|---|---|---|
| `name` | string | always | the name of the instance |
| `kind` | string | always | the kind of the instance |
| `default` | string | always, `none` included | the access: `none`, `read`, `write` or `send` |
| `folders` | array of strings | only when the instance exposes a folder | the folders it exposes |
| `agents` | object, agent name to access | only when the caller is the operator and an agent has an entry, `none` included | the access of each agent that has one |
| `needs_reconnect` | boolean | only when true | the sign in must be renewed |
| `tokens_unreadable` | boolean | only when true | the stored tokens cannot be read |

A pointer such as `/name`, `/kind` or `/default` resolves on every entry. `/folders/0`
and `/agents/<agent>` resolve only where the field is present. A boolean absent from
an entry means false.

`default` is the access of the instance for an operator, and the access the caller
itself holds for an agent, which sees no `agents`. The agent view carries
`needs_reconnect` and `tokens_unreadable` too, computed for every caller and pinned by
`core/connectors/listing_agent_test.go`.

Every connector family serves this same listing. Each declared connector gets its own
`list` verb (registered in `connectorVerbs.commands`, `core/host/connector_cmd.go`),
which calls `connectorVerbs.list` (`core/host/connector_cmd.go`), which encodes the
`[]connectors.Listing` of `Service.Visible` (`core/connectors/service.go`, type
`Listing` in `core/connectors/instance.go`).

`core/host/connector_list_json_test.go` pins the text: a renamed field, a `null` for
the empty listing, a dropped `omitempty` on `folders` or `default`, a reordered
catalogue or a changed type fails that test. The two flags `needs_reconnect` and
`tokens_unreadable` are not set by that rig: `core/connectors/listing_agent_test.go`
pins their names and their `true` value, so a renamed flag fails that test instead.
`core/host/connector_list_agent_test.go` pins the agent view. A plugin that binds a
pointer to this listing checks the pointer against this shape.

## Registration order

The host builds its command registry once, at startup, in a fixed order:

1. The host verbs, all of them, so a plugin can never displace one.
2. The plugin memory verbs, in the order the plugins registered them.
3. The contributed commands, in gateway order: the order in which the gateway plugins are declared, as `GatewayHub.Kinds()` lists them. It never depends on which gateway came up first or on a `Retry`. A contributed command's path starts with its gateway's kind, so two different gateways never overlap. Two gateway plugins declaring the same kind are not both used: the first declared owns the kind, and the later one is refused at startup with a notice, before anything is built. If the first cannot come up, the kind stays down; the later declaration is not tried in its place.

The first command to claim a path wins. A later command whose path overlaps it, that is, extends it or is extended by it, is set aside: the host prints a notice that names both paths and starts anyway. The overlap rule applies on every channel and in every family.

A plugin command whose first word is a core command family is set aside with a notice that names the family. The memory channel is the one exception, and it is closed: it admits only verbs whose first word is `memory` or `skill`, the two open families. A memory verb outside them, whether its first word is a gateway kind, a host family or any other word, is set aside with a notice that names the verb and says the channel admits only those two families. A memory verb inside them may add to the family, with the access level it declares (an admin verb stays admin), but never overlaps a command the host registers there. Two memory verbs that overlap are resolved by declaration order: the first declared keeps its path, and the later one is set aside with an overlap notice, in either mount order. Contributed commands get no open family, so they cannot reach `memory` or `skill`. Since the memory channel admits nothing outside those two families, a gateway command and a memory verb can never share a path, whichever is declared first. A refused verb reserves nothing: a memory verb set aside leaves its first word free, so a connector of that family still loads. The connector families are registered before the contributed commands, so a gateway command whose first word is a connector family is set aside with a notice that names the connector family, once per kind however many of its commands are declared, and the connector stays hosted. A connector refused at startup is named in a notice. For the causes the host names (an invalid name, a reserved family, a family already taken, a catalogue or directory that would take a host file, a missing resource), the notice gives the cause in the language of the host. Any other fault of the declaration, such as a missing function, a function declared twice, an occupation window whose from or to is not a value the operation declares, or a reserved verb or setting, makes the notice say the connector was refused at startup and point to the log, which holds the cause.

## Connectors

A connector plugin brings an external capability an agent reads from or acts
on: a drive, a bucket, a calendar, a mailbox. It declares and herrscher does
everything else, the same way for every connector, with no change to the core:

| The plugin declares | herrscher derives |
|---|---|
| a family, such as `drive` | the verbs `<family> <operation>` on the command line and the daemon, the operator's verbs `<family> list\|log\|grant\|remove\|add\|usage\|prune`, and a line in `herrscher health` |
| its kinds, each with its sign in | `herrscher <family> add <name> --kind <kind>` in your terminal, which asks each secret without echo or reads it from `--<key>-env`, never from a flag, and stores it in the vault as `connector.<family>.<name>`; for a kind that signs in through a link, the add a session asks for, with the link posted to you alone |
| each operation's effect: read, write, send or admin | a read runs under read access and gets a [self tool](self-tools.md); a write needs write access and is [asked](approvals.md) every time, of a steward and a bypass session too; a send needs send access and runs at once under it, with no question per call, the grant being the approval; an admin operation is yours alone and never asked on a session's behalf |
| an operation declared `Proposable` | for a session, the verb `propose-<op>`, which writes nothing and asks nothing: the proposal waits in the family's ledger, and you decide with `proposals`, `keep` and `ignore`, which are yours alone |
| an operation with an occupation window (its `from` and `to` parameters) | the occupations of that window with the call, the active scheduled runs of herrscher, so the plugin can check a slot against them; an invalid or oversized window receives none |
| a parameter marked `OperatorOnly` | the refusal of any call or proposal of a session that gives it, before any question: only you give it |
| each parameter's role | the instance and the access the agent holds on it, none, read, write or send, granted by you alone; paths checked inside the folders the instance exposes before any question; local files opened in the session's worktree only, never through a link, a FIFO, `.git` or a file that steers the agent; the canonical subject of the question |
| nothing more | the [journal](drives.md#the-journal) of every call, under the session's incarnation, written before the result is returned, within the quota of the session's delegation tree |

herrscher never hands the plugin a verb, a session, an access, a question nor
a local path of a session: each call reaches it checked, and it returns JSON
data or a stream. Its own files, such as a vendor configuration, live in the
directory herrscher keeps for the family, `<family>s/` beside `state.json`,
which its kinds and its hooks receive. That directory also holds the family's
catalogue, its secrets, its journal and its ledger: a connector is compiled
into herrscher and runs with your rights, so it is trusted by construction,
like every plugin, and nothing but its own code keeps it to its own files.

A forge plugin, such as the GitHub one, may declare a connector family as well as its
forge port: `Plugin.Connector` is set beside `Plugin.Forge`, whatever its category.
`contracts.Default.Connectors()` lists every plugin that declares one, so the host
finds the family of a forge the same way it finds any other connector. The family
name is the forge kind, `github` for GitHub, and its connections are the
instances that name the repositories a session may reach through that forge.
`herrscher connect github` creates the connection `github` (see
[GitHub connection](github.md)). A forge port receives its credentials for one
call, from the connection that covers the repository of that call: no plugin
keeps a token between calls, and no environment variable or CLI login supplies
one.

The kind that signs in interactively declares where its forge host comes from.
`HostSetting` names the setting that holds the host of an instance, `DefaultHost`
is the host an instance reaches when it sets none, and `Pages` holds the install
and revoke web pages that `herrscher connect` shows as given. `ForgeHostOf`
resolves the host: the host setting when it is set and not blank, else
`DefaultHost`, and a kind with neither is refused with `ErrInvalidForgeHost`. A
default host needs a host setting, and `Pages` is allowed only on an interactive
kind, with https URLs that name a host.

A connector is refused at startup, logged and left out, while the daemon
starts without it, when its declaration fails its check (an operation named
like a verb herrscher gives every family, such as `list` or `grant`, or a
setting keyed like a flag of `add`, such as `kind` or `folders`, included),
when its family is a verb of herrscher or of an earlier connector, or when
its catalogue would take the name of a file herrscher keeps in that
directory, as the families `secret` and `operator-post` would. For the causes the host names, the notice gives the cause in the host's language and does not repeat the English error text; for any other fault of the declaration, it names the connector and points to the log.

Writing one takes a declaration and one function per operation:

```go
func init() {
	target := contracts.OperationParam{Name: "book", Help: "notes.param.book", Role: contracts.ParamTarget, Required: true}
	key := contracts.OperationParam{Name: "key", Help: "notes.param.key", Role: contracts.ParamScopedPath, Required: true}
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "notes", Category: contracts.CategoryConnector},
		Catalog:  locales,
		Connector: contracts.NewConnector("notes",
			[]contracts.ConnectorKind{{Name: "memory", Help: "notes.kind.memory"}},
			openNotes,
			contracts.NewOperation(contracts.OperationSpec{Name: "get", Help: "notes.op.get", Effect: contracts.EffectRead, Params: []contracts.OperationParam{target, key}}, getNote),
		),
	})
}
```

That is `herrscher notes get <book> <key>`, a `notes_get` self tool, `notes
list`, `notes grant`, the journal and the rest. The contract and its checks
are in herrscher-contracts (`connector.go`, and `connectortest` for the
plugin's own tests); [herrscher-rclone-drive] is the reference connector, and
[Drives](drives.md) what it looks like to the operator. A kind that signs in
with OAuth runs its browser sign in on the host. `herrscher <family> add` run
from a terminal prints the authorization link and opens it in the browser of
that terminal's machine when the system has an opener. The redirect comes back
to a port the system picks, on `127.0.0.1` or `localhost`, so the browser must
run on the machine that holds the sign in. The sign in uses PKCE and a `state`
compared in constant time, waits a bounded time, and admits one sign in at a
time per family in each process (the daemon's and the terminal's). The listener
closes on success, failure, deadline and
cancellation. The tokens go to the vault, as the entry `oauth.<family>.<instance>`
(see [Secrets](secrets.md)). The plugin reads only its access token, under
`ConnectorAccessToken`: the host refreshes it before it expires and never hands
the refresh token out. A provider that refuses a refresh with a code the RFC names (a 400 or a 401 whose JSON body says `invalid_grant`,
`invalid_client` or `unauthorized_client`) drops the tokens of that instance: `list` then marks it to reconnect,
until it is removed and added again, and the operator is told so. A refusal that names no such code (a 401, a 403, or a
400 with another body, such as a gateway page) keeps the tokens, marks the instance to reconnect in the same way, and
warns the operator once. If that one notice was not received, `list` still shows the mark, because the mark lives in the
vault entry and survives a restart. The host does not ask the provider again for a marked instance, so an unclear
refusal never retries forever and never erases a token by itself. `remove` waits for a refresh of that instance that is
in flight, so the tokens it drops are not written back. The operator can cancel that wait: the `remove` then fails
with a busy error, and it has dropped nothing. Any other failure (a 5xx, a 429, an unreadable answer or a network
error) keeps the tokens and fails the call as transient. The other instances keep working.
A session that runs `add` for
such a kind asks the operator first, as for any kind. Once the operator allows
it, the daemon runs the sign in, and the link goes to the operator alone, through
the private channel of the session's gateways, never into a turn, a history, a
transcript or an event. `herrscher <family> remove` deletes the tokens of the instance. When the kind declares a `RevocationURL` on its OAuth endpoint (RFC 7009), herrscher first asks the provider to revoke the refresh token, or the access token when the instance holds no refresh token. That request is a form POST with `token`, `token_type_hint` and `client_id`, it must reach an https URL with a host, it follows no redirect, and it waits at most 10 seconds. A sync or a refresh of the same instance waits for that revocation to finish. The tokens are erased and the instance removed when the provider confirms the revocation or refuses it; a refusal, a timeout or a failed request still erases the tokens. The operator is then told to revoke them in the provider's account, and the catalogue keeps that mark on the instance until it is removed, so that a second `remove` repeats the warning. A kind that declares no `RevocationURL` gets no call to the provider.

`remove` bounds the whole removal to 30 seconds from the start of the call: the wait for a sync of the instance to end, the revocation, the erasure of the tokens and the connector's `Forget`. Ctrl-C ends the wait for a sync that is running, but it does not interrupt the revocation or the erasure, so that the tokens are never left half erased. The erasure and `Forget` must honour the context they are given, since herrscher never leaves them running in a goroutine it abandons: `Forget` runs once no sync of the instance runs and its tokens are gone. When the removal runs past the bound, or `Forget` returns an error, `remove` fails with an error that names the instance and asks to run `remove` again, and, when the provider did not confirm the revocation, asks to revoke the tokens in the provider's account too: the instance stays listed, and the second `remove` finishes the job. A `Forget` that returns nil within the bound lets the removal go on, with no such error.

## Languages

Operator warnings follow the operator language, read live at the moment they are printed. A warning about a named session uses the language recorded for that session, or the live operator language when none is recorded; operator-level warnings always use the operator language.


## Managing the compiled-in set

The same binary manages its own plugin composition (the `manage/` package). Four verbs (`setup`, `plugin`, `update`, `install`) compose and maintain the compiled-in plugin set. They do **not** run the runtime; they edit **`plugins.go`** (the blank-import list between the `herrscher:plugins` / `herrscher:end` markers) and rebuild.

Plugins are compiled **into** the single binary (the xcaddy pattern): you add a blank import and rebuild, and there is no dynamic loading. Each plugin self-registers into the global `contracts.Default` registry from its `init()`. For authoring your own plugin, see Writing a plugin.


### `setup`: compose the stack from a catalog

`herrscher setup run` builds a fresh plugin stack from a built-in **catalog** of published modules, picking **one kind per category** (gateway / backend / memory / orchestrator / extractor / skills / compactor).

`herrscher setup run --yes` writes the batteries-included **default stack**:

| Category | Kinds | Default kind | Module |
|----------|-------|--------------|--------|
| Gateway | `discord` \| `telegram` | `discord` | herrscher-discord-gateway, herrscher-telegram-gateway |
| Backend | `claude` \| `codex` \| `cursor` \| `grok` \| `antigravity` | `claude` | herrscher-claude-backend |
| Memory | `obsidian` | `obsidian` | herrscher-obsidian-memory |
| Orchestrator | `basic` | `basic` | herrscher-orchestrator |
| Extractor | `llm` | `llm` | herrscher-llm-extractor |
| Skills | `superset` | `superset` | herrscher-superset-skills |
| Compactor | `jev` | `jev` | herrscher-jev-compactor |

The extractor is what turns the basic orchestrator into a **Learner**. Without one the host keeps the plain persist-only `Curator`.

The skills plugin builds no port at all: it contributes playbooks, and it costs nothing to keep in a build that does not need them: its factory declines on a machine without Superset, so all it adds there is one line at startup saying so.

It rewrites `plugins.go` to exactly the chosen set, seeds a `.env` from `.env.example` (never clobbering an existing one), then `go get`s each external module, runs `go mod tidy`, and rebuilds. **If the build fails it restores the original `plugins.go`.**

#### Interactive or scripted

Run on a terminal with no stack flag, `herrscher setup run` opens the interactive setup (see [install](install.md)). Pass `--yes` or any stack flag to compose the stack without prompting: this is the path for scripts, CI and services. Without a terminal and without either, `setup` exits with an error pointing at `--yes`.

#### Config-only mode

When `setup --yes` runs without `--host` and finds **no source checkout** (the common case for a pacman-installed `herrscher`, whose plugins are already compiled in) it runs in **config-only** mode: it skips the rewrite and the rebuild, then points you at `herrscher serve`.

#### Examples

```bash
herrscher setup run                                                        # interactive setup on a terminal
herrscher setup run --yes                                                  # the default stack, no prompts, then build
herrscher setup run --list                                                 # print the module catalog and exit
herrscher setup run --memory none --orchestrator none                      # drop a category ("none"), no prompts
herrscher setup run --backend claude --with github.com/acme/extra-plugin   # pin an extra module
herrscher setup run --yes --no-build                                       # rewrite plugins.go + seed .env only
```

#### Flags

| Flag | Meaning |
|------|---------|
| `--gateway K` | Choose the gateway kind (or `none` to drop the category). |
| `--backend K` | Choose the backend kind (or `none`). |
| `--memory K` | Choose the memory kind (or `none`). |
| `--orchestrator K` | Choose the orchestrator kind (or `none`). |
| `--extractor K` | Choose the extractor kind (or `none`). |
| `--skills K` | Choose the skills kind (or `none`). |
| `--compactor K` | Choose the compactor kind (or `none`). |
| `--with MODULE[,MODULE]` | Pin extra module paths verbatim, separated by commas. |
| `--list` | Print the catalog and exit. |
| `--no-build` | Stop after writing `plugins.go` (and seeding `.env`). |
| `--no-trial` | Skip the short prompt sent to each chosen backend at the end. |
| `--host DIR` | The host source checkout to rewrite. `setup` fails when it holds no `plugins.go`, instead of falling back to another checkout. |
| `--yes` | Skip the interactive setup; take flags/defaults silently. |

Passing any stack flag (`--gateway/--backend/--memory/--orchestrator/--extractor/--skills/--compactor/--with`) counts as non-interactive intent and skips the interactive setup. In that mode `setup` takes no section name, and `--no-build` and `--no-trial` are refused outside it.

### `plugin`: list / add / remove

```bash
herrscher plugin list                              # catalogue, grouped by category
herrscher plugin add github.com/acme/slack-gateway # blank-import, go get, tidy, build
herrscher plugin rm github.com/acme/slack-gateway
herrscher plugin add backend/grok                  # the same, by category and kind
```

| Subcommand | Effect |
|------------|--------|
| `list` | Print the catalogue of installable plugins grouped by category, each marked compiled in or not. With a host, it lists the plugins in `plugins.go` and then the catalogue entries not in it. Works without a host. |
| `add MODULE` | Add the blank import, `go get`, `go mod tidy`, rebuild. |
| `remove MODULE` (alias `rm`) | Remove the blank import and rebuild. |
| `pin` / `unpin MODULE` | Record or drop the pin that `herrscher update` respects. |

`MODULE` takes three spellings. The full module path (`github.com/acme/slack-gateway`) is used as it is. `category/kind` (`backend/grok`) names a catalogue entry, and a bare kind (`grok`) does too. A bare kind that two catalogue entries share is refused, and the error lists the `category/kind` choices to pick from. An unknown name is refused and points to `herrscher plugin list`. Each form takes an optional `@version`, except `remove`.

Commands that edit `plugins.go` need a host. The host is the herrscher checkout in the current directory, or the one named by `--host DIR`, or the one set once with `herrscher config set --key source --value <checkout path>`. When none is found, the error prints that command.

`--no-build` writes `plugins.go` without rebuilding the binary.

### `update`: refresh the plugin modules

```bash
herrscher update                                   # go get -u every plugin, tidy, rebuild
```

`herrscher update` refreshes the **plugin** modules, the counterpart to `herrscher service update`, which pulls the **host's own** source. See [System service](service.md) for the host-side update.

### `install`: build then hand off to the service installer

```bash
herrscher install -- --health-addr :8787           # build the host, then delegate to `service install`
```

`herrscher install` builds the binary then forwards everything after `--` to `herrscher service install`, and it never reimplements the systemd/launchd glue. For what `service install` does per OS, see [System service](service.md).

### Relationship to the runtime CLI

These verbs are distinct from the runtime commands (`serve`, `bridge`, `session`, `agent`, `service`) documented in the CLI reference. The runtime CLI drives a running daemon; the management verbs shape which plugins that daemon is built from.

### See also

- Writing a plugin: implement a contracts port and register it.
- The plugin model: the categories and how they self-register.
- Layout & wiring: how the module and its plugin siblings fit together.

[herrscher-discord-gateway]: https://github.com/Herrscherd/herrscher-discord-gateway
[herrscher-telegram-gateway]: https://github.com/Herrscherd/herrscher-telegram-gateway
[herrscher-claude-backend]: https://github.com/Herrscherd/herrscher-claude-backend
[herrscher-codex-backend]: https://github.com/Herrscherd/herrscher-codex-backend
[herrscher-cursor-backend]: https://github.com/Herrscherd/herrscher-cursor-backend
[herrscher-grok-backend]: https://github.com/Herrscherd/herrscher-grok-backend
[herrscher-antigravity-backend]: https://github.com/Herrscherd/herrscher-antigravity-backend
[herrscher-pixellab-backend]: https://github.com/Herrscherd/herrscher-pixellab-backend
[herrscher-obsidian-memory]: https://github.com/Herrscherd/herrscher-obsidian-memory
[herrscher-orchestrator]: https://github.com/Herrscherd/herrscher-orchestrator
[herrscher-superset-skills]: https://github.com/Herrscherd/herrscher-superset-skills
[herrscher-jev-compactor]: https://github.com/Herrscherd/herrscher-jev-compactor
[herrscher-rclone-drive]: https://github.com/Herrscherd/herrscher-rclone-drive
