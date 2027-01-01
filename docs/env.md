# Environment variables

Herrscher is configured by precedence, highest first:
**CLI flag → environment → `config.json` → built-in default**. At startup the
host auto-loads a project-root `.env` so every command, and every plugin's
config resolution, sees its vars without an explicit `--env-file`. A real
environment variable always wins over the file.

The key point: the **active gateway plugin declares its own required vars** (the
Discord gateway needs `DISCORD_BOT_TOKEN`); the host resolves them generically.
The variables below are the ones the host and the bundled plugins read.

## Gateway and state (Discord / dctl)

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `DISCORD_BOT_TOKEN` | unset (required for the Discord gateway) | The Discord bot token. Required when the active gateway is Discord; read with echo disabled by the `setup` wizard. | Discord gateway plugin |
| `DISCORD_USER_ID` | unset (required for the Discord gateway) | The Discord user the bot obeys. It reads every channel it can see, but only this user's mentions and replies make it act: the bot is bound to a person, not to a channel. | Discord gateway plugin |
| `DISCORD_VERBOSITY` | `silent` | How much of a turn is posted in-channel: `silent` (the answer and nothing else), `quiet` (adds a live list of tool names), `actions` (adds each tool's detail), `full` (adds the assistant's thinking). Raise it only in a channel you would not mind screenshotting. | Discord gateway plugin |
| `DISCORD_CONTEXT_MESSAGES` | `30` | How many prior channel messages are carried into the turn as context, all authors. | Discord gateway plugin |
| `DISCORD_TIDY_PINGS` | off | Delete the message that opened a turn once its answer is posted, so a channel keeps the work rather than the requests. Only the spellings people write (`1`, `true`, `yes`, `on`) count as on: a typo must not switch on something that deletes. | Discord gateway plugin |
| `DISCORD_MESSAGE_DELETES` | off | Contribute the `discord message delete` verb to the daemon. Off, the verb is absent from the registry rather than present and failing: a command that was never registered cannot be talked into running by a message asking for it. On, it still refuses any message the bot did not write. | Discord gateway plugin |
| `TELEGRAM_BOT_TOKEN` | unset (required for the Telegram gateway) | The token BotFather gave. Keep the bot's privacy mode on and set no webhook: Telegram refuses polling while one is set. | Telegram gateway plugin |
| `TELEGRAM_USER_ID` | unset | The numeric id of the user the bot always obeys. The gateway refuses to start unless this, `TELEGRAM_ALLOWED_USERS` or `TELEGRAM_ALLOW_ALL_USERS` says who may talk to it. | Telegram gateway plugin |
| `TELEGRAM_ALLOWED_USERS` | unset | Numeric user ids allowed to make the bot act, comma or space separated. | Telegram gateway plugin |
| `TELEGRAM_ALLOWED_CHATS` | unset (no group) | Numeric ids of the groups the bot answers in. A group not listed here stays closed. | Telegram gateway plugin |
| `TELEGRAM_ALLOW_ALL_USERS` | off | Let anyone who can reach the bot make it act. | Telegram gateway plugin |
| `TELEGRAM_AGENT` | unset | The persona every Telegram session runs as. | Telegram gateway plugin |
| `DCTL_STATE_DIR` | `~/.config/dctl` | Where the gateway keeps its own `0600` stores (`discord-allow.json`, `discord-router.json`). | Discord gateway plugin |
| `HERRSCHER_OWNER_ID` | none | Owner snowflake; the fallback the per-daemon instance id is derived from (`u` and its last eight characters) when `HERRSCHER_INSTANCE_ID` is unset. Once the state holds an id, that id wins, and an owner whose derived id differs refuses the start. See [The state file](sessions.md#the-state-file). | Host |
| `HERRSCHER_STATE_DIR` | `~/.config/herrscher` | The state directory (holds `state.json`); also the root of durable agent homes (`<stateDir>/agents/<name>/`). | Host |
| `HERRSCHER_INSTANCE_ID` | none | Namespace slug for shared resources (worktrees, branches, sockets, channel titles), which isolates daemons sharing a repository or a home. Without any instance or owner setting (this variable, `serve -instance`, `"instance"` in `config.json`, `HERRSCHER_OWNER_ID`, `"owner"` in `config.json`), the first daemon start generates an id and writes it into the state. An operator command that runs with it writes it with the first change it saves. Once the state holds an id, that id wins, and a different value here refuses the start. See [The state file](sessions.md#the-state-file). | Host |
| `HERRSCHER_SELF_TOOLS` | on | `off` (or `0`, `false`, `no`) stops declaring the `herrscher` MCP server in session worktrees; it wins over `selfTools.enabled` in `config.json`. See [Self tools](self-tools.md). | Host |
| `HERRSCHER_PLUGIN_WRITES` | `allow` | How a session's agent role treats a verb a plugin contributes that it did not declare read only: `allow` runs it at once, `ask` puts it to the operator, of a steward too. A verb declared at the administer level is never put to the operator for a session, whatever the setting. Any other value, here or in `config.json`, reads as `ask`, is logged once and shows in `herrscher health`; it never stops the daemon, and `config set` refuses it. Wins over `approvals.pluginWrites`. See [Approvals](approvals.md#the-verbs-plugins-contribute). | Host |
| `HERRSCHER_SELF_TOOLS_EXPOSE` | `core` | `all` gives every daemon verb a tool of its own in `herrscher mcp`; `core` gives the everyday reads a tool and reaches the rest through `herrscher_run`. Wins over `selfTools.expose`. | `herrscher mcp`, Host |
| `HERRSCHER_SELF_TOOLS_BYTES` | set by the daemon | The weight of the self tools declarations, handed to each bridge so it reports it in the turn's context sizes. | Bridge |
| `HERRSCHER_CONTEXT_LIMIT` | the window of the session's model | The window size in tokens, for every vendor, when it is a positive whole number. It wins over the `contextLimits` table of `config.json`. An empty value, or one that is not a positive integer, is ignored with a warning. Sets the percentages of the `/context` gauge and the compaction threshold. See [Context tokens](context.md#measuring). | Host, TUI |
| `HERRSCHER_CONTEXT_DELTA` | off | Accepted values, case and surrounding spaces ignored: `1`, `true`, `on` or `yes` turn the daemon default on, so an injected context block is resent only when its content changed in the same session, for backends that keep their own history; `0`, `false`, `off` or `no` turn it off for every session whose `context-delta` file is absent or empty, whatever `config.json` says. Empty or unset leaves the next setting in force. Precedence: the agent's `<home>/context-delta` file, then this variable, then `contextDelta.enabled` in `config.json`. Any other value (for example `maybe`) is read as off: the daemon starts, warns once naming the variable and the value, and `herrscher health` lists it; an unknown value in the agent file is read as off for that session, with a warning naming the file. See [Observability](observability.md#context-resend-on-change). | Host, Bridge |
| `HERRSCHER_STABLE_PREFIX` | off | Accepted values, case and surrounding spaces ignored: `1`, `true`, `on` or `yes` turn the daemon default on, so the delegation, capabilities and identity blocks come first in the prompt and the memory block last; `0`, `false`, `off` or `no` turn it off for every session whose `stable-prefix` file is absent or empty, whatever `config.json` says. Empty or unset leaves the next setting in force. Precedence: the agent's `<home>/stable-prefix` file, then this variable, then `stablePrefix.enabled` in `config.json`. Any other value (for example `maybe`) is read as off: the daemon starts, warns once naming the variable and the value, and `herrscher health` lists it; an unknown value in the agent file is read as off for that session, with a warning naming the file. See [Context placement](context-placement.md#the-stable-prefix). | Host, Bridge |

Each agent can have its own bot on a gateway. Its token is the variable
`<KIND>_BOT_TOKEN_<NAME>`, the gateway kind and the agent name in capitals with
dashes turned into underscores (`DISCORD_BOT_TOKEN_RIN`,
`TELEGRAM_BOT_TOKEN_MY_AGENT`). Keep it with `herrscher bot token <agent> <gateway>`
from a terminal: the token is typed with echo off and never given as an argument.
The vault holds it (`env.<NAME>`), as `herrscher env set` would store it, and the
daemon reads it at startup, so a new token takes effect after a restart. A variable
of the same name in the process environment takes precedence over the vault, and the
command says so when it finds one. Agents whose names clash on one key
(`my-agent` and `my_agent`) are refused, and the command names both. The token never
goes in the agent's folder.

## Backends

Every agent backend plugin declares the same shape, with only the prefix and a couple
of defaults change. Which one is active comes from `--vendor` then
`HERRSCHER_BACKEND` (see Transport); only the active
backend's vars are read.

| Setting | Claude | Codex | Cursor | Grok | Antigravity | Meaning |
|---------|--------|-------|--------|------|-------------|---------|
| `cmd` | `CLAUDE_CMD` (`claude`) | `CODEX_CMD` (`codex`) | `CURSOR_CMD` (`agent`) | `GROK_CMD` (`grok`) | `ANTIGRAVITY_CMD` (`agy`) | Base command to run the agent. A oneshot `CLAUDE_CMD` receives the turn on standard input only, never as an argument: a command that reads only its arguments receives an empty turn. herrscher adds no error of its own: a command that exits with an error makes the turn fail with that error. |
| `model` | `CLAUDE_MODEL` | `CODEX_MODEL` | `CURSOR_MODEL` | `GROK_MODEL` | `ANTIGRAVITY_MODEL` | Model override. Unset ⇒ the CLI's own default. |
| `stream` | `CLAUDE_STREAM` (`true`) | `CODEX_STREAM` (`true`) | `CURSOR_STREAM` (`true`) | no setting, always streaming-json | no setting, always stream-json | Streaming mode: stream-json, persistent app-server and resume-based stream for Claude, Codex and Cursor; Grok and Antigravity always stream. For Claude and Codex, exactly the string `false` disables it. Cursor also takes `off` and every false spelling of a boolean (`0`, `f`, `false`), and refuses a value that is not a boolean. |
| `dir` | `CLAUDE_DIR` | `CODEX_DIR` | `CURSOR_DIR` | `GROK_DIR` | `ANTIGRAVITY_DIR` | Working directory. |
| `kind` | `CLAUDE_KIND` | `CODEX_KIND` | `CURSOR_KIND` | no setting | no setting | Backend kind. |
| `effort` | no variable | `CODEX_EFFORT` | no variable | `GROK_EFFORT` | `ANTIGRAVITY_EFFORT` | Reasoning effort override (Codex, Grok and Antigravity): Grok takes `low`, `medium`, `high` or `xhigh`, Antigravity `low`, `medium`, `high`, `xhigh` or `max`. |

The `llm` extractor has **no env vars of its own**: it resolves the first
registered backend the same way the host does, so it reads that backend's
settings (`CLAUDE_MODEL`, `CLAUDE_CMD`, …).

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `HERRSCHER_CURATION_MODEL` | none (⇒ the backend's own model) | Overrides *any* setting whose env name ends in `MODEL` when the extractor builds its curation backend, so curation can run on a cheaper/faster model than the conversation. | `llm` extractor |

## Memory

The vault path and the per-node budget are read by the **Obsidian memory plugin**;
`AGENT_USER_BUDGET` by the **host** (durable-agent store). All are optional.

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `OBSIDIAN_VAULT` | `~/.herrscher/memory` (auto-provisioned) | Path of the durable-memory Obsidian vault. Optional: if unset, the plugin creates the vault at the default location. | Memory plugin (Obsidian) |
| `OBSIDIAN_NODE_BUDGET` | `2000` | Per-node Body budget in runes; a record that overflows raises a `BudgetError` the learner consolidates against. `0` disables. | Memory plugin (Obsidian) |
| `AGENT_USER_BUDGET` | `1500` | Rune budget for the durable `USER.md` identity/prefs file. `≤0` disables. | Host (agent store) |

## Learning / consolidation (orchestrator)

Read by the **orchestrator** when learning is enabled (an extractor is named).
Every one is optional and defaults to off or conservative, so an untuned deployment
runs the plain persist-only learner. See [Learning](sessions.md#learning) for
what each pass does.

| Variable | Default | Meaning |
|----------|---------|---------|
| `AGENT_STALE_DAYS` | `30` | Days of no re-observation before a node is marked **stale**; `≤0` disables. |
| `AGENT_ARCHIVE_DAYS` | `90` | Days of no re-observation before a node is **archived** (dropped from recall); `≤0` disables. |
| `MEMORY_MERGE_MIN` | `0` (off) | Min nodes in a domain group before the merge pass folds them into an umbrella. |
| `MEMORY_MERGE_TARGET` | `stale` | Which nodes merge considers: `stale` \| `active` \| `all`. |
| `MEMORY_MERGE_MAX` | `40` | Cap on nodes handed to the merger per domain group. |
| `MEMORY_PROMOTE_MIN_AGE_DAYS` | `0` (off) | Days a private skill must age before the curator promotes it to the shared project scope. |
| `MEMORY_REPORT_ENABLED` | `true` (on) | Write a REPORT audit node at the end of a pass that made ≥1 transition. Boolean (see below); default **on**. |
| `MEMORY_REPORT_PREFIX` | `reports/` | Key prefix each report node is written under (a timestamp is appended). |
| `MEMORY_IDLE_DAYS` | `0` (off) | Days since the last consolidation before the inactivity trigger may fire; `≤0` disables it. |
| `MEMORY_IDLE_HOURS` | `2` | Quiet period (no observed turn) required once `MEMORY_IDLE_DAYS` has elapsed; `0` removes the quiet gate. Only consulted when `MEMORY_IDLE_DAYS > 0`. |
| `MEMORY_RAW_ARCHIVE` | off | Archive one untruncated raw transcript node per turn (full-text tier), surfaced only by `memory search --raw`. Boolean (see below); default **off** (it is append-heavy). |
| `MEMORY_LEARNED_SKILLS` | off | Let the agent write its own skills with `<skill name="…">`; the host projects them into the session worktree as `SKILL.md` and using one keeps it alive. Sharing one with the project's other agents still needs an explicit `herrscher skill approve`. Boolean (see below); default **off**. |

### How the orchestrator's boolean settings parse

`MEMORY_REPORT_ENABLED`, `MEMORY_RAW_ARCHIVE` and `MEMORY_LEARNED_SKILLS` go through
**one shared parser**. They differ only in their default, never in how a value is read:

- **True**: `true`, `1`, `on`, `yes`.
- **False**: `false`, `0`, `off`, `no`.
- Matching is **case-insensitive** and surrounding **whitespace is trimmed**, so
  `TRUE` and ` on ` mean what you meant.
- **Anything else** (unset, empty, a typo, garbage) falls back to that
  setting's default (`MEMORY_REPORT_ENABLED` on, the other two off).

## Skills

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `SUPERSET_HOME` | `~/.superset` | The Superset state directory. Its existence is what the plugin takes as proof that Superset runs on this machine: absent, the plugin hands over no playbooks and the daemon says so on stderr. A leading `~/` is expanded. | herrscher-superset-skills plugin |

A skills plugin builds no port, so this is the whole of its configuration, and
unlike a gateway's token, an unresolved **required** setting on a skills plugin
skips that plugin rather than being ignored: the playbooks are its own, so their
configuration is its own too.

## Compaction (Jev)

These settings are read by the herrscher-jev-compactor
plugin, and only when `compactStack` names `jev`. A daemon whose stack does not name `jev`
never builds the stage and reads none of them.

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `TYPESAFE_API_KEY` | **required** | The TypeSafe API key. **Required as soon as `jev` is in `compactStack`**: without it, `herrscher serve` refuses to start and names the missing variable, with no fallback that would drop the stage quietly. | herrscher-jev-compactor plugin |
| `JEV_MODEL` | `jev-latest` | The Jev model asked. | herrscher-jev-compactor plugin |
| `JEV_ENDPOINT` | `https://api.typesafe.ai/v1/systemone` | The System One URL, https only. | herrscher-jev-compactor plugin |
| `JEV_KEEP_THRESHOLD` | `0.5` | Probability, 0 to 1, at or above which a call or its output stays. | herrscher-jev-compactor plugin |
| `JEV_KEEP_CALL_THRESHOLD` | `JEV_KEEP_THRESHOLD` | Probability, 0 to 1, at or above which a call stays. | herrscher-jev-compactor plugin |
| `JEV_KEEP_RESULT_THRESHOLD` | `JEV_KEEP_THRESHOLD` | Probability, 0 to 1, at or above which the full output stays. | herrscher-jev-compactor plugin |
| `JEV_RULES` | none | Per-tool actions (`keep`, `prune`, `truncate`), without asking Jev. | herrscher-jev-compactor plugin |
| `JEV_PIN_INPUTS` | none | Comma-separated substrings: a call whose input contains one always stays. | herrscher-jev-compactor plugin |
| `JEV_KEEP_ERRORS` | `false` | `true` keeps the output of a failed call. | herrscher-jev-compactor plugin |
| `JEV_INCLUDE_EMPTY_RESULTS` | `false` | `true` also judges calls whose result is empty, including calls still running. | herrscher-jev-compactor plugin |
| `JEV_MIN_RESULT_CHARS` | `0` | Outputs shorter than this many characters always stay. | herrscher-jev-compactor plugin |
| `JEV_MAX_PRUNED` | `0` | Most tool calls one compaction edits, pruned or truncated. `0` for no limit. | herrscher-jev-compactor plugin |
| `JEV_MAX_REMOVED_SHARE` | `1` | Most of the history, above 0 up to 1, one compaction may remove. Measured in `JEV_REDUCTION_UNIT`. | herrscher-jev-compactor plugin |
| `JEV_PRESERVE_RECENT` | `6` | Newest messages whose calls are pinned. | herrscher-jev-compactor plugin |
| `JEV_PRESERVE_RECENT_TOKENS` | `0` | Token budget of the newest messages whose tool calls are never pruned. `0` for none. | herrscher-jev-compactor plugin |
| `JEV_PRESERVE_TURNS` | `0` | Everything after the Nth last user message is never pruned. `0` for none. | herrscher-jev-compactor plugin |
| `JEV_PRESERVE_FIRST` | `true` | `true` keeps the first message of the history, the initial request, never pruned or abridged. | herrscher-jev-compactor plugin |
| `JEV_TRUNCATE_HEAD` | `300` | Characters kept from an output Jev lets go. `0` for none. | herrscher-jev-compactor plugin |
| `JEV_TRUNCATE_TAIL` | `0` | Characters kept from the end of an output Jev lets go. Needs herrscher-claude-backend v0.14.0 or later. | herrscher-jev-compactor plugin |
| `JEV_MIN_REDUCTION` | `0.25` | Share of the history, 0 to 1, that stops the stack. | herrscher-jev-compactor plugin |
| `JEV_REDUCTION_UNIT` | `characters` | Unit of `JEV_MIN_REDUCTION`: `characters`, or estimated `tokens`. | herrscher-jev-compactor plugin |
| `JEV_TRIGGER_PERCENT` | `0` | Share of the context window, in percent, from which the host runs Jev before `compactAt`. `0` runs it at `compactAt`. A value outside 0 to 100 is refused. | herrscher-jev-compactor plugin |
| `JEV_ON_SHORT` | `keep` | Short reduction: `keep` leaves it to the next stage, `done` stops the stack, `revert` leaves the history as it was. | herrscher-jev-compactor plugin |
| `JEV_MAX_STATE_TOKENS` | `25000` | Token budget of the state, below `JEV_MAX_REQUEST_TOKENS`. | herrscher-jev-compactor plugin |
| `JEV_MAX_REQUEST_TOKENS` | `30000` | Token budget of one request. | herrscher-jev-compactor plugin |
| `JEV_RETRIES` | `0` | Times a request is sent again after a `429` or a `5xx`, 10 at most. | herrscher-jev-compactor plugin |
| `JEV_RETRY_BACKOFF` | `1s` | First wait before a retry, doubled at each retry, capped at 30 s. | herrscher-jev-compactor plugin |
| `JEV_MAX_REQUESTS` | `0` | Most requests sent to Jev for one compaction, retries included. `0` for no cap. | herrscher-jev-compactor plugin |
| `JEV_MAX_SENT_TOKENS` | `0` | Most tokens sent to Jev for one compaction, retries included and estimated. `0` for no cap. | herrscher-jev-compactor plugin |
| `JEV_DECISION_LOG` | empty | JSONL file where each decision on a tool call is appended, with a compaction id. Created in mode 0600, moved to `<file>.1` at 10 MiB. | herrscher-jev-compactor plugin |
| `JEV_REPLAY_DIR` | empty | Directory where each compaction writes one JSON snapshot for `cmd/jev-bench`. Created in mode 0700, files in mode 0600. A snapshot holds the full history in clear. | herrscher-jev-compactor plugin |
| `JEV_INCREMENTAL` | `false` | `true` does not ask Jev again about the calls it already kept in an earlier compaction of the same session, while their content and the goal stay the same. | herrscher-jev-compactor plugin |
| `JEV_MAX_PARALLEL` | `4` | Requests sent to Jev at once, at least 1. | herrscher-jev-compactor plugin |
| `JEV_DRY_RUN` | `false` | `true` computes what Jev would prune and changes nothing. | herrscher-jev-compactor plugin |
| `JEV_STATE_INPUT_RUNES` | `1000,200,60` | Three cut levels of tool inputs in the state, longest first. | herrscher-jev-compactor plugin |
| `JEV_STATE_TEXT_HEAD` | `400` | Characters kept at the head of a long text when the state abridges it. `0` for none. | herrscher-jev-compactor plugin |
| `JEV_STATE_TEXT_TAIL` | `150` | Characters kept at the tail of a long text when the state abridges it. `0` for none. | herrscher-jev-compactor plugin |
| `JEV_STATE_CONTEXT` | built-in text | Context text Jev reads, replacing the built-in one when set. | herrscher-jev-compactor plugin |
| `JEV_STATE_STAGES` | all, in order | Reduction stages allowed, among `abridge_texts`, `collapse_messages`, `compact_calls`, `leave_out` and `merge_calls`. | herrscher-jev-compactor plugin |
| `JEV_GOAL_SOURCE` | `auto` | The goal: `auto` (the instruction, then the last prompts), `prompts`, or `fixed`. | herrscher-jev-compactor plugin |
| `JEV_GOAL_TEXT` | none | The fixed goal, required when `JEV_GOAL_SOURCE` is `fixed`. | herrscher-jev-compactor plugin |
| `JEV_GOAL_PROMPTS` | `3` | Number of the last user prompts that make the goal, at least 1. | herrscher-jev-compactor plugin |
| `JEV_GOAL_PROMPT_RUNES` | `500` | Characters kept of each prompt in the goal, at least 1. | herrscher-jev-compactor plugin |
| `JEV_TIMEOUT` | `2m0s` | Timeout of one request, as a Go duration. | herrscher-jev-compactor plugin |

## PixelLab

These settings are read by the herrscher-pixellab-backend plugin, and only when `backend: pixellab` is selected.

| Variable | Default | Meaning |
|----------|---------|---------|
| `PIXELLAB_ACCOUNTS` | none | Inline account list, `<secret> [| version] [| tier]`, separated by `;` or a newline. |
| `PIXELLAB_ACCOUNTS_FILE` | none | File holding the same list. Read when `PIXELLAB_ACCOUNTS` is empty. |
| `PIXELLAB_ASEPRITE_DIR` | `~/.config/aseprite/extensions` | Directory of the Aseprite extensions, which can supply an account. |
| `PIXELLAB_ENDPOINT` | `wss://api.pixellab.ai` | Base WebSocket URL. `ws://` only for a loopback address. |
| `PIXELLAB_DEFAULT_SIZE` | `64` | Side in pixels of an image by default, 256 at most. |
| `PIXELLAB_MAX_IMAGES` | `4` | Largest value accepted for `--n`. |
| `PIXELLAB_TIMEOUT` | `10m` | Time limit of one request, a Go duration. |
| `PIXELLAB_TURN_TIMEOUT` | `30m` | Time limit of a whole turn, a Go duration. |

## Session launch

The session a launch opens **learns** by default: what it distils is filed under
the project it is standing in and under its own agent root, so the window you
use all day feeds what the next session knows. `TERMINAL_LEARN=false` is how you
stop it: a session that records nothing.

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `TERMINAL_LEARN` | `true` | Whether the default session mounts a memory scope and an extractor at all. `false` restores a session that records nothing; the five settings below then have no effect. | Session launch (`core/scope`) |
| `TERMINAL_EXTRACTOR` | `default` | Registered curation extractor that distils the transcript. `default` takes the first one registered, by name. A name no plugin registered means nothing is ever recorded, and `herrscher serve` says so on stderr. | Session launch (`core/scope`) |
| `TERMINAL_CONSOLIDATE_EVERY` | `10` | Turns between consolidation passes. `0` leaves consolidation to the manual verb and the idle trigger. A one-shot run (`--print` or a seed) that completes and has an orchestrator consolidates at its end, unless the cadence already did on its single turn, which happens only at `1`. A run that fails or leaves its bridge unjoined does not. An unparseable or negative value falls back to the default rather than switching consolidation off. | Session launch (`core/scope`) |
| `TERMINAL_MEMORY_AGENT` | `tui` | Memory root for what the session learns *as itself*, beside the project root. Empty means no agent scope. | Session launch (`core/scope`) |
| `TERMINAL_PROJECT` | none (⇒ resolved from the directory) | Force the memory project instead of resolving one. Naming it also **pins** it: the session's first prompt will not revise it. The value is folded to a scope segment (`Mon Projet` ⇒ `mon-projet`) rather than refused, so a typed setting cannot be the reason a window opens on nothing. | Session launch (`core/scope`) |
| `TERMINAL_PROJECT_PIN` | `first-turn` | When the project is settled. `first-turn` takes the directory as a guess the first prompt may revise against the projects the vault already holds; `launch` takes the directory as final. | Session launch (`core/scope`) |

The directory's answer comes from `git rev-parse --git-common-dir`, so every
worktree of one repository lands in the same project rather than one project per
worktree. Outside a repository there is no project, only the agent root.

A memory root is not a location: `TERMINAL_PROJECT` names where what the session
learns is filed, and never moves where the session runs.

## Forge (GitHub)

The GitHub forge reads no environment variable for its token. The token of a
forge operation comes from the connection that covers the repository, see
[GitHub connection](github.md).

## Drives

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `HERRSCHER_RCLONE` | `rclone` | The rclone command the drives run, split on spaces, read by the herrscher-rclone-drive plugin. It always gets `--config` on `drives/rclone.conf`, and no `RCLONE_` variable reaches it. See [Drives](drives.md). | Host, `herrscher drive add` |

## Issue webhook

These variables turn on the GitHub webhook that opens sessions from issues as
soon as they are announced. Both are read when `herrscher serve` starts. The
setup is described in [Webhook deliveries](github.md#webhook-deliveries).

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `HERRSCHER_WEBHOOK_ADDR` | unset (the webhook is off) | The address the webhook listens on, as `host:port`, for example `127.0.0.1:8787`. Bind it to a loopback or private address and put a TLS reverse proxy in front, forwarding `/webhooks/github`. Without a value, `HERRSCHER_WEBHOOK_SECRET` is not read. | Host |
| `HERRSCHER_WEBHOOK_SECRET` | unset (required with the address) | The secret each GitHub delivery is signed with, at least 16 bytes. Set it to the same value in the webhook settings on GitHub. herrscher reads it once at startup and removes it from the environment passed to the processes it starts. On Linux herrscher declares itself not dumpable and sets its core size limit to zero early in startup, so a process of the same user that is not root cannot read its environment in `/proc` or attach to it with `ptrace`, and no core file holds the secrets. This zero core size limit is inherited by the processes herrscher starts, such as the agents, `git` and `gh`; root still can read everything, so the agents must be isolated from that user for real protection. Until that declaration runs, the initial environment stays readable by the same user. If the kernel refuses the declaration, herrscher prints a warning and starts anyway. An address without a secret, or a secret shorter than 16 bytes, stops the start with a clear message. | Host |

## Host: logging and env file

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `HERRSCHER_LOG` | `info` | Structured (`log/slog`) log level on stderr: `debug\|info\|warn\|error`. The bridge's `-v` flag forces `debug`. | Host + bridge |
| `HERRSCHER_LIMITS_TIMEOUT` | `10s` | Cap of one reading of an account's limits, counted from its start, as a Go duration between `1s` and `5m`. Read when the daemon starts, so a change takes a restart. A malformed or out of range value is reported in the daemon log and the default applies. | Host |
| `HERRSCHER_REVIEW_AUTHORS` | none (⇒ only the owner and the members of the repository) | Comma-separated logins whose review comments also reach the session agent, compared without regard to case. A bot is refused even when listed. Read when the daemon starts, so a change takes a restart. See [Review threads of a session](github.md#review-threads-of-a-session). | Host |
| `HERRSCHER_ENV_FILE` | `~/.config/herrscher/herrscher.env` when it exists, else none | Path of the settings file that `herrscher env get|set|unset` edit. `herrscher serve --env-file PATH` exports its resolved path here, so the daemon and each `bridge` subprocess (whose cwd is a session worktree) read the *same* file. A value you export is authoritative. The host still loads a project-root `./.env` best-effort for its own settings, but `env` commands never edit it. | Host |
| `NEUBLOX_GATEWAY_URL` | unset | URL of the Neublox gateway the host reaches for a gateway session. Set it together with `NEUBLOX_GATEWAY_TOKEN`: with only one of the two, a gateway session fails. | Host |
| `NEUBLOX_GATEWAY_TOKEN` | unset | Token the host presents to the Neublox gateway, paired with `NEUBLOX_GATEWAY_URL`. Its name contains `TOKEN`, so it is a secret: `herrscher env set` stores it in the vault and `herrscher env get` never prints its value. | Host |

## Turn telemetry (OpenTelemetry)

The `config.json` key `telemetry.enabled` takes priority over the environment:
`false` turns the export off even when an endpoint is set, and a missing key or `true`
leaves the decision to the variables below. Use the key when the daemon runs as a
service, since a service unit usually carries only `PATH`.

The key is read from the file the daemon was started with: `serve --config <path>`
when that flag is given, the default `config.json` otherwise. The telemetry and the
daemon read the same file.

```json
{
  "telemetry": {
    "enabled": false
  }
}
```

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | unset (export off) | The collector endpoint. Without one, the other telemetry variables enable nothing. | Host |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | unset | The traces endpoint, used exactly as written. Wins over `OTEL_EXPORTER_OTLP_ENDPOINT` when both are set. | Host |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` | `http/protobuf` or `grpc`. | Host |
| `OTEL_EXPORTER_OTLP_TRACES_PROTOCOL` | unset | The protocol for traces. Wins over `OTEL_EXPORTER_OTLP_PROTOCOL` when both are set. | Host |
| `OTEL_EXPORTER_OTLP_INSECURE` | unset | `true` makes a bare `host:port` `grpc` endpoint plaintext. | Host |
| `OTEL_EXPORTER_OTLP_TRACES_INSECURE` | unset | Same as `OTEL_EXPORTER_OTLP_INSECURE`, for traces. Wins over it when both are set. | Host |
| `OTEL_SERVICE_NAME` | `herrscher` | The service name. | Host |
| `OTEL_SDK_DISABLED` | unset | `true` turns the export off even when an endpoint is set. | Host |

The OpenTelemetry SDK reads the other `OTEL_EXPORTER_OTLP_*` variables (headers, timeouts)
and the `OTEL_BSP_*` variables (batching) itself; herrscher does not set them. The endpoint
rules, the span contents and the error types are described in the
[README](../README.md#turn-telemetry-opentelemetry).

## Set by the daemon, not by you

These are written into a `bridge` child's environment by the daemon that spawns it.
Setting them yourself changes nothing an operator wants changed. They are listed so an
unfamiliar name in a process environment can be identified.

| Variable | Meaning | Written by |
|----------|---------|------------|
| `HERRSCHER_CAPABILITIES` | The summary of the verbs the supervising daemon dispatches, one line per verb family. The bridge turns it into the `<capabilities>` block of every turn's prompt, so the agent knows it can reach the daemon as `herrscher <verb>` instead of reaching for a token of its own. Built after the registry, so it includes gateway-contributed verbs. | Host (`serve`) → bridge |
| `HERRSCHER_SESSION` | Which session a process spawned inside it belongs to. The [approval](approvals.md) hook is what needs it: a vendor CLI's own session id is the vendor's, and the daemon knows nothing about it. A hook that does not find this variable allows the tool call and says so on stderr. | Host (`serve`) → bridge |
| `HERRSCHER_COMMAND_SOCKET` | Where `herrscher <verb>` dials the daemon. Each session gets the path of its own command socket, on which the daemon applies the rights of that session. On a [host](remote.md) the socket is forwarded back over ssh. Empty in a shell, where the path follows from the instance id. When it is set and nothing answers there, a command that needs the memory is refused instead of opening one itself. | Host (`serve`) → local and remote bridges |

The gateway credentials travel the same way, and for a stricter reason: the daemon
**removes** them from its own environment at startup so no vendor CLI can read
them, then hands them back to the bridge (the same trusted binary) through its
environment rather than its argv, since `/proc/<pid>/cmdline` is world-readable.

ssh carries no environment, so a bridge on a host is started with `--env-stdin` and reads
that whole block on its standard input instead, credentials and capability summary alike,
plus `HERRSCHER_COMMAND_SOCKET`, `HERRSCHER_INSTANCE_ID` and a `TMPDIR` of `/tmp`. The
reason is the one above: argv would be world-readable over there too.

## Distributed transport (opt-in)

Distributed transport lets the memory run as a separate process over NATS
(discovery) + gRPC (port calls). In-process stays the default. See
[Memory on another machine](remote.md#memory-on-another-machine).

| Variable | Default | Meaning | Read by |
|----------|---------|---------|---------|
| `HERRSCHER_BACKEND` | none (⇒ the installed backend shown first in the usage panels, Claude when it is compiled in) | Agent backend vendor when a session doesn't set one via `--vendor`: `claude\|codex\|cursor\|grok\|antigravity`. Precedence: `session.Vendor` → `HERRSCHER_BACKEND` → the installed backend shown first in the usage panels. When that backend is compiled in, the host puts it first in the plugin registry at startup, so the default and every lookup that takes the first backend (the `llm` extractor and the smart-approval judge included) do not depend on the import paths of the compiled plugins. A stack without it falls back to the first backend Go initialises. | Host |
| `HERRSCHER_REMOTE` | none (⇒ all in-process) | `memory` runs the memory in a process of its own, the only plugin that can. The daemon refuses to start on any other value. The `memory` and `skill` commands run without a daemon read it too. See [Memory on another machine](remote.md#memory-on-another-machine). | Host |
| `HERRSCHER_MEMORY_INSTANCE` | none (⇒ the daemon starts its own plugin-host) | The `--instance` name of a plugin-host that runs elsewhere. It has no effect unless `HERRSCHER_REMOTE=memory`. The daemon starts no plugin-host and uses only the memory announced under that name. Without it, two memories announced at once are refused. See [Memory on another machine](remote.md#memory-on-another-machine). | Host |
| `HERRSCHER_NATS` | `nats://127.0.0.1:4222` | The NATS server URL (required in remote mode). | Host (transport) |
| `HERRSCHER_ANNOUNCE_KEY` | none | Shared secret of at least 32 random bytes that signs the announcements a plugin-host publishes. Every host and plugin-host must hold the same one, and a host with a remote memory refuses to start without a valid key. See [Memory on another machine](remote.md#memory-on-another-machine). | Host and plugin-host (transport) |
| `HERRSCHER_BIND` | `127.0.0.1:0` | The plugin-host bind, for multi-machine (take it off loopback). | Host (transport) |
| `HERRSCHER_TLS_CA` | none | The mTLS CA. All three `HERRSCHER_TLS_*` together or none, and a partial set fails closed. | Host (transport) |
| `HERRSCHER_TLS_CERT` | none | The mTLS certificate. | Host (transport) |
| `HERRSCHER_TLS_KEY` | none | The mTLS key. | Host (transport) |

With TLS unset the transport stays plaintext loopback, exactly as a single-host
deployment.

## Related files

The service sources its secrets from a separate `0600` file so they never live in
the unit:

- `~/.config/herrscher/herrscher.env`, the settings file the service sources
  (`DISCORD_USER_ID=`, `HERRSCHER_OWNER_ID=`). Secret variables are not written
  here: `herrscher env set DISCORD_BOT_TOKEN` stores them in the vault, see
  [Secrets](secrets.md).
- root `.env`, auto-loaded by the host; seeded from `.env.example` by
  `herrscher setup run`.
- `~/.config/herrscher/config.json`, the config template.
