# Calendar

A session can propose an event for your calendar. Nothing reaches the calendar
until you keep the proposal, and a session never invites anyone. The calendar
is the `calendar` family of [connectors](plugins.md#connectors): the
[herrscher-calendar](https://github.com/Herrscherd/herrscher-calendar) plugin
declares the operations `calendars`, `events`, `free`, `create` and `invite`,
declares the capabilities `propose` and `agenda`, and owns the calendar API.
Herrscher gives them their verbs, their tools, the access, the questions, the
journal and the proposals described here. A connector that declares no
`propose` capability gets no `propose` verb, whatever its operations, and one
that declares no `agenda` capability has its `events` read run as any other.

## What a session may do

| Verb | Who runs it | What it does |
|------|-------------|--------------|
| `calendar events <account>` | a session, and you | Reads the agenda of a window: the events of the calendar, and the scheduled runs of herrscher as events of their own. |
| `calendar calendars <account>` | a session, and you | Lists the calendars of the account. |
| `calendar free <account> --from … --to … --minutes N` | a session, and you | Lists the free slots of a window that last at least `N` minutes. Writes nothing. |
| `calendar prepare <account> --event <id> --session <name> [--lead 30m]` | you only | Schedules a one-shot run in the session, `--lead` before the event starts. |
| `calendar propose <account> …` | a session, and you | Checks the slot against the calendar, then keeps a proposal in the family's own ledger. Nothing is written to the calendar. |
| `calendar proposals` | you only | Lists the waiting proposals of the family. |
| `calendar keep <id>` | you only | Checks the slot again, creates the proposed event on the calendar without invitees, and removes the proposal. |
| `calendar ignore <id>` | you only | Removes the proposal without writing anything. |
| `calendar invite …` | you only | Invites guests to an event. It is never a tool of an agent, and a session that runs it is refused without a question. |

A proposal is the only write a session can make. Its `propose` verb is a tool
for the agent, and it asks you nothing: the proposal waits in the ledger
until you decide. The `create` operation of the plugin is refused to a session
without any question being asked, so only you can write an event directly.
`proposals`, `keep` and `ignore` are yours alone, so a session that runs them
is refused the same way.

## Proposals

Each proposal has an identifier, the session that proposed it, the time it was
made, its target account and the values of the event: calendar, title, start,
end and zone. The ledger is a file of the calendar family, `proposals.json`,
written with mode `0600` in a directory of mode `0700`, and it holds no
credential.

`calendar propose` reads the events of the window in the target account and
refuses the proposal when an event of the same calendar overlaps it. An event
of another calendar of the account does not block the slot. A window that
cannot be read (a `from` or a `to` that is not RFC 3339, or an unknown zone)
is refused as unchecked, and nothing is kept. A window whose `to` comes before
its `from` is refused as reversed, and `calendar events` refuses it the same way.

`calendar keep <id>` checks the slot again before it creates the event, because
the slot may have been taken since the proposal was made. When the slot is
taken, `keep` is refused with the conflict, and the proposal stays in the
ledger so that you can read it and decide. When the calendar accepts the event,
the proposal leaves the ledger. When it refuses for another reason, the
proposal also stays. `calendar ignore <id>` only removes the proposal.

The check and the creation are two calls to the calendar, so another client
can take the slot between them. The check narrows that window and does not
close it. When a `keep` creates the event but cannot remove the proposal, the
next `keep` finds the identical event in the calendar, creates nothing, and
removes the proposal, so running `keep` again is safe.

Only you read the waiting proposals. A session sees none of them, not even its
own, because the list carries the identifiers that `keep` acts on.

## Read-only devices

A device that holds the viewer role may read the agenda with `calendar events`
and `calendar calendars`, and it is refused on `invite`, `create`, `keep` and
`ignore` without any question being asked. Its `propose` is refused the same
way, and `proposals` is refused to it, since that listing is yours.

## Invitations

`invite` is an admin operation of the plugin. It is never given to an agent,
whatever its access: an agent or a steward that runs it is refused, and the
refusal asks nothing. The only way to invite guests is for you to run
`calendar invite` yourself.

Keeping a proposal never invites anyone. The event that `keep` creates has no
guest, and the invitations that follow it are a separate act of yours.

## Free slots

`calendar free` reads the free slots of a window through the `free` operation
of the plugin, then removes from them the scheduled runs of herrscher. Each run
blocks one minute from its start, so a slot ends where a run begins and resumes
one minute later. The slots shorter than `--minutes` are left out; the value
must be a whole number from 1 to 1440. A window cannot be longer than 31 days.

A window that holds more than 1000 runs of one schedule is refused, since the
runs cannot all be counted. Narrow the window with `--from` and `--to` to read
it. The command writes nothing, and it never reaches the `create` or `invite`
operations of the calendar.

`--json` returns a list of slots, each with `start`, `end` (RFC 3339) and
`minutes`.

## Meeting preparation

`calendar prepare` schedules a one-shot run in a session, at the start of an
event minus the lead (30 minutes by default). The schedule is named
`prepare-<event id>` and targets the session given with `--session`. Before the
run is delivered, its schedule is retired: if the retirement fails, nothing is
delivered, so the run reaches the session at most once. A manual `schedule run`
of a one-shot consumes it the same way. When the run is missed by more than its
grace it is not delivered late, and a second `prepare` for the same event is
refused because the name is taken.

The title of the event reaches the session between `<event-title>` tags, as
untrusted calendar data: angle brackets are replaced by square brackets and
whitespace is collapsed, so the title cannot close the tag or break the task.

The reply names the session and says that its turn runs at that time on its own
cost cap and shows in `usage`. The preparation gathers nothing yet: the calendar
plugin exposes no event description and no state links an event to a session,
so the session is asked to brief what it already knows about the meeting.

The event is looked up among the events that start in the next 30 days. A
preparation that would fall before now is refused, and so is an unknown
session. Only you can schedule a preparation: a session that runs it is refused
without a question being asked. The command writes nothing to the calendar.

The preparation targets the session you name, not the frozen connections of the
agent that created it (see [What is not done yet](#what-is-not-done-yet)).

## Scheduled runs in `calendar events`

`calendar events` merges two sources into one agenda, sorted by start:

- the events of the calendar, with their end when the calendar gives one, and
  origin `calendar`;
- the next runs of the schedules of herrscher in the window, with their start,
  no end, and origin `schedule`. A paused schedule is not listed.

Each line states its origin, so a scheduled run is never mistaken for an event
of the calendar. The listing writes nothing to the calendar and never creates an
event for a run.

The agenda shows at most 200 entries. When the window holds more, the listing
ends with the number of hidden entries. Each schedule is scanned for at most
1000 runs in the window; when that scan stops early, the hidden count is
reported as a minimum (`at least`), since more runs may exist beyond it.

When the calendar answers from its local snapshot rather than from the remote,
the listing starts with the time the snapshot was synced, so the agenda is not
taken for the live state.

`--json` returns an object, not a list: `events`, with the fields `calendar`,
`id`, `title`, `start`, `end`, `all_day` and `origin`; `hidden`, the number of
entries not shown; `hidden_at_least`, present when the scan stopped early; and
`snapshot_at`, present when the agenda comes from the snapshot.

Reminders and planned sessions have no source in herrscher, so they are not
listed. The search covered the schedule package (`core/internal/schedule`), the
schedule commands (`core/host/schedule_cmd.go`) and the state of schedules
(`core/internal/state/schedules.go`), and a search for reminders across the
Go sources found no reminder type. A planned session is represented only by a
schedule, which is listed above as a scheduled run.

## What is not done yet

- Reminders and planned sessions have no source to read (see above).
- The meeting preparation gathers no linked points, mails or sessions. The
  calendar plugin exposes no event description, no state links an event to a
  session, and the mail family offers no search. Gathering the mails by subject
  at run time, through the connections frozen at creation, is the remaining work.
- The meeting preparation targets the session named with `--session`. The
  decision that binds the preparation to the frozen connections of the agent
  that created the event (D4) is not implemented: the host does not read the
  agent catalog from the connector host, so the preparation carries no
  connections of its own.
