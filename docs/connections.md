# Connections

A connection is an external account the daemon acts through: a Claude
subscription, a Codex profile, a provider key, a connector login. Each one is
named `type:name`, such as `claude:max-1`, `codex:work`, `github:perso` or
`claude:work` when it was declared by hand.

A connection carries no secret. Its secret stays where it was stored (the vault
for connectors, the account directory for profiles, the configuration for
provider keys, see [Secrets](secrets.md)), and the connection is the reference a
session uses to find it. `herrscher connection list` never prints a token, a
key or a password, in text or in JSON.

## Where connections come from

A connection is either computed or declared.

Computed connections are read each time the list is needed, from the places
that already hold the accounts:

| Source | Connections | Identifier |
|--------|-------------|------------|
| Accounts | One per Claude or Codex profile in the account store | `claude:<profile>`, `codex:<profile>` |
| Provider keys | One per provider pool of the `keys` configuration that the local proxy serves, for the vendors that pool covers | `provider:anthropic` (type `claude`) |
| Connectors | One per connector instance of each connector family | `<family>:<instance>`, such as `github:perso` |

A provider key appears under the identifier `provider:<provider>` and the vendor
type it serves: the `anthropic` pool is the `claude` connection, the `openai`
pool the `codex` connection, the `xai` pool the `grok` connection. The proxy must
be enabled, and the pool must be listed under `keys.providers`.

Deleting the account, the pool or the connector removes its connection from the
list: nothing else needs to be cleaned up.

A declared connection is created with `connection add` for a vendor type
(`claude`, `codex` or `grok`) or for a connector family (`github`, `gmail`, and so
on), such as `connection add github --owner sam --default` or
`connection add gmail:perso --owner sam`. It has no account behind it: the daemon
keeps the connection and its owner, and the secret still comes from the place
its vendor or family stores it. A declared connection is listed as long as the
daemon keeps it.

## Owner, default and marks

Every connection has an owner, a person of the daemon or an organisation written
`org:<name>` (see [Organisations](organisations.md)). A computed connection is
owned by the local person (`local`). A declared connection is owned by the person
given with `--owner`, and `local` when the flag is absent. An unknown owner is
refused with `ErrUnknownPerson`.

A connector connection is owned by the person of the session that added it, and
by `local` when the add runs from a terminal. The owner is not a parameter of
`<famille> add`: a session does not choose whose credential it adds. With
`--default`, the add also makes the new connection the default of that owner and
type, as `connection add --default` does.

The daemon keeps these marks per connection in its state:

| Mark | Meaning |
|------|---------|
| `owner` | The person who owns the connection. |
| `declared` | The connection was created with `connection add`, so `remove` may delete it. |
| `default` | The connection is the default of its owner and its type. An owner has at most one default per type. |
| `lastUsed` | When a session last resolved the connection. It is written at most once per minute. |

Making a connection the default of its owner and type takes the mark from the
connection that held it, and other owners keep theirs. A default that no longer
exists is simply not used: its owner and type then have no default.

A mark whose connection no longer exists is ignored when read. Marks are pruned
only by a write to the connections, never by a session start: a session that
resolves a connection leaves every other mark in place, including the default of
a connector.

## Sharing

The owner of a connection, and any person holding the `administrer` level on
it, holds the Gérer right: they can share the connection, end its grants and
read its journal. The super admin and the local principal of the daemon's own
socket always hold it too. The `connection` verbs are also gated by role, so
for now only a person with the `owner` or `operator` role reaches them, even
when they hold `administrer` on a connection.

`connection share <type:name> <person> [--access <level>]` gives a person,
named by their identifier, a level on the connection. The level is one of
`lire`, `écrire`, `envoyer` and `administrer`, `lire` by default. A share is kept
in the daemon state with the person who granted it and the time it was made.
Sharing again with the same person replaces the level, and a changed level ends
the grants the old one gave, so the next turn of their session leases at the new
level.

