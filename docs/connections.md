# Connections

A connection is an external account the daemon acts through: a Claude
subscription, a Codex profile, a provider key, a service login. The daemon
records each one under an identifier of the form `type:name`, such as
`claude:max-1` or `github:perso`, and names the person who owns it.

A connection carries no secret. Its secret stays in the vault
([Secrets](secrets.md)), and the connection is the reference a session uses to
find it. `herrscher connection list` never prints a token, a key or a password.

## Fields

| Field | Meaning |
|-------|---------|
| `id` | The identifier, `type:name`. The name has no spaces and no colon. |
| `type` | The kind of account: the part before the colon. |
| `owner` | The person the connection belongs to. It defaults to the local person `local` ([People](people.md)). |
| `default` | Whether the connection is the default of its owner for its type. |
| `lastUsed` | When a session last resolved the connection. It is written at most once per minute. |

An owner has at most one default per type. Making a connection the default
takes the mark from the connection that held it.

## Commands

| Command | What it does | Who runs it |
|---------|--------------|-------------|
| `connection add <type:name> [--owner <person>] [--default]` | Registers a connection. With no name after the type, the name is the owner. | `owner`, `operator` |
| `connection list [--json]` | Lists the connections with their owner, default and last use. | `owner`, `operator` |
| `connection rm <type:name>` | Removes a connection. Refused while a live session uses it. | `owner`, `operator` |
| `connection default <type:name>` | Makes a connection the default of its owner and type. | `owner`, `operator` |

A session never runs these verbs, even one granted `steward`. A gateway
identity that holds no role is refused them, and so is an agent.

## Errors

- A second `connection add` of an identifier already registered is refused
  with `ErrConnectionExists`.
- An unknown identifier in `rm` or `default` is refused with
  `ErrConnectionUnknown`.
- A `rm` of a connection a live session uses is refused with
  `ErrConnectionInUse`. The refusal names the session and gives the remedy:
  close that session or change its connection, then run the removal again.
- An owner that is not a registered person is refused with `ErrUnknownPerson`.

## Not in this page yet

The existing connectors, Claude and Codex profiles, and provider keys are not
registered as connections yet: `connection list` shows only the connections
added with `connection add`. Recording a connection when a connector, a profile
or a key is created, and removing it when the connector goes, is the next step.
