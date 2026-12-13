# Following a session

`herrscher session tail` shows what a session is doing: the recent turns first,
then the events it emits while you watch, until you press Ctrl-C.

```sh
herrscher session tail --name revue
herrscher session tail --name revue --lines 50
herrscher session tail --name revue --follow=false
herrscher session tail --name revue --json
```

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `--name` | (required) | The session to follow. |
| `--lines` | `20` | How many past lines to show first, from 1 to 500. |
| `--follow` | `true` | Keep following after the history. `--follow=false` prints the history and exits. |
| `--json` | off | Print one JSON object per line instead of the readable rows. |

## Output

Each row is a clock, a label, then the text. A multi-line text is indented under
the text column.

```
14:02:11  human        corrige le test de la pagination
14:02:19  status       lecture de paginate_test.go
14:02:40  done         Le test attendait deux pages, il en faut trois.
```

The labels are `human`, `answer`, `status`, `paused`, `abandoned` and `done`
in English, and their French equivalents in French. The colors follow the
terminal palette the other CLI commands use, and disappear when the output is
not a terminal.

With `--json`, each line is an object:

```json
{"session":"revue","kind":"done","ts":"2026-12-01T13:02:40Z","text":"Le test attendait deux pages, il en faut trois."}
```

`kind` is one of `human`, `text`, `status`, `paused`, `abandoned` or `done`.
`who` and `turn_id` appear when the event carries them.

## What the history holds

The history comes from the session transcript, which keeps what a person said
and what the session answered. So the history shows `human` and `done` lines
only. Tool and status lines, pauses and abandoned turns are live events: they
appear while you follow the session, and a tail started later does not replay
them.

## Following live

The tail subscribes to the daemon's event stream before it reads the history, so
no event falls into the gap between the two. The cost is that an answer that
finishes during that moment can appear twice, once in the history and once as it
ends.

## Who may follow a session

The history goes through the daemon's authorized command socket, under the
principal of the caller. The observer and agent roles may run `session tail`;
an agent is held to its own subtree, as for `session log`, and the local operator
sees every session.

The live feed reads the daemon's event socket, which carries every session. The
client keeps only the session you named, but the socket itself does not check
the caller's principal. Anything that can already read the state file, which is
the same user on the same machine, can open that socket directly.

## Limits

- `--name` has no shell completion yet.
- Only the history is capped by `--lines`; the live feed has no cap.
- When the transcript is empty, the tail prints `No activity yet.` before it
  follows, and a session that has not spoken yet shows nothing else.