`connection unshare <type:name> <person>` removes the share and ends the grants
that person holds on the connection, then prints how many it ended.
`connection list --shared` lists the shares the caller can see: every share for
the super admin, and for anyone else the shares of the connections they hold the
Gérer right on.

Each share records its origin: `command` for a share made with `connection share`,
`always` for an answer of "always" to an access question, and `chat` for an
answer to a `connection request`. `connection list --shared`
prints the origin in its text and JSON forms, and never a token.

A share belongs to the connection it names. Removing the connection, or a
connection that is no longer listed when the marks are tidied, drops its shares,
and so does attaching the connection to another owner.

A person without a share on a connection gets no lease on it and no token from
it, relayed or not, so their session is refused with a message naming the
connection and saying the owner shares it with `connection share`.
The same refusal comes before the daemon reads the limits of a token connection,
so a person without a share learns nothing of the token's state.
The owner leases the connection at the `administrer` level. Another person
leases it at the level of their share, and the share's last use is written when
a lease is issued from it, not on each call.
Provider keys (`provider:<provider>`) and gateways (`gateway:<vendor>`) belong to
the daemon configuration, not to a person: they are not shared, and every
session leases them at the `écrire` level.

## Access questions

A lease for a person who holds no share on a connection is refused at once, with
a message naming the connection and the missing share. The lease never waits for
the owner. In the same instant the daemon opens an access question for that
person and that connection, at the level the lease needs: `administrer` for the
raw token of a connection. A lease routed through a gateway asks for `lire`
whatever the backend will do with it, because the daemon does not know the level
of a routed lease when it launches the backend.

The question is posted in the owner's most recently active live session, as an
approval prompt with three buttons: `once`, `always` and `deny`. It also appears
in `approve list`, and any client can answer it:

- `approve allow <id>` answers `once`.
- `approve allow <id> --always` answers `always`.
- `approve deny <id>` answers `deny`.

If the owner has no live session, the question stays pending until it expires
after 24 hours. While a question is pending for the same connection, person and
level, a further refusal opens no second question. The person tries again once
the owner has answered.

Only the owner of the connection, or a person holding the Gérer right on it, can
answer, from a button or from `approve`. A button press carries the identity of
the person who clicked, and the host checks that identity as it checks a typed
command. Anyone else is refused, and the question stays open.

The answers persist in the state:

- `once` grants that person the connection at that level for one hour. The first
  lease of that person at that level spends the grant. If the backend cannot be
  built after the grant was spent, the grant is given back. A grant not spent in
  an hour expires. A later `once` at the same level replaces an earlier one, and
  a `once` at another level leaves it in place.
- `always` writes a share at the requested level, with the origin `always` and
  the answerer as the person who granted it. Later leases come from the share.
- `deny` refuses that person the connection for 24 hours. While it lasts, the
  question is not asked again and leases are refused. A denial also drops the
  `once` grant that person still holds on the connection. Creating a share for
  that person clears the denial.

A question that expires without an answer persists nothing: the next refusal
asks again.

`connection request <type:name> [--access <level>]` opens the same question for
the caller, from a chat or a terminal, with the origin `chat`. A person who already
owns the connection or holds a share on it gets a message saying so, without a
question. The level is one of `lire`, `écrire`, `envoyer` and `administrer`, `lire`
by default; any other value is refused with the list of levels. An unknown
connection is refused at once. An agent may run `connection request`, and only
that: it cannot share, unshare, add or revoke a connection.

A one-shot seed (`herrscher session seed` run without the daemon) refuses its lease
directly, without a question, because no owner is present to answer one. A
seed started by the daemon asks the owner like any other session.

The four levels are global to the contracts: the list of levels a connection
offers is therefore this same list, for every connection type.

## Commands

