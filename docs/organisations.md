# Organisations

An organisation is a named set of people who own connections together. A
connection owned by an organisation stays with it when a member leaves, and each
member uses it within the level the organisation gives them. An organisation is
not a daemon role: an organisation admin gets no `authz` role from it, and a
daemon role grants nothing inside an organisation.

## Roles

| Role | What it allows in the organisation |
|------|------------------------------------|
| `admin` | Invites people (for either role), removes members, and manages the organisation's connections: moves, shares, unshares and makes them default. The creator is its first admin. |
| `member` | Lists the members, sees the organisation's usage, uses the organisation's connections, and leaves. A member can also move, share, unshare or make default a connection they own, or hold the admin level on by share. |

A member's use of an organisation connection is the `send` level. The person who
owns a connection, and an admin of the organisation that owns it, manage it: they
hold the Gérer right, which lets them share, move and make it default. A share
gives the level it names, and never a right to move the connection.

## Commands

| Command | What it does | Who runs it |
|---------|--------------|-------------|
| `org create <name>` | Creates an organisation whose creator is its first admin. The name has no spaces and no colon. | Any person with the daemon role member or above; never a session |
| `org invite <name> [--role admin\|member]` | Issues an invitation to the organisation and prints its token once, with a warning. The role defaults to `member`. | Admin of the organisation, whatever the role of the invitation |
| `org join <token>` | Makes the caller a member of the organisation the token names, with the role the invitation carries. | Any person with the daemon role viewer or above; never a session |
| `org members <name> [--json]` | Lists the members and their roles. | Member of the organisation |
| `org usage <name> [--member <person>] [--range <range>] [--json]` | Shows the calls and the spend of the organisation's connections, per connection and per member. A member sees only their own line. | Member of the organisation; an admin sees every line, and `--member` for another person |
| `org leave <name>` | Removes the caller from the organisation. The rules are in [Members and the last admin](#members-and-the-last-admin). | Member of the organisation |
| `org remove <name> <person>` | Removes another member from the organisation. The member's sessions lose their access to its connections at once. | Admin of the organisation |
| `connection move <type:name> --to org:<name>` | Moves a connection into the organisation. Its shares are kept, and the leases on it end (see below). | The owner of the connection or an admin of the organisation that owns it, and an admin of the target organisation |
| `connection share`, `connection unshare` | Gives a person the use of a connection at a level, or removes a share and the grants it gave. | The owner of the connection, an admin of the organisation that owns it, or a holder of the admin level by share |
| `connection default <type:name>` | Makes a connection the default of its owner. | The owner of the connection, an admin of the organisation that owns it, or a holder of the admin level by share |

The other `connection` verbs (`list`, `add`, `remove`, `revoke` and `log`) are
for the owner of a connection and the operator. `connection list`, `--shared`
included, stays closed to members. `herrscher whoami` lists the organisations
the identity belongs to, and `connection list` shows the owner of each
connection, `org:<name>` for an organisation.

## Invitations

An invitation token is random and is shown only once, when it is issued. The
daemon keeps only its digest. A token is single-use: the first `org join` that
accepts it consumes it. It gives access to whoever holds it, so it is sent
privately and never posted in a shared channel. It expires twenty-four hours
after it is issued, and an expired token is refused with a clear message.

## Members and the last admin

A person who is not a member cannot see the organisation's members, invite
anyone, or move a connection into it. Each refusal names the organisation and,
when a role is missing, the role the action needs.

The last admin of an organisation cannot leave while other members remain, and
an admin cannot remove the last admin, so an organisation with members always
keeps an admin. A sole member may leave. The organisation is then deleted, but
only when it owns no connection: otherwise the departure is refused, and the
message says to move the connections to an organisation the person administers
with `herrscher connection move`, or to have the daemon's owner remove them with
`herrscher connection remove`.

The relay leases on a connection end at once in five cases:

- a person leaves, or is removed from, the organisation that owns the connection;
- the connection is moved into another organisation (`connection move`), which
  ends the leases of every person on it, not only those of members who left;
- a share of the connection is removed (`connection unshare`);
- the level of a share is changed;
- the connection is removed.

A session already running on one of those connections finishes the turn it is
in. Its next turn is refused with a message that names the session and asks for
access again. The session is not closed: it takes no turns while access is
missing, and it takes turns again as soon as access is granted, with no new
session.

An explicit share given to a person is kept when they leave: while they are not
a member, it is inert for every action, management included. An ex-member's admin
share gives no right to manage the connection, to answer its access questions, to
see its shares, or to make it the default of anyone. An access request from an
ex-member for a connection of that organisation is refused, and so is an answer
to one, with the message that the person is not a member of the organisation.
When they leave, every access grant they hold on the organisation's connections
is dropped, once-only and denied grants alike. If they join the organisation
again, the share works again unless it was removed in the meantime, but a dropped
grant does not come back.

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

A moved connection carries its usage history with it: the calls recorded on it
before the move appear under the organisation from then on, since the usage of
an organisation is read by connection.

## Access requests

A session asking for access to a connection of an organisation sends the request
to the admins of that organisation. When an organisation has no admin, the
request goes to the operator, `local`. See [Access questions](connections.md#access-questions).

## Not in this version

Project co-ownership is not implemented yet: it needs the project model of #444.
