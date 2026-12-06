# Calendar

A session can propose an event for your calendar. Nothing reaches the calendar
until you keep the proposal, and a session never invites anyone. The calendar
is the `calendar` family of [connectors](plugins.md#connectors): the
[herrscher-calendar](https://github.com/Herrscherd/herrscher-calendar) plugin
declares the operations `calendars`, `events`, `free`, `create` and `invite`
and owns the calendar API, and herrscher gives them their verbs, their tools,
the access, the questions, the journal and the proposals described here.

## What a session may do

| Verb | Who runs it | What it does |
|------|-------------|--------------|
| `calendar events <account>` | a session, and you | Reads the agenda of a window: the events of the calendar, and the scheduled runs of herrscher as events of their own. |
| `calendar calendars <account>` | a session, and you | Lists the calendars of the account. |
| `calendar free <account>` | a session, and you | Reads the free slots of a window. |
| `calendar propose <account> …` | a session, and you | Checks the slot against the calendar, then keeps a proposal in the family's own ledger. Nothing is written to the calendar. |
| `calendar proposals` | you only | Lists the waiting proposals of the family. |
| `calendar keep <id>` | you only | Checks the slot again, creates the proposed event on the calendar without invitees, and removes the proposal. |
| `calendar ignore <id>` | you only | Removes the proposal without writing anything. |
| `calendar invite …` | you only | Invites guests to an event. It is never a tool of an agent, and a session that runs it is refused without a question. |

A proposal is the only thing a session writes. Its `propose` verb is a tool
for the agent, and it asks you nothing: the proposal waits in the ledger
until you decide. `proposals`, `keep` and `ignore` are yours alone, so a
session that runs them is refused without any question being asked.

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
is refused as unchecked, and nothing is kept.

`calendar keep <id>` checks the slot again before it creates the event, because
the slot may have been taken since the proposal was made. When the slot is
taken, `keep` is refused with the conflict, and the proposal stays in the
ledger so that you can read it and decide. When the calendar accepts the event,
the proposal leaves the ledger. When it refuses for another reason, the
proposal also stays. `calendar ignore <id>` only removes the proposal.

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

## Scheduled runs in `calendar events`

`calendar events` merges two sources into one agenda, sorted by start:

- the events of the calendar, with their end when the calendar gives one, and
  origin `calendar`;
- the next runs of the schedules of herrscher in the window, with their start,
  no end, and origin `schedule`. A paused schedule is not listed.

Each line states its origin, so a scheduled run is never mistaken for an event
of the calendar. The listing writes nothing to the calendar and never creates an
event for a run. `--json` returns the same merged list, with the fields `calendar`,
`id`, `title`, `start`, `end`, `all_day` and `origin`.

Reminders and planned sessions have no source in herrscher, so they are not
listed. The search covered the schedule package (`core/internal/schedule`), the
schedule commands (`core/host/schedule_cmd.go`) and the state of schedules
(`core/internal/state/schedules.go`), and a search for reminders across the
Go sources found no reminder type. A planned session is represented only by a
schedule, which is listed above as a scheduled run.

## What is not done yet

- Reminders and planned sessions have no source to read (see above).
