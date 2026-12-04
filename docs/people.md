# People

The daemon acts for people. A session, an approval and a command are made for
someone, and that someone is a person: an identifier, a name, and the identities
that reach the daemon on that person's behalf. An identity is a chat account
(`discord:189234`, `telegram:5521`), a paired device (`device:laptop-7f2c`) or
`local` for the operator's own shell.

On a machine with one person, nothing changes. The local person `local` exists
from the first start, holds the `local` identity, and owns every session. No
command or prompt appears for it. `herrscher whoami` adds three lines to the
identity git gives: the person it acts for, the role it holds on the daemon, and
the organisations, of which there are none yet.

## Commands

| Command | What it does | Who runs it |
|---------|--------------|-------------|
| `person add <id>` | Adds a person. The identifier has no spaces, such as `sam`. | `owner`, `operator` |
| `person link <id> <identity>...` | Links identities to a person. An identity belongs to one person only. | `owner`, `operator` |
| `person list` | Lists the people and their identities. | `owner`, `operator` |

A session never runs these verbs, even one granted `steward`.

## Who a session belongs to

A session started through a linked identity belongs to that person. A session
started without one, from the local shell, belongs to `local`. A session that
existed before people were introduced belongs to `local` after the first start
on the new version, whether or not it had an agent.

An identity acts for its own person only. An identity linked to `alex` that
asks for a session of `sam` is refused, and the refusal names both people. The
local operator acts for everyone.

## Roles

Each identity holds a role through `role grant`, as before. The roles are:

| Role | Runs |
|------|------|
| `owner` | Everything, role grants included. |
| `operator` | Everything except role grants. It answers approvals, and it runs the `person` verbs. |
| `member` | What a `viewer` runs, plus what a session runs (send, seed, handoff, pull requests, issues, memory). It never answers an approval, configures the daemon or runs a `person` or `device` verb. |
| `viewer` | Reads only. A gateway account with no role is a `viewer` once any role is granted. |

`agent` (a session's own command socket) and `steward` (a session the operator
trusts to configure the daemon) are unchanged.

The old names are gone: `observer` is now `viewer`, and `approver` is gone
because answering an approval is a right of `operator`. A state file that still
grants an old name refuses to load, and the error names the principal and the
role. Grant the new name with `role grant`.

The device pairing default changed with the rename: a paired device without a
`--role` is an `operator`, the role that answers approvals, where it used to be
an `approver`.

## Unlinked identities

Once any role is granted, a chat identity that no person holds is refused, and
the refusal gives the remedy:

    herrscher person link <person> <identity>

While no role is granted at all, gateways keep the rules they had, so an install
that configured nothing does not change on upgrade.

## Approvals

An approval request records the person of the session that asks for it. The
question still reaches the operator in that session's channel. Routing it to the
person's own identities is not done yet.

## Not in this page

Organisations, their members and their roles come with the organisations work.
Connecting an account to a person comes with the connections work. Inviting a
person who is not yet on the daemon is later still.
