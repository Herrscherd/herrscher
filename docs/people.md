# People

The daemon acts for people. A session, an approval and a command are made for
someone, and that someone is a person: an identifier, a name, and the identities
that reach the daemon on that person's behalf. An identity is a chat account
(`chat:189234`, `chat:5521`), a paired device (`device:laptop-7f2c`) or
`local` for the operator's own shell.

On a machine with one person, the local person `local` exists from the first
start, holds the `local` identity, and owns every session. No command or prompt
appears for it. `herrscher whoami` adds three lines to the
identity git gives: the person it acts for, the role it holds on the daemon, and
the organisations the person belongs to (see [Organisations](organisations.md)).

## Commands

| Command | What it does | Who runs it |
|---------|--------------|-------------|
| `person add <id>` | Adds a person. The identifier has no spaces, such as `sam`. | `owner`, `operator` |
| `person link <id> <identity>...` | Links identities to a person. An identity belongs to one person only. | `owner`, `operator` |
| `person list` | Lists the people and their identities. | `owner`, `operator` |

A session never runs these verbs, even one granted `steward`. Until a role is
granted, only the local owner runs them: a gateway identity that holds no role
is refused them.

## Who a session belongs to

A session started through a linked identity belongs to that person. A session
started without one, from the local shell, belongs to the person the local shell
is linked to, `local` by default. A session opened by a device, a gateway
identity or a guest that no person holds belongs to no person.

An identity acts for its own person only. An identity linked to `alex` that
asks for a session of `sam` is refused. Outside a chat channel, such as a paired
device or another person's command line, the refusal names both people. A chat
channel never sees those names, as the paragraph below explains. The local
operator acts for everyone.

The person is the principal of a chat identity: a message from a linked
identity reaches a session through the same check as `session send`, and
creating a session from a linked identity checks `session create` the same way.
A gateway that claims a reserved principal (`local`, `session:<name>`,
`device:<id>`) is treated as an unlinked identity that may do nothing, so it can
neither talk, answer a choice nor create.

A refusal of `session send`, `session create` or a slash command from a chat
identity reaches the gateway as an access refusal carrying a short reason that
the refused person can read in the channel. The reason is written in the
language of the session asked for, or in the operator's language when that
session has none or does not exist. A key missing from that language's catalogue
takes the English text of the same key. A text that fails to render falls back
to the generic text in the session's language, then to the English generic text.
The reason names no person, no owner, no verb, no session and no identifier. Its
remedy asks the operator, which is the only role the reason names. It states
what is missing and its remedy, in one of four forms: the session belongs to
someone else, so the operator must be asked for access; the role does not allow
the action, so the operator must grant a higher role; the chat account is not
linked to any person, so the operator must link it to talk to the session; or,
for any other refusal, the identity has no access to the session, so the
operator must be asked.

The refusals raised by a role check take the same path. A missing role (the
`device`, `person` and `connection` verbs, and a standing answer) gives the
higher-role reason. The `role` verbs, which only the local command line runs,
and an answer only the owner may give, get the generic reason.

The host writes the full cause to its logs at info level, with the session and
the principal. If no reason can be written in either language, the refusal is
not converted: the gateway gets only a localized text saying that no reason is
available, which names nobody, and the cause is logged once at warning level
with the session and the principal. A session that does not exist still answers
as it did: the gateway gets no session.

A refusal does reveal that a session of that name exists. That risk is accepted,
because only the identities the gateway admits reach the host at all.

A `session create` or `session rename` from a chat identity to a name already
held by another person is refused with a reason that says the name is not
available and asks for another one. That reason names neither the session nor
its owner, and it is written in the language of the session holding the name.
A name held by the identity's own person keeps the notice that names the
session.

Slash commands from a chat identity are converted in the same way. Their
refusals take the access form described above, in the language of the session
the command names, or in the operator's language when it names none. A
`session create` or `session rename` to a taken name takes the name form
instead. Paired devices and the local command line keep the full text of the
command line, which may name the session, its owner and the person.

## Roles

Each identity holds a role through `role grant`. The roles are:

| Role | Runs |
|------|------|
| `owner` | Everything, role grants included. |
| `operator` | Everything except role grants. It answers approvals, and it runs the `person` verbs. |
| `member` | What a `viewer` runs, plus what a session runs (send, seed, handoff, pull requests, issues, memory). It never answers an approval, configures the daemon or runs a `person` or `device` verb. |
| `viewer` | Reads only. A linked identity with no role of its own is a `viewer` once any role is granted. |

Each role also reaches a set of levels on the resource a verb declares: `lire`
for `viewer`; `lire`, `écrire` and `envoyer` for `member` and `agent`; all four,
`administrer` included, for `operator`, `owner` and `steward`. A verb declared at a
level its role does not reach is refused, whatever the role's verb list says.

`agent` (a session's own command socket) and `steward` (a session the operator
trusts to configure the daemon) are unchanged.

