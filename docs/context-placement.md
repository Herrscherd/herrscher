# Context placement

Each turn, the bridge builds a context from five blocks: memory recall, skills,
delegation, capabilities and identity. When the gateway sends a turn context, a
sixth block describes the conversation: where it happens, who speaks, the
capabilities the gateway offers, the recent messages and the quoted message. The
backend receives it in `Prompt.Context`.
This page records where each backend puts that text, what the bridge sends on a
later turn, and the switch that moves the blocks that do not change to the front.

## Where each backend puts the context

Every backend in the table places `Prompt.Context` in the current user message. It
is never sent as a system prompt on its own, and no backend places it before the
conversation history it keeps.

| Backend | Where the context goes | Evidence |
|---|---|---|
| claude | Content of the current user message, sent on stdin and also as an argument (see the follow-up below) | `claude-backend` `stream.go:66-70` (`turnContent`), `backend.go:118-123` (`runCmd`) |
| codex | Current user message | `codex-backend` `stream.go:66`, `backend.go:207`, `prompt.go:31` |
| cursor | Current user message, joined by `withContext` | `cursor-backend` `backend.go:173,203-204`, `stream.go:35`, `stream.go:116` |
| antigravity | Current user message, joined by `withContext` | `antigravity-backend` `backend.go:77,205-206`, `backend.go:225` |
| grok | Current user message | `grok-backend` `backend.go:111,190-191`, `prompt.go:16` |
| pixellab | Not read: the image backend ignores `Prompt.Context` | `pixellab-backend` |

The remote backend forwards the `Prompt` unchanged, so the placement above also
holds for sessions on another machine.

## What the bridge sends

The bridge concatenates the non-empty blocks with a blank line between them
(`core/bridge/turn_context.go`, `turnContext.String`). Two rules apply:

- Without the stable prefix, the order is memory, skills, delegation, capabilities,
  identity, then the turn block. Memory changes on almost every turn, so it sits
  first. The turn block changes often, and the context ledger omits it when it is
  identical to the one sent earlier, so it sits last, next to the message it describes.
- Context resend on change (`core/bridge/context_ledger.go`, see
  [Observability](observability.md#context-resend-on-change)) omits a block whose
  digest matches the one sent earlier in the same session. It applies only to
  backends that keep their own history and report their input tokens.

## The stable prefix

When the stable prefix is on, the blocks that rarely change come first: delegation,
capabilities, identity. Skills and memory follow. A backend that reuses a cached
prefix of the input then reuses the bytes of the three stable blocks from one turn
to the next, even when memory has changed. The memory block no longer breaks that
reuse.

The delegation block lists the live roster on every turn, not a snapshot taken at
start. The prefix bytes therefore stay identical only while the roster is unchanged:
adding or removing an agent, or changing its worker roles, changes the first block of
the prefix, so the next turn sends a new one. Memory changes never do.

The stable prefix is off by default, so the order of the prompt does not change for
any existing agent until the switch is turned on. Its benefit is measured per backend
and is not assumed here: no live cache measurement is recorded in this change.

### The switch

The first setting that is present wins:

1. `<home>/stable-prefix` in the agent home, holding `on` or `off` (or `1`, `true`,
   `yes`, `0`, `false`, `no`). A file that is absent or empty leaves the next setting
   in force. A file holding any other value is read as off, with a warning that names
   the file.
2. `HERRSCHER_STABLE_PREFIX`, with the same spellings, read by the daemon. Unset or
   empty leaves the next setting in force. Another value is read as off: the daemon
   starts, warns once naming the variable, and `herrscher health` lists it.
3. `stablePrefix.enabled` in `config.json`, `true` or `false`. Omitted means off. Any
   other value is read as off: the daemon starts and warns once, naming the key and
   the value, and `herrscher health` lists it.

The daemon resolves the global value (the variable, then the configuration) and hands
it to each bridge as `HERRSCHER_STABLE_PREFIX=1` only when it is on. The bridge does
not read `config.json` for this switch: the value it gets is the one the daemon
resolved.

An unparsable `config.json` stops a bridge session from starting, switches included, as it
does on master. This switch does not change that: the bridge reads the configuration
before it reads the switches.

## Follow-up: double send on the claude backend

The claude backend's `runCmd` (`claude-backend` `backend.go:118-123`) carries the
turn content both on stdin and as an argument. That sends the context twice in one
turn. The fix belongs to the `claude-backend` repository and is not part of this
change.