| Command | What it does | Who runs it |
|---------|--------------|-------------|
| `connection list [--json]` | Lists the connections with their identifier, type, owner, default, last use and origin (`computed` or `declared`). With `--json`, a declared connection whose key the vault holds also carries `keyStore`, which is `vault` (the only store herrscher keeps keys in today), for every caller that can list it, and `issuer`, the service that issues its key as the backend declares it. It also carries `keyHint`, as set out below. The person linked as the owner of that connection gets it, and so does a human caller holding the `owner` or `operator` role, whether or not that caller is linked to a person (the local socket is one). A session never gets it, and any other caller gets no hint for that connection. The hint is the public vendor prefix when the key starts with one of `sk-proj`, `sk-ant` or `sk`, followed by the last four characters of the key, for example `sk-ant…4f2a`; for any other key it is the last four characters alone. A key shorter than twenty characters has no hint. A vault that cannot be read leaves the hint empty and logs a warning that never contains the key, and the list still answers. The full key never appears in any output. | `owner`, `operator` |
| `connection add <type[:name]> [--owner <person>] [--default] [--token]` | Declares a connection of a vendor type or of a connector family for an owner. The name defaults to the owner's identifier. `--default` makes it the default of its owner and type, and drops the default it replaces. `--token` reads a Claude OAuth token from the prompt and stores it in the vault (see [Claude tokens](#claude-tokens)). | `owner`, `operator` |
| `connection remove <type:name>` | Deletes a declared connection and its token, unless a live session uses it. Refuses a computed connection and names the path that removes it. | `owner`, `operator` |
| `connection default <type:name>` | Makes a connection the default of its owner and type. | `owner`, `operator` |
| `connection list [--shared] [--json]` | With `--shared`, lists the shares the caller can see (see [Sharing](#sharing)). | `owner`, `operator` |
| `connection share <type:name> <person> [--access <level>]` | Gives a person a level on a connection. | Gérer right on the connection |
| `connection unshare <type:name> <person>` | Removes a share and ends the grants it gave. | Gérer right on the connection |
| `connection revoke [<type:name>] [--session <session>]` | Ends the relayed grants of one connection, or of one session with `--session`, and prints how many it ended. See [Relayed calls](#relayed-calls). | Gérer right on the connection; with `--session` alone, the person of that session or the super admin, within the `owner` and `operator` roles |
| `connection request <type:name> [--access <level>]` | Asks the owner for access on behalf of the caller (see [Access questions](#access-questions)). | Any person with a session; an agent may run it |
| `connection log <type:name> [--limit N] [--json]`, `connection log --group [--limit N] [--json]` | Shows the relayed calls of a connection, oldest first, the last `N` (50 by default). With `--group` and no connection, shows the calls of each connection you manage, within a cap of 500 calls in all. | Gérer right on the connection |
| `connection move <type:name> --to org:<name>` | Moves the connection into an organisation, keeping its shares. Refused unless the caller is an admin of that organisation (see [Organisations](organisations.md)). | Gérer right on the connection, and admin of the organisation |

A computed connection is created by the verb of its source:

- A profile: `herrscher account add`, removed with `herrscher account remove`. The add
  also lists the vendor's models once the login succeeds. Run again on a profile that is
  disconnected, it opens the login of that profile again. A profile that is connected, or whose
  state cannot be read, is refused as already existing.
  `herrscher account list`, `default`, `label` and `remove` also run in the daemon, for the
  app. `label` names an account for display, up to 64 characters with no control character
  and no invisible or direction-changing character, and an empty text clears the name. `remove` refuses an account that a running session uses.
  With `--host <host>` it connects the profile on a registered host instead, see
  [Remote sessions](remote.md#using-an-account-connected-on-the-host).
- A provider key: the `keys.providers` section of the configuration.
- A connector: its family's add verb (`<famille> add`, with `--default` to make
  the new connection the default of its owner and type), removed with its
  family's remove verb (`<famille> remove`).

A connector add from a terminal stores the connection, then asks the daemon to
make it the default (`connection default`) when `--default` is given. These are
two writes, not one: if the daemon cannot be reached after the add, the
connection exists without the default, and the command prints the remedy
`herrscher connection default <id>` to run once the daemon is up.

## Errors

- `connection add` for an identifier already listed is refused with
  `ErrConnectionExists`.
- `connection add` for an owner no person holds is refused with
  `ErrUnknownPerson`.
- A connector add whose identifier a declared connection already holds is
  refused with `ErrConnectionExists` before the catalog is written, from a
  session and from a terminal alike. An OAuth sign-in that finds such a
  connection declared meanwhile is undone.
- A terminal connector add and a `connection add` take the same lock on the
  connection identifiers, a dotted file beside the state file. The lock is held
  only for the recheck of the identifier and the catalog write, never while the
  terminal asks for a secret, runs a sign-in or waits for the browser. The
  recheck runs under the lock just before the write, so a declaration and an
  add of one identifier are serialized: one of them succeeds and the other is
  refused with `ErrConnectionExists`. A `connection add` waits only for that
  short section of a terminal add, never for a prompt. A terminal sign in whose
  add is refused this way forgets the files its own sign in wrote, and leaves
  the declared connection as it was.
- `connection add` for a type that is neither a vendor (`claude`, `codex`,
  `grok`) nor a connector family is refused, and so is a name the profile rules
  reject.
- `connection add` for an identifier held by a computed connection is refused with
  `ErrConnectionExists`, as is one already declared.
- `connection remove` on an unknown identifier, and `connection default` on a
  connection that does not exist or is not listed, are refused with
  `ErrConnectionUnknown`.
- `connection remove` on a computed connection is refused with
  `ErrConnectionManaged`, and the error names the path that removes it:
  `account remove`, the `keys.providers` section, or the family's remove verb.
- `connection remove` on a declared connection that a live session is bound to is
  refused with `ErrConnectionInUse`. The refusal names the session: close it or
  change its connection, then remove the connection again.

A session never runs these verbs, even one granted `steward`. A gateway identity
that holds no role is refused them, and so is an agent: no role grant of the
agent covers the connection verbs, so the allow list refuses it.

## Where a session finds its connection

When a session starts, the daemon resolves its connection and touches its
`lastUsed` mark:

- A session that was bound to a connection keeps it, even when the default of
  its type moves. If that connection no longer exists, the session is reported
  with `ErrConnectionUnknown` instead of silently switching to the default.
- A session with no bound connection uses the default of its owner and vendor
  type. When that type has no default, the session runs without a connection.
- The live set used for the lookup is the full set: computed connections and
  declared ones together.

No session binds a connector connection. A session resolves only the default of
its vendor type, so the default of a connector, such as `github:perso`, is never
bound to a session, and a connector default never changes which connection a
vendor session gets.

While a session is bound to a declared connection, `connection remove` refuses
that connection with `ErrConnectionInUse`. The remove verb of a connector does
not check the bindings: removing a connector instance removes its connection from
the list.

## Repositories covered by a connection

A connector connection with folders named `owner/name`, such as a GitHub
connection, covers those repositories and no others. A GitHub connection made without
`--folders` covers none. A forge operation asks the
connection to admit the repository at the level it needs before it reaches the
forge. The repository is canonicalised first: letters are lowercased, it must be
exactly `owner/name`, and `..` in either part is refused.

The repositories a host lists keep only those a connection covers. A forge
repository that no connection's folders name is not listed, and a connection
without folders lists none.

A repository that no connection covers at the level asked is refused for
everyone, the operator included, with the same message whether the repository is
unknown or forbidden. Each refusal is journalled without any token. The token of
an admitted operation is the one saved for the covering connection, never the
token of another connection.

## Claude tokens

A `claude` connection can hold a long-lived OAuth token, so the machine runs
Claude without signing in again. Create one with `claude setup-token`, then:

    herrscher connection add claude:work --token

The token is read from a prompt without echo. It is never an argument, never
printed, never logged, and never written to a profile file or to the
configuration. It is stored in the vault under `claude-oauth.<identifier>`, where
the identifier is the part after the colon (`claude-oauth.work`). `--token` applies
only to a `claude` connection and refuses an empty value.

A session bound to a token connection receives the token through the relayed
calls described below, never in its environment, when the key proxy runs and the
backend declares its upstream. Without the proxy, the session receives
`CLAUDE_CODE_OAUTH_TOKEN` in its process environment. A session without a token
connection keeps the local profile. `connection remove` deletes the connection, then its token from
the vault; a refused removal keeps both. If the token cannot be deleted, the
connection stays removed, the token stays in the vault, and the error prints the
`herrscher vault rm claude-oauth.<identifier>` command that deletes it: nothing is
repaired automatically.

A declared connection can be chosen for a session only while its token is in the
vault. `session create --connection <type:name>` refuses a declared connection
that holds no token, and names the `connection add <type:name> --token` command
that stores one. A session already bound to such a connection refuses to launch
when its token is missing, and never falls back to the default account: store the
token again, then start the session.

Before a session starts on a token connection, the daemon reads the limits of the
token, with the same reader as the usage display. The read runs with the token as
the only Claude credential, never with the daemon's environment:

- A token with no quota left in its current window refuses the start, with the
  remedy `connection default <type:name>` to make another connection the default,
  or waiting for the window to reset.
- A token that Claude refuses, because it has expired or was revoked, refuses the
  start too, with the remedy: recreate the token with `claude setup-token`, then
  run `connection add <type:name> --token` with the new token. The message names
  the connection and never shows the token. A refused reading is stored but never
  reused: the next start asks the vendor again, with the renewed token.
- Any other outcome starts the session: limits that cannot be read for another
  reason (network, server error, rate limit, or a permission refused with a 403)
  never refuse it, and the vendor decides.
- An explicit `--account` skips the token check: the profile is the one that runs.

When the default Claude connection of the session's owner holds a stored token,
the account fallback leaves a new session on it, even when its quota is spent. The
spend of such a session is recorded under the label `connection:<type:name>`, not
under a profile.

Reading the limits of a token depends on the `herrscher-claude-backend` plugin
reading `CLAUDE_CODE_OAUTH_TOKEN` before any profile, and herrscher pins the plugin
to the commit that does so. Herrscher sends a token session only
`CLAUDE_CODE_OAUTH_TOKEN`. The plugin then removes `ANTHROPIC_API_KEY`,
`ANTHROPIC_AUTH_TOKEN` and `CLAUDE_CONFIG_DIR` from the environment of the Claude
CLI, so they are absent rather than empty, and no inherited credential or profile
wins. A session without a token keeps those variables as the host gives them.

For a token session the Claude CLI reads its configuration from `~/.claude`, the
transcripts included: the daemon's `CLAUDE_CONFIG_DIR` is not passed to those
sessions, so their history is not written to the profile directory.

A session handed off to a session of the same vendor keeps the connection of its
source, and the new session is bound to it before its first message.

Not covered yet: balancing sessions across several token connections, and the
usage display does not list token connections.

## What the verbs do not do

The `connection` verbs manage the declared connections and the marks. They
never create or delete a computed connection: adding a profile, a provider pool
or a connector stays with the verb that owns it.

## Relayed calls

A session that uses a connection never receives the vendor key. The daemon
grants the spawned CLI a proxy token (`hsk_` followed by random bytes) and a
loopback base URL. The CLI sends its requests to that URL with the token; the
proxy checks the token, swaps it for the real credential and forwards the call
to the vendor. A call is journaled under the credential it spends: a call made
with a provider key goes under `provider:<provider>`, even from a session bound
to an account profile, and a call made through a gateway goes under
`gateway:<vendor>`. `connection list` does not show gateways, but
`connection log` and `connection revoke` accept their identifier.

A connection of a token type joins the same path. Its session receives a grant
token in its token variable and the loopback base URL in its gateway variable,
and the proxy substitutes the stored OAuth token as `Authorization: Bearer` on the
way to the upstream. The journal names the connection, never the token. This
applies when the key proxy runs and the backend declares both its upstream and its
gateway; without the proxy, or for a backend that declares no upstream, the token
goes into the session environment, and only for the owner or an
`administrer` share: the proxy cannot narrow a raw token, so a narrower share is
refused there with a message naming the connection. `connection remove` ends the grants
of the connection, so a session that still holds the old grant is refused with a
401.

- **Lifetime.** A grant lasts 24 hours from its last use. Each turn of a session
  renews the grants of that session, so a conversation that keeps talking never
  loses its access. A grant that stays idle for 24 hours lapses: its calls are
  refused with a 401 saying the proxy token of the connection expired, until the
  next turn of its session renews it. Closing the session ends its grants.
- **Revocation.** `connection remove` ends every grant of the connection. `connection revoke`
  ends the grants of a connection, or with `--session` the grants of one session.
  A revoked token is refused with a 401 saying it was revoked. The daemon keeps
  the last 256 ended tokens to tell a revoked token from an unknown one; older
  ones are reported as unknown.
- **Levels.** Each grant carries a level: on a connection a person owns, the
  owner's grants are `administrer` and a grant made for another person takes the
  level of their share; provider keys and gateways grant `écrire`. Each route
  tells which level a request needs from its HTTP method. By default `GET`, `HEAD` and `OPTIONS`
  need `lire`, and every other method needs `écrire`. The levels are ordered
  `lire` < `écrire` < `envoyer` < `administrer`; a grant reaches a level when
  it is at least that high. A request below its level gets a 403 naming the
  connection, the level the grant holds and the level the request needs.
- **Journal.** Every admitted call, every refused one and every call with an
  expired or revoked token is written as one JSON line. A line holds `time`,
  `connection`, `person`, `session`, `method`, `path`, `level` (the level the
  request needed), `outcome`, `status` and `fieldsCut`. The outcome is `done`, `failed` (the
  vendor answered 5xx or the call broke), `refused-level`, `expired` or `revoked`.
  The `method` and `path` come from the client, so each is cut to at most 1024
  bytes, on a character boundary, when longer, and `fieldsCut` is then `true`; the record is still written.
  A call whose token the daemon does not know is refused without a journal line.
- **Storage.** The journal lives in `connlog/` next to the daemon state file.
  The directory is `0700`, the files are `0600`, and each connection has its own
  file, named with its identifier escaped for the file system. A file grows to
  1 MiB, then moves to a single `.1` generation that the next rotation replaces.
  Since the client fields are bounded, every record of a relayed call fits in a
  line of 2 MiB, so the store never refuses one; a line that would exceed 2 MiB
  is refused anyway and the daemon logs a warning, so the journal stays readable.
  A line longer than 2 MiB that a file holds anyway (damaged) is skipped when reading, without loading it in memory: the other lines
  are still read, and `connection log` notes how many were skipped.
- **Verbs.** `connection log <type:name>` reads that journal. `--json` prints the
  records as a JSON array, and `--limit N` keeps only the last `N`. The text view
  prints one line per call: the method, path, person and session are shown with
  their control characters and bidirectional formatting characters escaped (a
  newline in a path cannot start a new row, and a right-to-left override cannot
  reverse the rest of the line), and the level is shown in the language of the
  reply (`lire`, `écrire`, `envoyer` or `administrer` in French, `read`, `write`,
  `send` or `administer` in English). The `--json` output keeps the stored values
  unchanged.
- **Skipped lines.** The number of lines that were not read is given by the text
  view as a note under the calls, and by `--group --json` as a `skipped` field of
  each group. The plain `--json` output stays a bare array of calls, with no
  `skipped` field, so the readers of that output keep working: read the count with
  `--group --json`.

Not covered yet:

- Shares toward an agent or a project, and per-type levels such as read, write
  or use: the levels are the four global ones.
- Sharing with an organization, issue #438.
- The OAuth relay for connectors is a separate issue.
