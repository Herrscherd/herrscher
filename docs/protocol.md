# Client protocol

A client that is not written in Go (a desktop app, a phone, an editor extension) talks to the daemon over the same sockets the `herrscher` CLI uses. This page says how the wire is framed, how replay works, what errors look like, and how a client knows which version it speaks. The exact shape of every message is in the JSON Schema, not here.

## Where the schema lives

The messages are defined by the `protocol` package of [herrscher-contracts](https://github.com/Herrscherd/herrscher-contracts). Its generated JSON Schema is `schema/protocol.schema.json` in that repository, and each message is one definition under `$defs`. The schema is regenerated from the Go types with `go generate ./protocol/` in that repository, and a test there fails when the committed file no longer matches the types.

## Transport

Each daemon instance has two unix sockets in its runtime directory, `/run/user/<uid>/herrscher` when the systemd user session provides it, `/tmp/herrscher-<uid>` otherwise:

- `herrscher-command-<instance>`, the command socket;
- `herrscher-events-<instance>`, the events socket.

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

## Errors

A failed command answers with `err` set, the readable text for a person, and `code` set, the stable name for a program:

| `code` | Meaning |
|---|---|
| `malformed_request` | The request line is not a `CommandRequest`, or has no argv. |
| `command_failed` | The verb ran and failed. `notice`, when present, carries the encoded notice, and `output` any partial output. |

A client also refuses on its own side, without a code on the wire, when the daemon's answer carries a `protocol` it does not speak, or no `protocol` at all. The `gap` values above are the only errors on the events socket.

## Version

Every `CommandResponse` carries `protocol`, the version of the protocol the daemon speaks. The current version is `1`. A client reads it from the first response it receives and refuses a daemon whose version it does not know, instead of decoding its messages.

The version sits in the command response and not on the events socket because the events socket has no reply to hang it on, and adding a greeting line would change the stream every client reads. A client that subscribes to events first learns the version from its first command response of the same instance, before it decodes any frame. A daemon from before the version field answers without `protocol`, which a client reads as a refusal.

## Approvals

The approval socket carries an `ApprovalRequest` from the client and an `ApprovalAnswer` from the daemon, one pair per tool call. The rules that decide an answer are in [Approvals](approvals.md). A refused answer carries a `Refusal` code and a decision of `deny`, and a client must not read an allowance from a refused answer.

## Compaction payloads

The `value` of `compaction_done` and `compaction_failed` is a JSON object. A payload that is a bare trigger, the form an older daemon wrote, is refused with a decode error that matches `eventwire.ErrNotPayload`, and the event is not shown.

## Event values

The `value` of each event type is described per type in the schema: an approval id for the approval events, a trigger for `compaction_started`, a decimal code for `backend_notice`, and a fixed set for `gap`, `caught_up` and `closed`. Events whose `value` is free text, such as `pick` or `menu`, are described in the schema as such.
