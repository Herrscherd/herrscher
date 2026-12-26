# Client protocol

A client that is not written in Go (a desktop app, a phone, an editor extension) talks to the daemon over the same sockets the `herrscher` CLI uses. This page says how the wire is framed, how replay works, what errors look like, and how a client knows which version it speaks. The exact shape of every message is in the JSON Schema, not here.

## Where the schema lives

The messages are defined by the `protocol` package of [herrscher-contracts](https://github.com/Herrscherd/herrscher-contracts). Its generated JSON Schema is `schema/protocol.schema.json` in that repository, and each message is one definition under `$defs`. The schema is regenerated from the Go types with `go generate ./protocol/` in that repository, and a test there fails when the committed file no longer matches the types.

## Transport

Each daemon instance has an operator command socket and an events socket in its runtime directory, `/run/user/<uid>/herrscher` when the systemd user session provides it, `/tmp/herrscher-<uid>` otherwise:

- `herrscher-command-<instance>.sock`, the operator command socket;
- `herrscher-events-<instance>.sock`, the events socket.

Each session also has its own command socket, `herrscher-command-<instance>-s-<session>.sock`, which the daemon opens with the session's hub (`core/internal/daemonsocket`). It takes the same `CommandRequest` lines and answers with the same `CommandResponse` lines as the operator socket.

When the full path would be longer than a unix socket allows, the name is replaced by `hs-<key>.sock`, where `<key>` is a short digest of the name the socket would have had, so the same instance always maps to the same path. The Go client builds these names with `runtimedir.Name`, and any other client must apply the same rule.

On Windows both are named pipes with the same names. A remote session forwards the sockets back over ssh, so the client sees the same paths (see [Remote sessions](remote.md)).

## Framing

Every message is one JSON object on one line, UTF-8, ended by `\n`. A side never writes a second object on a line.

- Command socket: the client writes one `CommandRequest` line, the daemon answers with one `CommandResponse` line, and both close the connection. A request with no `argv` is malformed. A line that is empty, cut before its end, or not a request, and a connection that sends nothing before the read timeout, all get a `malformed_request` answer before the connection closes, when the write is still possible.
- Events socket: the daemon writes one `EventFrame` line per event. The client may write one `EventCursor` line first, within 200 ms of connecting, to catch up. A client that writes nothing gets the live stream from now on.

## Replay

An `EventCursor` names a session and optionally the last `seq` the client saw.

- With a `since` seq, the daemon replays the events of that session after it, then sends a `caught_up` frame.
- Without `since`, it replays the turn in progress, then sends `caught_up`.
- A `gap` frame with `value` `expired` says the requested seq is older than the journal keeps, or ahead of the daemon. The journal is in memory, so a daemon restart empties it.
- A `gap` frame with `value` `dropped` says this subscriber lost events: it fell behind, and the daemon drops its lines rather than block a turn on it, or it lost the state needed to tell what it missed (see the late cursor below). The client should resynchronise from its last complete state.
- The `caught_up` frame's value says the state of the turn: `idle`, `running`, or `empty`.
- A cursor that is not a JSON object, that is cut before its line ends, or that carries a `since` without a `session`, gets an `error` frame with `value` `malformed_cursor`, and the daemon closes the subscription. Nothing is replayed. This answer is given only to a cursor sent within the 200 ms window after connecting. A cursor line ends at its `\n`, or at the end of the stream when the client closes its write side, as long as it is shorter than the byte bound: a valid object ended by the end of the stream is replayed like one ended by `\n`.
- A cursor object with neither `session` nor `since` (`{}`) is no cursor: it asks for no replay, so the subscriber gets the live stream only, in the 200 ms window and after it, with no gap.

Each event carries `at_ms`, the instant it was published, in milliseconds since the Unix epoch. The daemon stamps it once, when it publishes the event on the bus, and the journal keeps that stamp, so a replayed event returns the instant it was first published, not the instant of the replay. `at_ms` is absent on the frames the daemon writes itself, such as `gap` and `caught_up`, and on any event the daemon did not publish.

### Late cursor

A cursor written after the 200 ms window is never answered with an `error` frame, nor with a `gap` frame of value `expired`. It may only produce a `gap` frame of value `dropped`, and only when the daemon has nothing to replay for it, or a replay it cannot give:

- An unreadable line (not a JSON object, cut by the byte bound, or with a `since` and no `session`) gets `dropped`, because the daemon cannot know what the client has seen.
- A readable cursor whose replay would hold events, or whose `since` the journal no longer keeps, gets `dropped`. An expired `since` counts even when the client missed nothing, because the daemon cannot tell that case apart from a real loss.
- The floor the journal keeps rises when it evicts its quietest session to make room for a new one. A cursor whose session the journal no longer keeps is checked against that floor, so a `since` below it counts as expired even when the eviction was of another session and the client missed nothing.
- A readable cursor whose replay would be empty gets no gap, and so does a cursor with neither `session` nor `since` (`{}`), which asks for no replay.
- A blank line (empty, or only whitespace) gets no gap.
- A late cursor is read up to its `\n`, or to the end of the stream, with no deadline. A client that writes a cursor and keeps its write side open without ending the line gets nothing from the daemon until it closes the stream, and the live stream keeps flowing meanwhile.

The late cursor only ever sends the `dropped` frame. The client resynchronises from its last complete state, as above.

## Errors

Each socket has its own set of stable codes, and the schema lists each set where it applies: a code of one socket is refused on another. A code is a name for a program. A request the daemon refuses on a socket is answered with its code before the connection closes, when the write is possible.

The command socket answers a failed command with `err` set, the readable text for a person, and `code` set:

| `code` | Meaning |
|---|---|
| `malformed_request` | The request line is not a `CommandRequest`, has no argv, or never arrived in time. |
| `command_failed` | The verb ran and failed. `notice`, when present, carries the encoded notice, and `output` any partial output. |

A reader that receives a `code` this version does not define, such as one a newer daemon writes, reads it as `unknown` and keeps the `err` text, so the error still shows. The daemon itself writes only the two codes of the table.

The events socket has its own error event. An `error` frame has a `value` that is one of its codes, and `malformed_cursor` is the one a cursor can cause. A `gap` frame is not an error: it says the stream lost or skipped events, and the client keeps reading.

The approval socket answers with an `ApprovalAnswer` whose `Refusal` is set, and whose `Decision` is `deny`. The codes it writes are these:

| `Refusal` | Meaning |
|---|---|
| `invalid` | The request line is not an `ApprovalRequest`, is empty, or speaks another `protocol`. |
| `too_large` | The request line exceeds 64 KiB. |
| `too_many` | The socket already answers its maximum of connections. |
| `deadline` | The client sent no line before the read deadline, or the daemon gave no answer within ten minutes. |
| `stream_closed` | The client closed the connection before sending a line. |
| `cancelled` | The daemon stopped while the request waited for its answer. |
| `unclassified` | Any other failure to read the request. |

No code of the approval socket allows anything, and a client reads a refused answer as a denial. The other `Refusal` codes of the contracts (`no_asker`, `send_failed`) are not written on the approval socket.

A client also refuses on its own side, without a code on the wire, when the daemon's answer carries a `protocol` it does not speak, or no `protocol` at all. The approval socket is versioned the same way: each `ApprovalRequest` and each `ApprovalAnswer` carries `protocol`, the daemon answers a request of another version or without one with `invalid`, and the Go client returns `contracts/approvalsock.ErrProtocolMismatch` for an answer of another version, which the hook reports as a denial.

The `ok` field of a command answer is text for every verb. For `session list --json` that text is a JSON `SessionList`, the definition the schema names `SessionList`, and the schema does not attach it to `ok`: a client reads the text as a `SessionList` only for that command.

## Version

The version is the integer `protocol` of the wire, the same in every message the daemon writes: each `CommandResponse` and each `EventFrame` carries it. The current version is `2`. A client reads it from the first line it receives and refuses a daemon whose version it does not know, instead of decoding the rest.

The version also guards the fields that a daemon may omit. `SessionInfo` carries `ContextWindow` (the size of the model's context, zero when the daemon gives none) and `PullRequest` (omitted when the session has no pull request). The Go decoder does not require the `ContextWindow` key: a message without it decodes to zero. A client refuses a daemon whose `protocol` is not the version it speaks before it reads `ok`, so a session list of another version is refused whole and never shown with a zero context window.

The events socket carries the version on every event frame instead of on a greeting line. A greeting would be one more line every subscriber must read before its first event, and it would be checked once per connection. A frame carries the version the daemon wrote it with, so every line is checked before its payload is read. A frame without `protocol`, or with another value, is refused by the Go client with a typed error that names the events socket, and the subscription ends.

## Approvals

Five messages cross the approval path, and they have different names on purpose: the request and the answer on the approval socket, `approval_ask` and `approval_answer` on the daemon's hub, and `approval_answered` on the events socket.

- The approval socket carries an `ApprovalRequest` from the client and an `ApprovalAnswer` from the daemon, one pair per tool call. The rules that decide an answer are in [Approvals](approvals.md). A refused answer carries a `Refusal` code and a decision of `deny`, and a client must not read an allowance from a refused answer.
- The events socket carries `approval_answered`, whose `value` is the ID of the approval that was answered and whose `text` is the outcome (`allow`, `deny`, `expired` or `ended`). It is the public signal, and it never carries the answer itself.
- A bridge process sends each `ApprovalRequest` as JSON in an `approval_ask` message on its hub connection, and receives the `ApprovalAnswer` as JSON in an `approval_answer` message on the same connection. Both carry `protocol`, as the approval socket does: the daemon writes its version on every answer, and it refuses a request whose version is absent or unknown with a denial whose `Refusal` is `invalid`, and whose `Reason` is text for the person. The bridge reads the version of an answer before anything else. An answer of another version, or without one, and a denial whose `Refusal` is `invalid`, both make the pending request refused with a typed refusal: an answer of another protocol is never read as a decision. The schema describes both messages as `HubApprovalAsk` and `HubApprovalAnswer`, and they never reach the events socket.

## Compaction payloads

The `value` of `compaction_done`, `compaction_failed`, `outbound_files` and `menu` is a JSON object. Its shape is the definition the schema names in `contentSchema`, and its types are the Go types of package `protocol`.

What is checked where:

- A JSON Schema validator checks the `value` against its definition only when it asserts `contentSchema`. A validator that ignores it accepts text such as `{not json`, because the schema only requires the text to start with `{`. Any client written in another language must assert `contentSchema`.
- A `reason` of `compaction_failed` is one of the closed set the schema lists, and the daemon writes only those. A Go reader reads any other reason, the empty one included, as `unknown`, so a failure from a newer daemon still shows as a failure. A schema validator refuses such a reason, and a client in another language should refuse the payload, not show it as a known reason.
- A payload that is not a JSON object is refused by the Go decoder with `eventwire.ErrNotPayload`, and the event is not shown.

## Event values

The `value` of each event type is described per type in the schema: an approval id for `approval`, `approval_risk`, `approval_subject` and `approval_answered`, a trigger for `compaction_started`, a decimal code for `backend_notice`, a fixed set for `gap`, `caught_up`, `closed` and `error`, and a JSON object for the payloads listed above. The `text` field is free text for a person and is never parsed, except for `approval_answered`, whose `text` is the outcome and is read as one of `allow`, `deny`, `expired` or `ended`.

The `project` event says that the project of a session changed: `project` carries the new project and `notice` the `session.project_set` notice that a gateway or a terminal renders in its language. Its `value` is empty. The daemon writes it only after the change is saved, and never when the project stays the same, the move is refused or the save fails.

The final `reply` event of a turn carries `summary` when the turn completed: the same `TurnSummary` object as in `herrscher notice list`, with `files` (omitted when the worktree could not be read), `tests` (`passed` or `failed`, omitted when the turn gives no verdict), `duration_ms` (omitted when unknown) and `ready_to_push`. An interrupted or failed turn carries no summary. The `notice` events of the daemon carry the facts of their code: a red check names `Check`, `Failed` and `Total`, a merged pull request names its `Title` when it has one, and a memory ceiling names the `Host` of the session when it has one and the masked `Command` of the shell call that was running. The `notice list` command, which keeps the last 200 of these announcements and turn ends in the daemon's memory, is described in [sessions](sessions.md#recent-announcements-notice-list).

The history and compaction exchanges between the daemon and its bridge (`history_*`, `compact`, `compact_now`, `compact_progress`, `compact_result` and `compact_error`) never reach the events socket: a client does not see them, and the schema does not describe them.

`outbound_files` carries the files a turn produced for a gateway to send. Its `value` lists each file by `name` and `content_type`, and the names of the files the daemon refused. It never carries a path, neither the directory of the turn nor the path of a file, so a client of the socket cannot read the files from it.
