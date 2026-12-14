# Organisations

An organisation is a named set of people who own connections together. A
connection owned by an organisation stays with it when a member leaves, and each
member uses it within the level the organisation gives them. An organisation is
not a daemon role: an organisation admin gets no `authz` role from it, and a
daemon role grants nothing inside an organisation.

## Roles

| Role | What it allows in the organisation |
|------|------------------------------------|
| `admin` | Invites people, moves connections into the organisation, and manages its connections. The creator is its first admin. |
| `member` | Lists the members, uses the organisation's connections, and leaves. |

A member's use of an organisation connection is the `send` level. An admin of
the organisation, and the person who owns a connection, holds the `admin` level
on it (see [Sharing](connections.md#sharing)).

## Commands

| Command | What it does | Who runs it |
|---------|--------------|-------------|
| `org create <name>` | Creates an organisation whose creator is its first admin. The name has no spaces and no colon. | Any person with a session |
| `org invite <name> [--role admin\|member]` | Issues an invitation to the organisation and prints its token once. The role defaults to `member`. | Admin of the organisation |
| `org join <token>` | Makes the caller a member of the organisation the token names, with the role the invitation carries. | Any person with a session |
| `org members <name> [--json]` | Lists the members and their roles. | Member of the organisation |
| `org leave <name>` | Removes the caller from the organisation. | Member of the organisation |
| `org usage <name> [--member <person>] [--range <range>] [--json]` | Shows the calls and the spend of the organisation's connections, per connection and per member. A member sees only their own line. | Member of the organisation; an admin sees every line, and `--member` for another person |
| `connection move <type:name> --to org:<name>` | Moves a connection the caller manages into the organisation. Its shares are kept. | Gérer right on the connection, and admin of the organisation |

`connection list` shows the owner of each connection, `org:<name>` for an
organisation. `herrscher whoami` lists the organisations the identity belongs to.

## Invitations

An invitation token is random and is shown only once, when it is issued. The
daemon keeps only its digest. A token is single-use: the first `org join` that
accepts it consumes it. It expires seven days after it is issued, and an expired
token is refused with a clear message.

## Members and the last admin

A person who is not a member cannot see the organisation's members, invite
anyone, or move a connection into it. Each refusal names the organisation and,
when a role is missing, the role the action needs.

The last admin of an organisation cannot leave while other members remain, so
an organisation with members always keeps an admin.

When a person leaves an organisation, a session already running on one of its
connections finishes the turn it is in. Its next turn is refused with a message
that names the session and asks for access from an admin of the organisation. The
session then takes no more turns: it is not closed, and a new session is needed
once access is granted.

## Choosing a connection

A session that does not name a connection takes the first of these that applies
to the person: their own default connection, a connection shared with them, then
a connection of an organisation they are a member of. An organisation connection
is never offered to someone who is not a member.

## Usage

`org usage` reads the local usage ledger. Each reply is attributed to the person
who ran the session and to the connection it used, so an admin sees the calls
and the spend of every connection of the organisation, and of every member on
them. A member sees only their own line, and asking for another member needs the
admin role. The command shows counts and spend, never the content of a turn.
Replies recorded before this attribution existed have no person and are left
out of the per-member figures.

## Access requests

A session asking for access to a connection of an organisation sends the request
to the admins of that organisation. When an organisation has no admin, the
request goes to the operator, `local`. See [Access questions](connections.md#access-questions).

## Not in this version

Project co-ownership is not implemented yet: it needs the project model of #444.