The old names are gone: `observer` is now `viewer`, and `approver` is gone
because answering an approval is a right of `operator`. A state file that still
grants an old name refuses to load, and the error names the principal and the
role. Grant the new name with `role grant`.

A paired device without a `--role` is a `viewer`: least privilege by default.
Grant more on purpose with `device pair --role operator` (or another role).

## Unlinked identities

A chat identity that no person holds is refused every verb, unless a role mapping
gives it a role (see [Role mapping](#role-mapping)); with no mapping, nothing
changes, even while no role is granted. The reason the chat channel shows asks the operator to link the
identity, and the operator does it with:

    herrscher person link <person> <identity>

Two exceptions keep a support channel working, because the gateway's own filter
decides who may talk there, as it does for a plain choice:

- It may talk to a session that belongs to `local`, and answer a plain choice
  there. A session of another person refuses it, with the reason that asks the
  operator to link the identity.
- It may open a session. Only the name, channel, project of this machine picked
  in the channel, the shared flag, the agent and the budget caps are kept; the
  repository to clone or to work in, machine, model, account, effort, command,
  backend, parent, base, memory, extractor and journal it asks for are dropped,
  so the session runs on the defaults and never clones with the forge token of
  the host. The session belongs to no person, since no person holds that
  identity, and it is marked a guest: its own tools
  act with viewer rights, so it reads and never creates, writes or escalates.
  Linking the identity to a person later does not change a session already
  open.

A device that no person holds is refused as well, once a role is granted. Until
then a device keeps the rules it had. Only the local shell, the `local` identity,
runs without a link and without a role.

## Role mapping

A gateway can tell the host which groups an identity belongs to. The host maps a
group to a role, so an identity that no person holds gets that role without a
`role grant` per identity:

    herrscher role map add <group> <role>
    herrscher role map remove <group>
    herrscher role map list

Only `owner` and `operator` run these verbs. An agent never does. The role is
`member` or `viewer`. A group never gives `owner` or `operator`: whoever runs
the host must be a person linked on purpose.

The rules, in order:

- An identity linked to a person keeps its own role entry, and the mapping is
  never consulted for it.
- An identity that no person holds takes the highest role among the mapped
  groups it carries, or the role granted to it by name when that one is higher.
- Such an identity acts for no person, so it reaches only the sessions nobody
  holds and those of the local operator, like a guest. A session of another
  person refuses it with the reason that asks the operator to link the identity.
- A reserved identity claimed by a gateway, such as `local`, carries no groups.
- An identity that no person holds and carries no mapped group keeps what it had.

## Following a session

`session follow` and `session unfollow` act on the session they name. Inside
the person rule, only the owner may follow or stop following the session of
another person. An operator follows only the sessions of the person it is
linked to, as it answers only that person's approvals: the session of another
person refuses it with `RefusalOtherPerson`. Sending into the session of another
person stays refused for every role.

## Approvals

An approval request records the person of the session that asks for it. The
question still reaches the operator in that session's channel: it is not sent to
the person's own conversation, since the gateway contract cannot address one yet.

Who may answer depends on the answer:

- `approve allow` and `approve deny` need the role `owner` or `operator`. The
  identity or paired device answering must belong to the person the request is
  addressed to, unless its role is `owner`. A session never answers them, even
  one granted `steward`.
- A pick on a gateway (`session pick`) with the scope `once` may also come from
  a `steward` session. A steward session belongs to a person, so it answers only
  the requests addressed to that person. The same rule applies to the answering
  identity, and to a paired device.
- A pick with the scope `session` or `always` needs the role `owner` or
  `operator`, and the same person rule: an operator answers only the requests
  addressed to the person it is linked to.
- A request that comes from a `device` or `role` command is answered by the
  owner only, whatever the answer and its scope.
- A member, a viewer and an agent answer no approval on their own.

An agent that sends a `session pick` its role does not run is put to the operator
only when the rules above would let that pick through. The pick then runs only if
the operator accepts it, so the answer is the operator's, not the agent's. A pick
refused by those rules is refused at once, and the operator is not asked.

So an operator linked to `sam` answers `sam`'s requests; an operator linked to
`alex` is refused them. Outside a chat channel the refusal names `sam`; in a chat
channel it names no one. An owner answers any request. The local shell is the
owner.

## Organisations

A person can belong to organisations, with the admin or member role there. The
organisation is not a daemon role, and the roles of the daemon do not grant
anything inside it. See [Organisations](organisations.md).

## Agent visibility

An agent can be limited with `agent set-visibility`: to everyone (the default),
to the local person alone, or to the members of one organisation. A person the
visibility excludes cannot create or foresee a session of the agent, cannot
add or run a schedule that names it, cannot delegate, hand off, fan out or
route a task to it, and the bot door stays silent for them. See
[Sessions](sessions.md).

## Not in this page

Connecting an account to a person is described in [Connections](connections.md).
Inviting a person who is not yet on the daemon is later still.
