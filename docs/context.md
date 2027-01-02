# Context tokens

Every turn sends the model more than the user's message. This guide says what
herrscher puts in that context, how to measure it, and which switches reduce it.

herrscher does not control the vendor CLI's own system prompt or its tool
schemas. It controls the blocks it writes into each turn, the MCP files it
writes into a session worktree, and the approval hook.

Status: the measurements are shipped. The reductions are shipped too, and each
one stays off until you set it for an agent or for the daemon.

## What goes into a turn

The bridge composes `Prompt.Context` for each turn from named blocks:

| Block | What it holds | How its size is known |
|-------|---------------|-----------------------|
| memory | Recalled memory for the message | Estimated from the text |
| skills | The skills menu and the expansions of the skills the message uses | Estimated from the text |
| delegation | The agents a lead can delegate to, with their worker roles | Estimated from the text |
| capabilities | The summary of the daemon's verbs, from `HERRSCHER_CAPABILITIES` | Estimated from the text |
| identity | The user identity block | Estimated from the text |
| turn | The conversation the gateway describes: place, speaker, whether it is shared, capabilities, recent messages, quoted message and playbook, with the end-of-turn rule. Absent when the gateway sends no turn context | Estimated from the text |
| self tools | The `herrscher` MCP server declaration | Its size in bytes, from `HERRSCHER_SELF_TOOLS_BYTES` |

One-shot claude turns go out once. Before herrscher-claude-backend v0.20.0, a
one-shot claude turn went out twice, as the last argument and on standard input.
v0.20.0 sends it once, on standard input. This is a fix, not a reduction, so it
has no switch. A command that reads only its arguments receives an empty turn, and
a command that exits with an error makes the turn fail with that error. The command
setting is described in [Environment](env.md).

The context goes after the conversation history, in front of the current user
message, in each backend that reads it: claude, codex, cursor, grok and
antigravity. pixellab reads none of it. No backend places it before the history. The
[placement table](observability.md#where-each-backend-places-the-context) lists
each backend.

Outside herrscher's control: the vendor CLI's system prompt, the vendor's own
tool schemas (except the MCP servers herrscher declares), and the vendor's own
history and compaction. herrscher sees the vendor's compaction only through
usage reports.

## Measuring

### `/context`

`/context` shows the session's window used against its size, one row per part,
a cache row, and the free room.

- Host parts (memory, skills and the host blocks) show a `~` before the number.
  That number is an estimate of about four bytes per token. It is not a vendor
  count. A host part with no tokens shows a bare `0`, without the `~`.
- The total comes from the backend's count of input tokens. The backend does not
  split it by part.
- `tool output` is the estimated tokens the tools of the last turn returned,
  with each tool's name. A mixed turn adds how many of its calls were not
  measured.
- `n/a` means nothing has been measured yet. Before the first turn, the parts
  the host writes itself (identity, capabilities, delegation, skills menu) show
  their estimate, composed from the blocks the next turn would send. The memory
  is not read until a turn needs it, so it reads `0` until the first turn. The
  parts the vendor writes, and tool output before any call, stay `n/a`.
- The figures `/context` shows for the host parts are an approximation: the
  sizes of the last turn the host sent, measured before the context delta, with
  the skills as they were loaded then. A busy session gives up the probe after
  about three seconds (`cli.host.fault.context_busy`) and keeps its figures,
  without interrupting its turn.
- The probe never calls `Context`, `ContextFor` or `memoryContext`: those flush
  the results queued for the next turn. It only reads the sizes the host kept
  from the last turn it sent, so a probe leaves the session as it was. A session
  restored from a seed records its turns the same way.
- The frames a turn has not yet read wait in a queue of 256. While the queue is
  full, the host stops reading the bridge until the turn takes a frame, so the
  bridge is held back: a probe whose answer cannot be read in time gives up as
  busy, like any busy session. One exception: while a probe, a history call or a
  compaction waits for its answer, the host keeps reading the bridge past 256,
  so that answer arrives. The frames beyond 256 stay in order, and the bound
  applies again as soon as no call waits. That exception has a hard ceiling of
  4096 queued frames. At the ceiling, a call ends at once, without waiting for
  its deadline, and the answer that comes later is dropped. Three cases:
  - A ceiling declared before the bridge takes the request refuses the call: it
    fails with "the turn queue filled up before the bridge answered". Nothing is
    sent, so the bridge never runs it, and no interrupt is sent. When the
    ceiling is already declared, the host checks it before anything is sent, and
    it refuses first even if the bridge is ready.
  - A ceiling declared after the request was handed to the bridge fails the call
    with "the turn queue filled up after the request was handed to the bridge,
    which may have applied it". The bridge may still apply it (a compaction or a
    prune), so the outcome is unknown: a compaction sends an interrupt, and the
    host cannot tell whether the bridge applied the request.
  - A probe only reads the context, so when it reaches the ceiling it fails with
    the first message even if its request was already handed over: nothing it
    does can change the session.
  One window remains. If the ceiling is declared at the very instant the bridge
  becomes ready to take the request, both are ready together and the host picks
  one of the two outcomes at random: a real tie, not a fixed rule.
  In every case the host applies the bound again, the turn reads its frames in
  order, and no frame is lost. A compaction that ends this way is reported as
  failed, and the turn goes on as after any other compaction failure.
- A compaction that gets no answer within 10 minutes stops waiting. The host
  returns a deadline error, the compaction is reported as failed with the
  message "the compaction did not finish in time" (in the `en` and `fr`
  catalogs), and the turn goes on as it does after any other compaction failure.
