# Client protocol

A client that is not written in Go (a desktop app, a phone, an editor extension) talks to the daemon over the same sockets the `herrscher` CLI uses. This page says how the wire is framed, how replay works, what errors look like, and how a client knows which version it speaks. The exact shape of every message is in the JSON Schema, not here.

## Where the schema lives

The messages are defined by the `protocol` package of [herrscher-contracts](https://github.com/Herrscherd/herrscher-contracts). Its generated JSON Schema is `schema/protocol.schema.json` in that repository, and each message is one definition under `$defs`. The schema is regenerated from the Go types with `go generate ./protocol/` in that repository, and a test there fails when the committed file no longer matches the types.

## Transport

Each daemon instance has two unix sockets in its runtime directory, `/run/user/<uid>/herrscher` when the systemd user session provides it, `/tmp/herrscher-<uid>` otherwise:

- `herrscher-command-<instance>.sock`, the command socket;
- `herrscher-events-<instance>.sock`, the events socket.

When the full path would be longer than a unix socket allows, the name is replaced by `hs-<key>.sock`, where `<key>` is a short digest of the name the socket would have had, so the same instance always maps to the same path. The Go client builds these names with `runtimedir.Name`, and any other client must apply the same rule.

On Windows both are named pipes with the same names. A remote session forwards the sockets back over ssh, so the client sees the same paths (see [Remote sessions](remote.md)).

## Framing

Every message is one JSON object on one line, UTF-8, ended by `\n`. A side never writes a second object on a line.

- Command socket: the client writes one `CommandRequest` line, the daemon answers with one `CommandResponse` line, and both close the connection. A request with no `argv` is malformed.
- Events socket: the daemon writes one `EventFrame` line per event. The client may write one `EventCursor` line first, within 200 ms of connecting, to catch up. A client that writes nothing gets the live stream from now on.

## Replay

An `EventCursor` names a session and optionally the last `seq` the client saw.

- With a `since` seq, the daemon replays the events of that session after it, then sends a `caught_up` frame.
- Without `since`, it replays the turn in progress, then sends `caught_up`.
- A `gap` frame with `value` `expired` says the requested seq is older than the journal keeps, or ahead of the daemon. The journal is in memory, so a daemon restart empties it.
- A `gap` frame with `value` `dropped` says this subscriber fell behind and lost events. The client should resynchronise from its last complete state.
- The `caught_up` frame's value says the state of the turn: `idle`, `running`, or `empty`.
- A cursor that is not a JSON object, or that is cut before its line ends, gets an `error` frame with `value` `malformed_cursor`, and the daemon closes the subscription. Nothing is replayed.

## Errors

A failed command answers with `err` set, the readable text for a person, and `code` set, the stable name for a program:

| `code` | Meaning |
|---|---|
| `malformed_request` | The request line is not a `CommandRequest`, or has no argv. |
| `command_failed` | The verb ran and failed. `notice`, when present, carries the encoded notice, and `output` any partial output. |

The events socket has its own error event. An `error` frame has a `value` that is one of the codes in the schema, and `malformed_cursor` is the one a cursor can cause. A `gap` frame is not an error: it says the stream lost or skipped events, and the client keeps reading.

A client also refuses on its own side, without a code on the wire, when the daemon's answer carries a `protocol` it does not speak, or no `protocol` at all.

## Version

The version is the integer `protocol` of the wire, the same in every message the daemon writes: each `CommandResponse` and each `EventFrame` carries it. The current version is `1`. A client reads it from the first line it receives and refuses a daemon whose version it does not know, instead of decoding the rest.

The events socket carries the version on every event frame instead of on a greeting line. A greeting would be one more line every subscriber must read before its first event, and it would be checked once per connection. A frame carries the version the daemon wrote it with, so every line is checked before its payload is read. A frame without `protocol`, or with another value, is refused by the Go client with a typed error that names the events socket, and the subscription ends.

## Approvals

Two messages cross the approval path, and they have different names on purpose:

- The approval socket carries an `ApprovalRequest` from the client and an `ApprovalAnswer` from the daemon, one pair per tool call. The rules that decide an answer are in [Approvals](approvals.md). A refused answer carries a `Refusal` code and a decision of `deny`, and a client must not read an allowance from a refused answer.
- The events socket carries `approval_answered`, whose `value` is the ID of the approval that was answered and whose `text` is the outcome (`allow`, `deny`, `expired` or `ended`). It is the public signal, and it never carries the answer itself.
- A bridge process receives the `ApprovalAnswer` as JSON in an `approval_answer` message on its hub connection. That message never reaches the events socket.

## Compaction payloads

The `value` of `compaction_done`, `compaction_failed`, `compact_result` and `menu` is a JSON object. Its shape is the definition the schema names in `contentSchema`, and its types are the Go types of package `protocol`.

What is checked where:

- A JSON Schema validator checks the `value` against its definition only when it asserts `contentSchema`. A validator that ignores it accepts text such as `{not json`, because the schema only requires the text to start with `{`. Any client written in another language must assert `contentSchema`.
- Even with `contentSchema` asserted, the schema cannot express everything the Go types refuse. Only the Go decoders and the tests of the contracts repository check the rest, such as the exact trigger and reason names. A client should refuse a payload that does not decode, not only one that does not validate.
- A payload that is a bare trigger, the form an older daemon wrote, is refused by the Go decoder with `eventwire.ErrNotPayload`, and the event is not shown.

## Event values

The `value` of each event type is described per type in the schema: an approval id for `approval`, `approval_risk` and `approval_subject`, a trigger for `compaction_started`, a decimal code for `backend_notice`, a fixed set for `gap`, `caught_up`, `closed` and `error`, and a JSON object for the payloads listed above. The `text` field is free text for a person and is never parsed.

`outbound_files` carries the files a turn produced for a gateway to send. Its `value` lists each file by `name` and `content_type`, and the names of the files the daemon refused. It never carries a path, neither the directory of the turn nor the path of a file, so a client of the socket cannot read the files from it.
