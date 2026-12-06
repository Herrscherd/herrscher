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
| `calendar events <account>` | a session, and you | Reads the events of a window, with the scheduled runs of herrscher beside them. |
| `calendar calendars <account>` | a session, and you | Lists the calendars of the account. |
| `calendar free <account>` | a session, and you | Reads the free slots of a window. |
| `calendar propose <account> …` | a session, and you | Keeps a proposal in the family's own ledger. Nothing is written to the calendar. |
| `calendar proposals` | a session, and you | Lists the waiting proposals of the family. |
| `calendar keep <id>` | you only | Creates the proposed event on the calendar, without invitees, and removes the proposal. |
| `calendar ignore <id>` | you only | Removes the proposal without writing anything. |
| `calendar invite …` | you only | Invites guests to an event. It is never a tool of an agent, and a session that runs it is refused without a question. |

A proposal is the only thing a session writes. Its `propose` verb is a tool
for the agent, and it asks you nothing: the proposal waits in the ledger
until you decide. `keep` and `ignore` are yours alone, so a session that runs
them is refused without any question being asked.

## Proposals

Each proposal has an identifier, the session that proposed it, the time it was
made, its target account and the values of the event: calendar, title, start,
end and zone. The ledger is a file of the calendar family, `proposals.json`,
written with mode `0600` in a directory of mode `0700`, and it holds no
credential.

`calendar keep <id>` runs the `create` operation as you, with the values of
the proposal and no invitees. When the calendar accepts the event, the
proposal leaves the ledger. When it refuses, the proposal stays, so you can
read the reason and keep it again. `calendar ignore <id>` only removes the
proposal.

A proposal is checked against the calendar when you keep it, not when it is
made. A proposal for a calendar the account does not expose is therefore
accepted by `propose` and refused by `keep`. Every reader of the family sees
the waiting proposals, the proposer included.

## Invitations

`invite` is an admin operation of the plugin. It is never given to an agent,
whatever its access: an agent or a steward that runs it is refused, and the
refusal asks nothing. The only way to invite guests is for you to run
`calendar invite` yourself.

Keeping a proposal never invites anyone. The event that `keep` creates has no
guest, and the invitations that follow it are a separate act of yours.

## Scheduled runs in `calendar events`

`calendar events` lists the events of the window and, beside them, the next
runs of the schedules of herrscher in that window. A schedule that is paused
is not listed. Each run is a line of its own, reading that it is a scheduled
task of herrscher and not an event of the agenda.

The listing reads the schedules only: it writes nothing to the calendar and
never creates an event for a run. The scheduled runs appear in the text
output. With `--json` the output keeps the data of the plugin alone.

Reminders and planned sessions are not reported. herrscher keeps no reminder
of its own, and a planned session has no source that the calendar listing can
read, so neither appears in `calendar events`.

## What is not done yet

- Reminders and planned sessions are absent from the listing (see above).
- The scheduled runs appear only in the text output of `calendar events`.
- A proposal is not checked against the calendar until you keep it.
