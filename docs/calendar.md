# Calendar

Herrscher has no calendar logic of its own. The calendar is the `calendar`
family of [connectors](plugins.md#connectors), provided by the
[herrscher-calendar](https://github.com/Herrscherd/herrscher-calendar) plugin,
which declares the operations, their parameters and the calendar API. Herrscher
gives the family its verbs, its tools, its access rules, its questions, its
journal and two generic mechanisms that any connector may use: the occupations of
a window, and the proposals.

## Occupations

An operation that declares an occupation window (its `from` and `to` parameters)
receives, with the call, the occupations of that window: the active scheduled
runs of herrscher, each with its start, its schedule name and the origin
`schedule`. A paused schedule contributes nothing. The plugin decides what to do
with them, for instance to show an agenda or to refuse a slot that a run takes.

- The window is half-open: a run that starts exactly at `to` is not handed over,
  and a schedule whose first run falls at or after `to` contributes nothing.
- At most 200 occupations are handed over, in start order, and runs starting at
  the same time keep the order in which their schedules were created. When more
  exist, the call says so (`OccupationsCapped`), and the plugin decides what to
  do with a partial list.
- The host hands no occupation when the window cannot be read (a `from` or a `to`
  that is not RFC 3339), comes before its start, or lasts more than 31 days. The
  plugin validates the window itself and refuses it.

An operation that declares no window receives no occupation at all.

## Proposals

A session never writes to a connector that asks a question: it proposes. An
operation declared `Proposable` gets, for sessions, the verb `propose-<op>`. For
the calendar, `calendar propose-create` keeps the parameters of the event and
writes nothing to the calendar. It asks you nothing, and the proposal waits in
the family's ledger until you decide.

Before it writes the proposal, herrscher checks what the operation would check
at its call: the target exists, the session has the access the operation
declares, and the required values are present. A proposal that fails one of
these is refused at once, with the same message the operation would give, and
nothing is asked. The ledger holds at most 100 waiting proposals: beyond that,
`propose` is refused and names the count, and you keep or ignore one first.

The ledger is `proposals.json` in the family directory, written with mode `0600`
in a directory of mode `0700`. Each proposal carries its identifier, its
operation, the session that proposed it, its creation time, its target account
and its parameters. It holds no credential.

The verbs of the decision are yours alone, and they exist as soon as one
operation of the family is `Proposable`:

| Verb | What it does |
|------|--------------|
| `calendar proposals` | Lists the waiting proposals of the family. |
| `calendar keep <id>` | Runs the proposal's operation as you, with the occupations of its window, then removes the proposal. |
| `calendar ignore <id>` | Removes the proposal without running anything. |

`keep` is refused, and the proposal stays, when the operation no longer exists
or is no longer `Proposable`, and when the operation itself fails (for instance
a conflict reported by the calendar). Only you read the waiting proposals: a
session sees none of them, not even its own, because the list carries the
identifiers that `keep` acts on.

`propose` does not check the slot. The plugin checks it when you keep the
proposal, since the slot may have been taken since the proposal was made. The
check and the creation are two calls to the calendar, so another client can
take the slot between them; the check narrows that window and does not close it.

When `keep` creates the event but cannot remove the proposal, the next `keep`
finds the identical event in the calendar, counts it as kept and removes the
proposal, so running `keep` again is safe.

## Notices

A connector may declare a `Notify` hook with a period and an `Acknowledge` hook.
The host calls `Notify` every period. Each notice it returns carries an
identifier and is written to the operator, in the operator's language, through
the first session that reaches the operator. The text comes from the plugin's
own catalogue, so the host never knows what a notice says.

A notice without identifier is refused: the host cannot acknowledge it, so it
would be returned forever. The host reports the refusal as a warning and posts
nothing for it.

Once the host has posted a notice, it writes its identifier to
`posted-notices.json` in the family directory and calls `Acknowledge` with the
identifiers it has posted. While the acknowledgement fails, the host retries it
at each period and does not post those notices again, even after a restart of
the daemon. The identifier leaves the file once the connector has accepted the
acknowledgement. A notice that cannot be posted, because no session reaches the
operator or the post does not land, is not kept: the connector returns it at
each period until it is posted. What is due lives in the connector, and the host
keeps only the identifiers still to acknowledge: a reminder that came due while
the daemon was down is announced once the operator can be reached.

When `posted-notices.json` cannot be read, the host reports a warning at each
period and posts no notice of the family, since it cannot tell which ones the
operator has already read. When it cannot be written, the notice is posted all
the same, a warning is reported, and the write is retried at the next period.
To repair a file that stays unreadable, delete it: at the next period, the
notices still to acknowledge are posted once more.

A post that returns an error is not a post, even with an identifier: the notice
is not acknowledged, and the host withdraws at once the message that the post
left, so the notice is returned again at the next period. If that withdrawal
fails, the host keeps it pending: before any new post of that notice it retries
the withdrawal, and the notice is posted again only once the withdrawal has
succeeded. Until then the notice is not posted and the failure is logged, so at
most one message stays visible per notice.

At each period the host retries every pending withdrawal, whether or not the
connector still returns the notice. A confirmed withdrawal erases the pending
entry, from memory and from the ledger. So a notice that disappears after a
refused withdrawal still gets its message withdrawn, at the next period in
which the withdrawal is accepted. The retry runs in its own goroutine, started
with the notify loop, and does not hold the table lock while it calls the
gateway. Delivery does not wait for a withdrawal: a slow withdrawal does not
delay the post of another notice of the same family. The pending withdrawals of
one family are retried in sequence at each period, each bounded by the gateway
timeout (15 s with dctl), so a stuck withdrawal delays the next pending one of
that family until it returns.

A reminder that landed never enters the withdrawal ledger that the host uses
for the messages of a turn or a sign in: it stays in the operator's chat on
abandon and at the next start. A message whose withdrawal failed is the only
kind of reminder message the ledger records, and only while it stays visible.
The ledger keeps the gateway kind, the conversation and the message identifier,
not the gateway itself: at each attempt the host resolves the gateway of that
kind in the live gateway hub, so a gateway that was absent at the start is
reached once it is back. At the next start the host tries to withdraw the
message again, and the reminder is not posted again until the withdrawal is
confirmed. If the gateway accepts, the message is removed and its ledger entry
is erased, then the reminder is posted once. A gateway that reports the message
already absent, with the `ErrMessageAbsent` sentinel of the contracts, counts as
an accepted withdrawal: the entry is erased at once and the reminder is posted
once. The gateways map their native not-found answer to that sentinel: Discord
answers `Unknown Message` (code 10008), Telegram answers `message to delete not
found`.

A turn or sign in message whose withdrawal is refused at five consecutive starts
leaves the ledger: the operator is warned once, in the operator's language, that
the old message could not be withdrawn and stays visible. The message is no longer
tracked, so later starts do not retry it.

A reminder has no abandonment ceiling: while its withdrawal is refused, the
message stays visible and the reminder is never posted beside it. After three
consecutive refusals the host warns the operator once, in the operator's
language, that the message of the reminder of that family and instance could
not be withdrawn and stays visible. The count is kept in memory: a restart
resets it, so the warning may come again after a restart while the refusal
lasts. A gateway that never comes back keeps the withdrawal pending, with that
warning, until it returns or the operator removes the message by hand.

Removing an instance erases its identifiers from `posted-notices.json`. While
that file cannot be read, the removal is refused before anything is revoked or
forgotten. The removal also retries the pending withdrawals of the instance once
and drops their identifiers from memory, and the operator is warned about those
that reached the threshold. A withdrawal refused at that point is still recorded
in the ledger as above, and is retried at the next start.

The one case that repeats a notice is a daemon killed between the post and the
write of its identifier, or while that write fails: the connector returns the
notice after the restart and it is posted once more. An acknowledgement may
reach the connector twice, when the daemon is killed before it notes that the
first one was accepted, so `Acknowledge` must accept an identifier it already
knows.

The calendar uses this for reminders: `calendar remind` keeps a reminder in the
family directory, `calendar reminders` lists the pending ones with the fired
ones, and `calendar unremind <id>` removes one. A reminder becomes fired only
when the host acknowledges its notice, so a reminder that is due is announced
exactly once, then stays listed as fired until you remove it. Reminders appear
in `calendar events` beside the scheduled runs and the events of the calendar,
with the origin `reminder`.

It uses it for meetings too: shortly before a meeting starts, one notice gives
its title, its start, the sessions you linked to it and the number of recent
mails about it. Those mails come only from the [mail](mail.md) instances named
in the `mail_instances` setting of the calendar, which the plugin reaches
through the host. When that search could not cover every guest or every mail,
the notice says it was partial. A meeting announced then moved or cancelled
before its start has its notice withdrawn. The conditions a mail must meet are
in the documentation of the plugin.

Two choices are deliberate. The notice goes to the first session that reaches
the operator, in the order the host lists them, and not to every session, so
the operator receives one copy. A reminder takes one minute in `calendar free`,
as a scheduled occupation does: the free slots stop before its moment and
resume one minute after it, so a reminder and the slot it marks are never
offered together.

## Operations that are never an agent's

An operation of the `admin` effect (in the plugin, `calendar invite`,
`calendar book`, `calendar respond`, `calendar link`, `calendar unlink` and
`calendar unremind`) is never a tool of an agent, whatever its access. A session
or a steward that runs it is refused without any question being asked, and only
you can run it. Keeping a proposal never invites anyone: the event it creates
has no guest, and the invitations that follow are a separate act of yours.

`calendar book` creates an event and invites its guests in one call.
`calendar respond` answers yes or no to an invitation the account received, and
tells its organizer. A session may only read that invitation, with `calendar invitation`.

A session also never runs a `Proposable` operation directly. Its direct call is
refused without a question, and the refusal names the proposal verb to use.

## Read-only devices

A device that holds the viewer role may read the operations of the family that
are not writes. It is refused on every write, on `proposals`, `keep` and
`ignore`, and on the `propose-<op>` verbs, without any question being asked.
