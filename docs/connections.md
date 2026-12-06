# Connections

A connection is an external account the daemon acts through: a Claude
subscription, a Codex profile, a provider key, a connector login. Each one is
named `type:name`, such as `claude:max-1`, `codex:work` or `github:perso`.

A connection carries no secret. Its secret stays where it was stored (the vault
for connectors, the account directory for profiles, the configuration for
provider keys, see [Secrets](secrets.md)), and the connection is the reference a
session uses to find it. `herrscher connection list` never prints a token, a
key or a password.

## Where connections come from

The daemon does not keep a registry of connections. It computes the list each
time it is read, from the places that already hold the accounts:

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

## Metadata kept by the daemon

The daemon keeps only two marks per connection in its state, keyed by the
identifier:

| Mark | Meaning |
|------|---------|
| `default` | The connection is the default of its type. A type has at most one default. |
| `lastUsed` | When a session last resolved the connection. It is written at most once per minute. |

A mark whose connection no longer exists is ignored when read, and it is dropped
on the next write. Making a connection the default of its type takes the mark
from the connection that held it. A default that no longer exists is simply not
used: the type then has no default.

## Commands

| Command | What it does | Who runs it |
|---------|--------------|-------------|
| `connection list [--json]` | Lists the connections with their type, source, default and last use. | `owner`, `operator` |
| `connection default <type:name>` | Makes a connection the default of its type. | `owner`, `operator` |
| `connection rm <type:name>` | Refused for every connection that exists, and names the path that removes it. | `owner`, `operator` |

There is no `connection add`: a connection is created by the verb of its source.

- A profile: `herrscher account add`, removed with `herrscher account remove`.
- A provider key: the `keys.providers` section of the configuration.
- A connector: its family's add verb, removed with its family's remove verb
  (`<famille> remove`).

`connection rm` on a stored connection refuses with `ErrConnectionManaged` and
the error names the path above. `connection rm` on an unknown identifier is
refused with `ErrConnectionUnknown`.

A session never runs these verbs, even one granted `steward`. A gateway identity
that holds no role is refused them, and so is an agent: no role grant of the
agent covers the connection verbs, so the allow list refuses it.

## Errors

- An unknown identifier in `connection rm` or `connection default` is refused
  with `ErrConnectionUnknown`.
- `connection default` on a connection that does not exist, or that is not
  listed, is refused with `ErrConnectionUnknown`.
- `connection rm` on an existing connection is refused with
  `ErrConnectionManaged`, and the error names the path that removes it.
- The connector remove verb of a connector connection that a live session uses
  is refused with `ErrConnectionInUse`. The refusal names the session: close it
  or change its connection, then remove the connector again.

## Where a session finds its connection

When a session starts, the daemon resolves its connection and touches its
`lastUsed` mark:

- A session that was bound to a connection keeps it, even when the default of
  its type moves. If that connection no longer exists, the session is reported
  with `ErrConnectionUnknown` instead of silently switching to the default.
- A session with no bound connection uses the default of its vendor type. When
  that type has no default, the session runs without a connection.

While a session is bound to a connection, the connector remove verb refuses that
connection with `ErrConnectionInUse`.

## Connectors

A connector connection is listed as soon as its instance exists. Adding an
instance creates the connection, and removing the instance removes it. Failing
adds leave nothing behind, because nothing is registered before the instance is
stored.

## What the verbs do not do

The `connection` verbs manage only the marks. Adding a profile, a provider pool
or a connector stays with the verb that owns it, and a connection is never
created or deleted by the `connection` verbs themselves.