- Each call to the bridge (a probe, a history call or a compaction) is matched
  to its answers by the call id that the bridge echoes back. An answer whose
  call has already ended, such as a compaction that hit its deadline, is
  dropped, so a later call never takes it. The compaction frames carry that id,
  so the bridge must echo it: a bridge that does not echo it makes each
  compaction on it wait the full 10 minutes. Host and bridge must come
  from the same build.
- A session starts one bridge reader, on the context of its driver. A start
  after that reader has stopped is refused and logged, and the turn loop stops
  with it: the session does not read the bridge again. A call made after the
  reader has stopped fails at once with "the bridge reader of this session has
  stopped", not with a turn queue message.
- The cache row shows the share of the last prompt read from the prompt cache.

After a turn, `herrscher session history --json` gives each turn's sizes under
`injected`.

### `herrscher usage`

`herrscher usage` reads the usage ledger of the running daemon. The view is the
argument: `herrscher usage tokens`, for example.

| View | Shows |
|------|-------|
| `limits` | The quota windows of each account. The default. |
| `cost` | Spend by account, model and session, with each session's cache share. |
| `tokens` | Tokens in and out by model and session, with each session's injected tokens. |
| `compaction` | Each compaction stage and how it ended. |

For each session, `cacheRatio` is the cache read over the session's input. The
input here counts the plain input, the cache read and the cache write together.
Injected tokens per turn are `injection.tokens` divided by `injection.turns`.
The text views show the first eight sessions. `--json` gives every row under
`spend.sessionRows`. A turn with no measurement shows `n/a`.
See [Usage](observability.md#usage-from-the-ledger).

### Tool output tokens

The tokens of tool results are measured per turn and per tool, with the same
estimate of about four bytes per token. The size comes from the bytes the backend
gives for each finished call. A call whose size the backend did not give is counted
as unmeasured and adds no tokens. The `tokens` view of `herrscher usage` lists the
tools of the period, and `--json` gives every tool under `spend.toolOutputs`. A turn
that ran very many tools keeps only its heaviest ones in the ledger.
This is a measurement only: no switch changes it, and it changes no prompt.
See [Usage](observability.md#usage-from-the-ledger).

### MCP schema weight

`herrscher mcp weight --agent <name>` lists each MCP server of the agent's
`mcp.json`. Add `--role worker` to measure only what a worker keeps, and `--json`
for the raw report. The daemon must be running.

- Without `--deep`, no server process starts. Each server is only listed.
- With `--deep`, each stdio server is started and asked for its tool list. Only
  stdio servers are measured. HTTP and SSE servers are listed as not measured.
- Sizes are estimates at about four bytes per token.
- `--deep` runs the commands from `mcp.json` with the operator's permissions.
  Use it only on a configuration you trust.

See [MCP tool weight](observability.md#mcp-tool-weight-per-agent).

## Reductions

Each reduction has a switch and is off until you set it. None of them hides an
error. Where output is condensed, the full output stays on disk.

### 1. Resend a block only when it changed

The bridge keeps a digest of each block per session. When the backend keeps its
history, a block that has not changed since it was last sent is left out of the
prompt. The backend still has it in memory, and `/context` still counts it at
its full size.

**Switch and default.** Off. Three settings, the first one present wins:

1. `<home>/context-delta` in the agent's home, holding `on` or `off`. `1`,
   `true`, `yes`, `0`, `false` and `no` also work. An empty or absent file
   leaves the next setting in force. Any other value: the session reads it as off and logs a warning that names the file and the value.
2. `HERRSCHER_CONTEXT_DELTA` in the daemon's environment, with the same values.
   Any other value: the daemon reads it as off, warns once at start naming the variable and the value, and `herrscher health` lists it.
3. `contextDelta.enabled` in `~/.config/herrscher/config.json`:

```jsonc
"contextDelta": { "enabled": true }
```

A value there that is not `true` or `false` is read as off: the daemon starts and
warns once, naming the key and the value.

The agent's file applies to every session of that agent. The bridge reads it when a
session starts, so restart a session to apply a change.

**Cost and risk.**

- It takes effect only once the backend has reported input tokens in the session.
  A backend that reports none gets the full context every turn.
- The full context is sent again after a session change, a resume token change,
  a backend notice, a backend reset of its attempt during the turn, a failed turn,
  a compaction or prune herrscher signalled, a slash command, or an input that
  falls below three quarters of the previous one.
- A vendor compaction that herrscher does not see can remove a block from the
  prompt for one turn. A subagent's usage can cause one extra resend, or hide a
  real fall. Read [before you turn it on](observability.md#before-you-turn-it-on)
  and [subagent usage](observability.md#subagent-usage) first.

Details: [Context resend on change](observability.md#context-resend-on-change).

### 2. Condense Bash output with rtk

For a read-only Bash command with a known filter, herrscher runs the command
once, keeps its full output on disk, and returns the output that
[rtk](https://github.com/rtk-ai/rtk) filters from it. The file path comes with
the output. The commands covered are `rg`, `grep`, `find`, `git status`,
`git log` and `git diff`. The other commands run as written.

**Switch and default.** Off. Write `on` into `<home>/rtk` in the agent's home. Case does not matter, and
surrounding spaces are ignored. Any other content, or no file, keeps it off. There is no daemon variable, no
config key and no per-session setting. The approval hook is written when a
session is provisioned, so set the file before the session starts.

Requirements: rtk must be on the `PATH` when the hook runs. Without it, output
is not condensed.

**Cost and risk.**

- Commands with a refused flag run as written, so their output is not condensed.
- A `Bash(...)` `ask` or `deny` rule in the Claude settings stops the rewrite.
  So does one of your own Claude hooks that already runs rtk.
- Condensed output can drop lines the model wanted. The full output stays in
  `<state dir>/condensed/<session>/`, the last 50 per session, and the marker
  names its path.
- A command that exits with a non-zero code is shown as written, without the filter.
  Its exit code is kept. Up to 8 MiB of output, so a failing command's
  output is shown in full up to that size; above 8 MiB it is shown as written with
  the skipped line, the same as any output that large.
- The filter does run on a command that exits with zero, even when it writes errors
  to stderr. The exit code is the failure contract. A tool that prints progress or
  warnings to stderr and exits zero is condensed like any other output, and its full
  output stays in the file the marker names.
- rtk runs under a 2-second timeout and an output cap of 1 MiB. Above 8 MiB of
  output, rtk is not run and the output is shown as written.

Details: [Condensed tool output](observability.md#condensed-tool-output-through-rtk).
For Grok Build, see [approvals](approvals.md).

### 3. MCP profiles per role

A worker session keeps only the MCP servers that its profile names. A top-level
session keeps every server.

**Switch and default.** No file, no change. Write `<home>/mcp-profiles.json` to
enable it. There is no daemon variable, no config key and no per-session
setting.

```json
{
  "worker": ["docs", "github"]
}
```

- Only `worker` is accepted. It is the only role that provisioning assigns, and
  it goes to every session that a lead spawns.
- A role missing from the file keeps every server.
- A server name that `mcp.json` does not declare stops the session's provisioning,
  with an error.
- The filtered `.mcp.json` and the Codex config are written with mode `0600`.
- A session whose profile leaves servers out gets a note in its instructions
  (`.claude/CLAUDE.md` and `AGENTS.md`). The note is translated into the operator's
  language (`cli.mcp.dropped`, English and French), names the role and the dropped
  servers, and says how the operator loads them again: add the names to the role's
  list in `mcp-profiles.json`, or remove the role's entry, then start a new session.
  A session that keeps every server gets no note. The note keeps the language the
  session was created in, fixed in the files at creation. A later `/set lang` changes
  the memory notice only for a session created without `lang=`; a session created with
  `lang=` keeps that language for both, and only `/session lang` changes its memory
  notice, never its note. The note is written by the
  materialization of the session's agent, so it reaches the files of a session on
  another host only through the same agent value.

**Cost and risk.** A worker that needs a dropped server loses its tools. Check
the result with `herrscher mcp weight --agent <name> --role worker` before you
rely on it.

Details: [Role profiles](observability.md#role-profiles).

### 4. Small models for worker roles

A lead can run a worker for mechanical work on a cheaper model.

**Switch and default.** No file, no change. Write `<home>/worker-models` in the
agent's home, one `role=model` per line:

```
research=claude-haiku-5-5
```

The lead then delegates with
`herrscher session delegate --agent <agent> --task "<mission>" --role <role>`.
The worker starts with the role's model as `--model`, on the agent's backend, or
on the lead's backend if the agent has none. It does not inherit the lead's
command.

**Cost and risk.**

- A model of another vendor than the backend is refused before any session is created.
- A role that is not declared is refused the same way.
- A malformed line is refused with the agent's name and the line number.
  Delegation to any role of that agent is refused until the line is fixed.
- `herrscher session fanout --agent <agent> --role <role>` runs each of its
  tasks on the role's model, and the same refusals apply to the whole request,
  before the first session is created.
- `herrscher session route --task "<mission>" --role <role>` picks, among the
  agents that declare the role with a readable `worker-models` file, the best
  match for the mission. When none matches, nothing is created. Without
  `--role`, route ignores roles and is unchanged.
- A role named twice with different values
  (`--agent agent/research --role audit`) is refused, and a model without a role
  is refused too.

Details: [Worker roles on a small model](sessions.md#worker-roles-on-a-small-model).

### 5. A stable prefix for the cache

The bridge puts the blocks that rarely change first: delegation, capabilities and
identity, then skills and memory. A backend that caches a prefix of its input then
reuses those bytes from one turn to the next, even when memory has changed. The order
is described in [Context placement](context-placement.md#the-stable-prefix).

**Switch and default.** Off. Three settings, the first one present wins:

1. `<home>/stable-prefix` in the agent home, holding `on` or `off`, with the same
   spellings as `context-delta`. An absent or empty file leaves the next setting in
   force. Any other value: the session reads it as off and logs a warning that names the file and the value.
2. `HERRSCHER_STABLE_PREFIX` in the daemon's environment, with the same spellings.
   Unset or empty leaves the next setting in force. Any other value: the daemon reads it as off, warns once at start naming the variable and the value, and `herrscher health` lists it.
3. `stablePrefix.enabled` in `~/.config/herrscher/config.json`:

```jsonc
"stablePrefix": { "enabled": true }
```

A value there that is not `true` or `false` is read as off, with a warning at start.

A `config.json` that cannot be parsed stops a bridge session from starting, switches
included, as it does on master. The switch does not change that: the bridge reads the
configuration before it reads the switches.

`herrscher agent show <name>` prints the value of the `context-delta` and
`stable-prefix` files, each as `on`, `off` or `inherit`, or as `invalid`, with the
value received, for a file the session reads as off. It shows which setting a session
will use.

**Cost and risk.**

- The delegation block lists the live roster on every turn. Adding or removing an
  agent, or changing its worker roles, changes the first block of the prefix, so the
  next turn sends it again. Memory changes never do.
- The benefit depends on the backend and is not measured here: no live cache
  measurement is recorded yet.
- It works with the resend switch above. With both on, the prefix keeps the stable
  blocks in place and the resend leaves out a block that has not changed, so only
  the changed memory is sent again.

### 6. A token budget for the skills

The skills menu and the bodies of the active skills can be capped, per agent.

**Switch and default.** Off. Write `<home>/skills-budget` in the agent's home,
a JSON object with `menuTokens` and `expansionTokens`:

```json
{
  "menuTokens": 600,
  "expansionTokens": 4000
}
```

The file is read on every turn, so an edit applies from the next turn. No file
means no budget, and so does an agent without a directory.

**Cost and risk.**

- A menu that does not fit the cap lists fewer skills, and the notice names the
  directories that hold the others. An active skill always stays listed.
- A body that does not fit is cut at a whole line, with a line that gives the path to read
  it in full. When its first line does not fit, only the line that gives the path remains,
  after the opening tag and a blank line.
- With a menu budget, the menu depends on the message, so the skills block can change
  every turn. With the stable prefix on, the skills block sits after the stable blocks, so the
  prefix holds. By default it comes before them.
- A `menuTokens` below the menu's fixed cost is refused for the turn, and so is
  a broken file, or a broken agents or agent directory. The reply names the agent, never the path.

Details: [Budgets](skills.md#budgets).

### 7. A token budget for the memory recall

The memory block of each turn can be capped, per agent.

**Switch and default.** Off. Write `<home>/memory-budget` in the agent's home,
a JSON object with `recallTokens`:

```json
{
  "recallTokens": 800
}
```

The file is read on every turn, so an edit applies from the next turn. No file,
or a `recallTokens` of zero, means no budget, and so does an agent without a directory.

**What it does.**

- An orchestrator that implements the optional contracts interface `MessageContext`
  is asked, when a cap is set, on each turn, for the memory that bears on the message
  being answered, within the cap: the host calls `ContextFor` with the message and the cap.
  The orchestrator bundled with herrscher (v0.7.0) implements it.
- The block that `ContextFor` returns passes byte for byte when it fits the cap. The host
  still checks its size, so a block over the cap is cut as described below.
- An orchestrator that does not implement it keeps its fixed digest, and the host
  cuts that digest to the cap at a line boundary. A line is never cut in the middle:
  when the first line does not fit, nothing of the digest is kept, and the block is the notice alone.
- A recall cut to the cap ends with a notice that says so, written in the agent's
  language, so the model knows the memory is partial. The notice counts in the cap.
  When no whole line of the recall fits beside it, the block is the notice alone. A framed
  recall keeps its opening and closing tags around the notice only when they fit within the
  cap too, and otherwise the block is the notice alone. So the block never exceeds a cap at
  or above the floor below. A recall that fits gets no notice, and passes byte for byte.
- A cap that is not zero and is below the floor is refused for the turn, and the refusal
  names the agent, the `memory-budget` file and the floor. The floor is the smallest cap
  that the cut notice fits in, in every catalog language: the largest token count of the
  notice rendered at that cap, over `i18n.Languages()`, computed from the catalog and not
  a constant. It is 76 today, set by the French notice. The check runs in `core/bridge`
  (`Budgets.recallReader`), not in `core/internal/agent`, because the notice text lives in the
  bridge catalog and `core/internal/agent` cannot import `core/bridge`. The refusal goes
  through the catalog keys `memory.budget.floor` (en and fr).
- A recall framed by the orchestrator, whose first line is the opening tag and whose last
  line is the matching closing tag, such as `<memory>` and `</memory>`, keeps both tags.
  The notice goes inside the frame, just before the closing tag. A digest that only ends
  with a closing tag, such as `</details>`, is not a frame: it gets no tag added.
- A `MessageContext` recall that comes back empty injects nothing and gets no notice.
  The host cannot tell an empty recall from a cut one without asking again, and asking
  `Context` would drain the pending recall, so it logs the empty answer at info level
  instead. A cut recall is logged at warn level.
- The pending results of a `<recall>` are delivered once: `ContextFor`, like `Context`,
  drains them while it builds the block, before the backend runs. A turn that fails after
  that loses them, and the model has to ask `<recall>` again.
- The memory block that `/context` and `herrscher usage` report is the block after the cap.
- The notice names a two-step route to the rest of the memory. First
  `herrscher memory search --text <query>` prints up to 10 hits by default, one per line,
  as the key, the kind (`genre`) and the title, tab-separated, with no body (`--limit`
  raises the count). Then `herrscher memory locate --key <key> --json`
  returns a `File` URL, and the file it names holds the node's body. The route works
  with the default memory, the Obsidian vault, which implements the optional `Locator`
  capability (`locate.go` in `herrscher-obsidian-memory`) and is the only memory
  plugin in `plugins.go`. A memory without `Locator` would get an error from `locate`,
  and the notice would not hold for it. The end-to-end test is
  `TestMemoryCutRouteReachesTheCutBodyThroughTheDefaultStore` (`core/host/memory_route_test.go`).
  `--text` and `--key` are the parameters the verbs declare, not positional arguments.
- `locate --json` returns a valid `file://` URL on Windows too. The route test has no skip,
  and the `windows-lock` job of CI runs it as a targeted step on `windows-latest`,
  which is the proof for Windows.

**Host setting, for every agent.** `herrscher memory recall` (operator only) sets `items`, the
most memories a turn recalls, and `budgetTokens`, a cap on the memory block, in
`memory-recall-settings.json` beside the state file. Each field is optional and the file is read
on every turn. Per turn, the agent's `memory-budget` cap wins when it is set, and otherwise the
host's `budgetTokens` gives the cap; `items` always comes from the host. When either is set and
the orchestrator implements `memory.LimitedContext`, the host calls `ContextForWithin` with both
limits. Without it, a cap follows the path above, and `items` alone keeps the fixed digest and
logs a warning, since the host cannot limit the count. When nothing is set, the turn is as before.
A session with no agent gets the host setting too. An unreadable or invalid settings file refuses
the turn, as an unreadable agent budget does.

**Cost and risk.**

- The cut notice is 68 tokens in English and 76 in French, so the floor is 76. A cap below
  the floor is refused, as described above. Keep the cap above the size of the notice and of
  the digest you need: the tests use 120, which leaves room for a recall beside the notice.
- With the stable prefix on, the memory block sits last, after the stable blocks, so
  the prefix holds. Without it, the memory block comes first, as it does by default.
- A targeted recall changes the memory block on every turn, so it is sent again on each turn.
- A malformed file, a broken agent directory, or any other read failure, is refused for the
  turn. The reply names the agent, never the path, as for the skills budget.

### Other switches that touch the context

They are listed here because they change the same blocks.

- `skills.enabled` set to `false` in `config.json` turns off the skills injection.
  It is read on every turn. See [Skills](skills.md#config).
- `HERRSCHER_SELF_TOOLS` set to `off` stops declaring the `herrscher` MCP server
  in session worktrees, which removes the self tools block. See [Environment variables](env.md).
- `HERRSCHER_CONTEXT_LIMIT` and `contextLimits` set the window size. It drives
  the percentages of `/context` and the threshold at which herrscher compacts,
  so a compaction changes what later turns send. See
  [Usage](observability.md#usage-from-the-ledger) for the compaction view.

## Audit: switches and full output

Checked against the code, for each reduction of this page. "Default" is the state
with no file, no variable and no config key. Each test named here is in the
repository and fails when the behaviour it names is removed.

| Reduction | Switch | Default | Where the full output stays | Test that proves it |
|---|---|---|---|---|
| 1. Resend a block only when it changed | `<home>/context-delta`, `HERRSCHER_CONTEXT_DELTA`, `contextDelta.enabled` | off | not applicable: no output is reduced, the backend keeps its history | `TestAgentContextDeltaInheritsTheDaemonDefaultWhenAbsentOrEmpty` (file absent or empty, variable empty: off), `TestContextDeltaIsOffWithoutFileVariableOrKey` (no variable, no key: off), `TestContextDeltaSettingTakesTheConfigurationOnlyWhenEnvIsEmpty` (`core/agentlaunch/context_delta_test.go`, `core/agentlaunch/daemon_switches_test.go`) |
| 2. Condense Bash output with rtk | `<home>/rtk` (`on`) | off | `<state dir>/condensed/<session>/out-*.raw`, named by the marker. A command that exits non-zero is shown as written | `TestAnAgentCondensesItsOutputOnlyWhenItsFileSaysOn`, `TestRunKeepsTheRawOutputByteForByte`, `TestRunShowsAFailedCommandAsWrittenNotThroughTheFilter` |
| 3. MCP profiles per role | `<home>/mcp-profiles.json` | off: no file keeps every server | not an output reduction. A dropped server is named to the model: its instructions (`.claude/CLAUDE.md`, `AGENTS.md`) get a translated note with the servers and the restore route (`dropNotice`, `core/internal/agent/provision/desk.go`). The drop is also logged (`mcp profile applied`, `core/internal/agent/provision/create.go`), shown in the session banner, and listed by `herrscher mcp weight --role worker` | `TestSelectMCPWithoutProfileKeepsEveryServer`, `TestMaterializeAppliesTheRoleProfileToTheWorkspace`, `TestProvisionWorkerNamesTheDroppedServerToTheModelInEachLanguage` (the note, en and fr), `TestProvisionWithoutDroppedServerWritesNoMCPNotice` (no note when nothing is dropped). What the vendor CLI prints when the model calls a dropped tool is not run here |
| 4. Small models for worker roles | `<home>/worker-models` | off: no file, no role | not an output reduction; a malformed line refuses delegation to the agent's roles and names the line | `TestWorkerModelsAbsentYieldsNoRoles`, `TestWorkerModelsRefusesEachMalformedLineWithItsLine` |
| 5. A stable prefix for the cache | `<home>/stable-prefix`, `HERRSCHER_STABLE_PREFIX`, `stablePrefix.enabled` | off | not applicable: it reorders blocks and drops none | `TestStablePrefixIsOffWhenNotConfiguredOn` (config), `TestStablePrefixIsOffWithoutFileVariableOrKey` (host: no file, no variable, no key), `TestReadAgentWithoutSwitchFilesInheritsBoth` |
| 6. A token budget for the skills | `<home>/skills-budget` | off: no file, no budget | a cut body names its file to read in full; a cut menu names the directories that hold the other skills | `TestSkillsBudgetAbsentFileMeansOff`, `TestSkillExpansionCutIsLocalized`, `TestSkillMenuNoticeIsLocalized` (`core/bridge/skills_budget_test.go`) |
| 7. A token budget for the memory recall | `<home>/memory-budget` | off: no file, no budget | the cut notice names `herrscher memory search --text <query>` (up to 10 hits, each a key, kind and title, no body), then `herrscher memory locate --key <key> --json`, whose `File` holds the body | `TestMemoryBudgetAbsentFileMeansOff`, `TestMemoryContextCapsAnOverlongRecallOfTheMessage` (the cut), `TestMemoryContextCutNoticeNamesTheRouteToTheRestInEachLanguage` (the text, en and fr), `TestMemoryCutRouteReachesTheCutBodyThroughTheDefaultStore` (the route, end to end), `TestMemoryBudgetBelowTheNoticeFloorIsRefused` and `TestMemoryBudgetAtTheNoticeFloorFitsTheBlock` (the floor), `TestMemoryNoticeFloorIsTheLongestNoticeOfTheCatalog` (the floor is computed), `TestMemoryBudgetReaderDoesNotRecomputeTheFloorPerTurn` (the floor is computed once per reader), `TestFramedRecallWhoseFirstLineOverflowsKeepsItsEnvelope` (the envelope is kept when the body is cut away) |

Gaps found and fixed:

- rtk filtered the output of a failing command too. A filter that shortens an
  error message hides the failure from the model. A command that exits non-zero
  is printed as written, and its full output stays on disk.
  Test: `TestRunShowsAFailedCommandAsWrittenNotThroughTheFilter`.
- The memory cut notice named no route to the rest. It now names the two-step route
  `herrscher memory search --text <query>` then `herrscher memory locate --key <key> --json`,
  in English and French. Tests: `TestMemoryContextCutNoticeNamesTheRouteToTheRestInEachLanguage`
  (the text), `TestMemoryCutRouteReachesTheCutBodyThroughTheDefaultStore` (the route, end to end,
  resolved through `buildFirstMemory`).
- A cap smaller than the cut notice gave a block larger than the cap, and the notice
  announced a cap the block did not keep. Such a cap is now refused at read time, with the
  floor of 76 tokens computed from the catalog. Tests: `TestMemoryBudgetBelowTheNoticeFloorIsRefused`,
  `TestMemoryBudgetAtTheNoticeFloorFitsTheBlock`, `TestMemoryContextNoticeStaysWithinTheCap`
  (en and fr, at 100 and at the floor).
- The memory floor was recomputed on every turn, about 89 ms each time, because each
  render loaded the catalog again. The reader now computes it once, from one catalog
  instance, when it is built. Test: `TestMemoryBudgetReaderDoesNotRecomputeTheFloorPerTurn`.
- A framed recall whose first body line was larger than the cap lost its `<memory>` and
  `</memory>` envelope. The envelope is now kept when it fits with the notice.
  Test: `TestFramedRecallWhoseFirstLineOverflowsKeepsItsEnvelope` (en and fr). Mutant
  (`return framed` replaced by `return notice`): test red, file restored.
- Reduction 3 did not name a dropped server to the model. The instructions now carry the
  translated note described in section 3. Tests: `TestProvisionWorkerNamesTheDroppedServerToTheModelInEachLanguage`,
  `TestProvisionWithoutDroppedServerWritesNoMCPNotice`.
- The default-off claim of the stable prefix and context delta rested on the config
  test alone. Host tests now cover the absent file, the empty variable and the absent
  key together. Tests: `TestStablePrefixIsOffWithoutFileVariableOrKey`,
  `TestContextDeltaIsOffWithoutFileVariableOrKey`.

Known limits, kept on purpose:

- rtk filters a command that exits with zero even when it writes to stderr. The exit
  code is the failure contract, and many tools write progress to stderr. The full
  output stays on disk and the marker names it.

Open, not changed here: none of the seven reductions. The switches outside this
epic are listed under other switches.

Out of scope for #209: the switches `HERRSCHER_SELF_TOOLS` and `skills.enabled` are
listed in [Other switches](#other-switches-that-touch-the-context) and not audited here.

## Measured and not shipped

**Deferred tool search.** The claude CLI 2.1.330 already turns deferred tool
search on by default. One turn with 250 MCP tools measured:

- `ENABLE_TOOL_SEARCH` unset, `auto` or `true`: 0.142 USD, about 17k cache-write tokens.
- `ENABLE_TOOL_SEARCH=false`: 3.44 USD.

Three PRs were closed without merge, and each closing comment gives this
measurement as the reason: herrscher#363, herrscher-contracts#79 and
herrscher-claude-backend#43. Herrscher does not set `ENABLE_TOOL_SEARCH`. The
closing comments conclude that a switch which sets `auto` would change nothing.

## Epic end criteria

From [#209](https://github.com/Herrscherd/herrscher/issues/209):

- `/context` shows no `n/a` for the parts the host writes itself, before the
  first turn too.
- A before and after table on a fixed task set: input tokens per turn, cache
  rate, cost per task, and the same success rate. Recorded below, for one run.
- Each reduction can be turned off, and none hides an error.

### Measurement of 2026-12-02

Produced by `tools/contextab` (run `20261202130850`). The table comes from one
run on three fixed tasks, each of three turns, in a throwaway git repository.
Each task is checked by its expected file contents once the session ends. The
tokens per turn come from the session history (`herrscher session history
--json`), not from the usage report: the report gives the cost, from the ledger,
and nothing else here.

| Field | Value |
|---|---|
| herrscher | 0.118.1-0.20261202124949-2dcfe3bde233 |
| claude CLI | 2.1.330 |
| model | claude-haiku-5-5 |
| tasks | notes, scores, words (3 turns each) |
| spend | 0.1321 USD in the ledger, against a ceiling of 5 USD |

Modes: `off` turns off context-delta, stable-prefix and rtk. `on` turns them on
and adds skills-budget. That is four of the six reductions on this page: 1, 2, 5
and 6. The MCP profiles (3) and the small worker models (4) are not set in
either mode, and single-agent tasks do not exercise them, so the table does not
measure them.

| mode | tasks ok | turns | input tokens per turn | cache rate | cost per task (USD) | total (USD) |
|---|---|---|---|---|---|---|
| off | 3/3 | 9 | 110856 | 91.8% | 0.0228 | 0.0684 |
| on | 3/3 | 9 | 97637 | 91.5% | 0.0213 | 0.0638 |

Input tokens per turn fall by 11.9% and cost per task by 6.7%, with the same
success rate. Three tasks and one run do not establish a significant difference,
and the cost is the ledger's estimate, not the subscription price. The cache
rate is flat, and the fixed prompt dominates each turn.

The tasks did not use the same tools in the two modes, so part of the drop may
come from the tool choice and not from the reductions. rtk only condenses Bash
output, so it acts only on the Bash calls of a task. The counts come from the
tool calls in the session transcripts:

- notes: off used Write 3 times and Read once; on used Bash 3 times.
- scores: both modes used Write 2 times, Edit once and Read once.
- words: off used Bash once, Write twice and Read once; on used Bash 3 times.

Limits of the run:

- The spend ceiling is checked before each turn and after each task. A turn that
  starts below the ceiling can still pass it, by its own cost.
- A turn that the backend bills at zero never shows a cost. The wait for it ends
  after ten minutes with an error, and no table is written. The spend so far
  stays in the ledger.
- The campaign does not remove what it creates: the agents `ctxab<run>off` and
  `ctxab<run>on`, their sessions `ctxab-<run>-<mode>-<task>`, and the
  repositories under the root directory stay in the daemon state. Remove them by
  hand.
- The tool's messages follow the language of the environment: the first of
  `LC_ALL`, `LC_MESSAGES` and `LANG` that is set and not empty decides. A value
  that names French gives French and any other value gives English, so
  `LC_ALL=C` gives English even when `LANG` names French, `LC_ALL=""` is
  skipped, and no variable set gives English. The table in this page is the
  English rendering. The prompts sent to the model stay in English: they are
  part of the measured task.

Earlier runs: `20261202125223` and `20261202125504` are not in the table. Both
scored 0 of 3 tasks, because the tool had bugs (a wrong session directory, and a
last turn read before it was billed), fixed before this run. They cost 0.1137
and 0.1272 USD. With this run, the three campaigns spent about 0.37 USD in all,
against the same 5 USD ceiling.

## Messages of the measurement tools

`tools/contextab` and `tools/membench` show every sentence through their own
message catalog: the keys are declared in `keys_contextab.go` and `keys_membench.go`, and each key has an English
and a French text in `locales/en.json` and `locales/fr.json`. Both directories
are in the presentation scope of `tools/i18ncheck` (run by `scripts/check.sh`),
so a sentence typed directly in their Go code fails the check.

The checker accepts a sentence without a catalog key only through a typed
exemption in `tools/i18ncheck/exempt.go`. An exemption names a reason, a file
and an exact text, and it binds to the shape of the code that writes the text:

- `programmerError`: a sentinel or an `errors.New`/`fmt.Errorf` call in
  `core/cli/registry.go`, for a mistake in the program itself.
- `technicalWrap`: a `fmt.Errorf` call whose text ends with `%w`, wrapping an
  error from the standard library in image-decoding code.
- `keyedSentinel`: a name paired with a catalogue key in a two-element
  literal, so the value is a key and not a sentence.
- `internalSentinel`: only a package-level `var` initialised with
  `errors.New` or `fmt.Errorf` that the program consumes internally or never
  prints to a person, such as `errMalformedStat` in `alive_unix.go`, which is
  returned to an internal caller only. A sentinel printed to a
  person (a `Print*`, `Fprint*`, `Write` or `io.WriteString` call, or an
  assignment to a shown field) is reported even when its declaration is
  exempt, and so is the same text returned from a function.
- `wireValue`: only the right-hand side of an assignment to the field `Status`,
  such as `rep.Status = statusPartial`, which is a word of the JSON report and
  not a sentence. The field names are a closed list (`statusFields` in
  `sinks.go`, frozen by a test), so `rep.bannerstatus = ...` is reported. The
  same word written to a stream is reported too.
- `modelContext`: a text that `core/internal/session/lifecycle/handoff.go` builds in a
  `strings.Builder` local declared with `var text strings.Builder`, by
  `text.WriteString` or `fmt.Fprintf(&text, ...)`. That builder is the only
  place that produces the shape this reason admits, so the same text written to
  `os.Stderr` or to any other writer is still reported.

Every writer is a display sink: `fmt.Fprint`, `fmt.Fprintln`, `fmt.Fprintf`,
`io.WriteString` and the `Write`, `WriteString`, `WriteByte` and `WriteRune`
methods are checked, whatever the writer is (a standard stream, a buffer or a
parameter of type `io.Writer`). The builtins `print` and `println` check all
their arguments, as does the builtin `panic`. `fmt.Printf` and `log.Printf`
check every argument, the format included, and `fmt.Fprintf` checks every
argument after its writer, the format included. A sentence written to any of
them must come from the catalog or from a reason that admits it.

A new sentence in an exempted file is still reported unless it has the shape
its reason admits. The lists are frozen by tests in `sinks_test.go`, so adding
an exemption is an explicit change to those tests.

The two catalogues keep their load errors out of the locale text. `loadCatalogue`
wraps a read or parse failure as `fmt.Errorf("%w: %w", errLocales, err)`, where
`errLocales` is a package sentinel with a fixed text (`membench locales`,
`contextab locales`), so the text is an `internalSentinel` and is never shown
as a sentence. Parameter mismatches are `fmt.Errorf("%q: %w", key,
errParamsMismatch)`, with no prose of their own.

When a catalogue is broken, `failureText` returns the generic `msgErrSystem`
key. Both tools do this, and the tests in `tools/membench/catalog_test.go` and
`tools/contextab/contextab_test.go` pin it. `contextab` prints the
translated `msgErrSystem` before any raw cause that the catalogue chain does
not classify, so an untranslated system error is always introduced by a
translated prefix. `membench` replaces such an error with the generic key alone
and does not print its raw cause.

A parameter mismatch is a typed error. `paramsError` (in both `catalog.go`
files) carries the key, the declared parameter names and the given ones, and it
is wrapped with `fmt.Errorf("%w: %w", errParamsMismatch, detail)`, so
`errors.As` recovers the names and the sentinel is still matched with
`errors.Is`. A key whose translation fails with no cause falls back to
`msgErrSystem`, so the failure text is never empty.

Known limits: `tools/i18ncheck` reads each file as written. It does not know
types, and it does not follow values. It follows a literal written directly as
an argument of a sink, and a local variable or a package constant whose value
is that literal (`msg := "..."` then `fmt.Println(msg)`, or a `strings.Builder`
local whose `String()` reaches a sink). It does not follow:

- values through a `range` loop, an index, a map lookup, a struct field, a
  conversion such as `string(msg)`, or a function's return value. A loop such as
  `for _, msg := range []string{"..."} { fmt.Println(msg) }`, `fmt.Println(names[0])`
  or `fmt.Println(m["key"])` passes the checker unnoticed, so a sentence that
  reaches a display through one of these paths must be reviewed by hand;
- a sentence returned by a function and displayed by its caller, such as a
  helper `show(w io.Writer, msg string)` called with a literal that it writes.
  The `core/host` helpers that held such sentences (`orAbsent`, `yesNo` and the
  empty `whoami` report) now read the catalogue through `clitext` keys
  (`cli.host.value.*`, `cli.whoami.empty`, `cli.whoami.set_hint`), in English
  and French;
- a function value that displays text when it is called, such as
  `write := fmt.Fprintln` followed by `write(stderr, "...")`, or a method value
  such as `emit := stderr.Write`;
- the `.Error()` of a sentinel passed to a display call, such as
  `fmt.Println(sentinel.Error())`. A sentinel named directly as an argument is
  reported (see `printedSentinel`).

A literal is reported once, even when it reaches several sinks, so
`fmt.Println(fmt.Errorf("The run failed: %w", err))` gives one finding. The
`log` package functions `Print*`, `Fatal*`, `Panic*` and `Output` are sinks. The
methods `Print*`, `Fatal*` and `Panic*` are sinks on any receiver. The method
`Output` is a sink only on a receiver the checker can see is a logger: a
parameter or a variable declared as `*log.Logger` or as `log.Logger`, a variable
assigned from `log.New(...)` or `log.Default()`, a package-level variable of
those kinds, or a direct `log.Default().Output(...)` or `log.New(...).Output(...)`.
The names are followed by the scope that declares them: a block, a case or
communication clause, a `for`, `if` or `switch` statement, a function, or a
function literal. A name declared in a scope as any other value hides a logger
of the same name in that scope and in the scopes it encloses, everywhere in that
scope: a use placed before the declaration does not see the logger either. A
parameter hides it the same way. A declaration with `:=`, `var` or a parameter
fixes the kind of the name; `=` declares nothing, so a logger reassigned with `=`
stays a logger, and a `range` loop with `=` declares nothing either. A value
assigned with `=` to a name that no enclosing scope declares is seen from the
whole top-level declaration, wherever the assignment is made and wherever the sink
is, so a package variable set inside an `if` or a closure is reported by a `panic`
of that declaration. A package variable keeps its initial value: a sink reports
that value together with every value assigned to it. `redact.Output(...)` and a method `Output(string)` on a user type are
not sinks.

Not followed as loggers: a struct field declared as `*log.Logger`, a logger
reached through another value (`s.logger.Output(...)`), a logger returned by a
function (`lg := newLogger()`), and a logger built as a literal
(`&log.Logger{}`). A literal passed to any of them is not reported.

The builtin `panic` is a sink too, on all its arguments: its message is written
to stderr when the program crashes. `panic("...")`, `panic(fmt.Sprintf(...))` and
`panic(err)` with `err := errors.New("...")` in the same scope or an enclosing one
are reported. A parameter and the receiver have no value of their own: a sink that
prints one uses the value of a package constant or variable of the same name, when
that one is declared with a value, and reports nothing otherwise. A parameter
assigned with `=` reports its assigned values together with that constant or
variable. A named result starts from its zero value, which is not a text to report:
it has no package fallback, so a sink that prints it reports only the values
assigned to it, and nothing when none is assigned. The parameters, the receiver, the
named results and the top level of the body share one scope, so a `:=` there that
names one of them assigns it instead of hiding it; a `:=` in a nested block hides
the package value of the same name and reports only its own values.

`WriteByte` and `WriteRune` take a single byte or rune, so no sentence can be
passed to them in compiling code. They are checked like the other write methods
so that the list of sinks stays complete.
