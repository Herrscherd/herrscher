# Observability

## Following a session from any client

`herrscher session watch --name <session>` follows the session's current turn in the
terminal: the prompt and who sent it, each tool call as its status line when it starts and as a
line when it ends (`✓` with its duration and tokens, or `✗` with its duration and error,
or `no reason given` when the backend gave none), the reply as it streams,
and the tokens and cost when the turn ends. In session watch, each call prints its finished line at its own
done. A call still open when the turn ends (the reply arrives, the turn is abandoned, or the
session closes) shows once as `…` with `unfinished`. Only session watch prints that line at a
session close.
A gap in the daemon's memory does not close a call: when its done arrives later, session watch
prints `✓` or `✗` as usual. The bound notice appears once, when a turn goes past
4096 tool calls, and only the first 4096 are kept. It says when the session is idle or when
the daemon holds nothing of it yet, keeps following the next turns, follows the
session under its new name when it is renamed, and stops when the session is closed
or archived, or when it is interrupted. `--json` prints one event per line, the
same events the daemon sends on its events socket, so a script can consume them. A
tool call travels as `tool_call` on the `status` event that starts it and on the
`tool_done` event that ends it. The two lines are the only ones a call prints: the
`tool_done` event never prints a second status line. The `command` of a shell call
(`tool_call.command`, on the start only) is the whole command line, with its secrets
masked and cut to 4096 bytes, and it is never printed unmasked.



Every event the daemon publishes carries a sequence number (`seq`). It starts from
the clock when the daemon starts, so a new daemon always numbers above the one
before it. The daemon keeps the latest events of each session in memory: at most 512
entries and 1 MiB of cost per session, for the 64 sessions that spoke most recently,
with the text of a streamed reply folded into one entry. The cost of an entry is its
text, plus the `id`, `tool`, `detail` and `error` of its tool call, plus 128 bytes of
overhead. The `detail` and the `error` are cut to 4096 bytes before they are kept. The
bridge refuses a tool call whose `id` or `tool` is longer than 256 bytes: the event
keeps its text and loses its call.

Memory budget of one turn in a client (an estimate, not measured): 4096 calls × 2 fields
(`detail` and `error`) × 4096 bytes ≈ 32 MiB, plus the `id` and the `tool` of each call (at
most 256 bytes each, so at most 2 MiB for 4096 calls), so about 34 MiB before the data
structures themselves.

The catch-up happens on the events socket itself. A subscriber may write one line as
soon as it connects, `{"session":"<name>","since":<seq>}`, and the daemon first
sends what that session published after the seq, then a `caught_up` event whose
value says whether the turn is `running`, `idle`, or `empty` (nothing held), then
the live events, with nothing lost and nothing repeated in between. Without `since`,
the replay starts at the prompt of the current turn. When the daemon no longer holds
every event after the seq (it restarted, trimmed the session, or evicted it), the
replay opens with a `gap` event of value `expired`. A subscriber too slow to read
its lines loses some, and the daemon then sends a `gap` event of value `dropped`:
`session watch` reconnects with the last seq it saw and misses nothing. A
coordination event jumps the queue, so it can arrive before lines with a lower seq;
`session watch` shows it once and still shows those lines. It remembers the last 256
such events, so past that many in a row with no other line, a resume can show one
twice. When the daemon goes away, `session watch` prints that seq, to run `session
watch --since <seq>` once the daemon is back. A subscriber that writes nothing
within 200 ms receives the live events only. A line cut by that deadline, a line
that is not a cursor, or a cursor that arrives after it gets a `dropped` gap, so
`session watch` reconnects and sends it again. The `session watch` verb, called
through the command socket by another client, returns the same replay as a JSON
array and does not follow.

`herrscher session watch --name <session> --history <n>` first replays the last `n` finished
turns of the session from its transcript, in the form `session history` prints them, then follows
live. `--since-turn <turn>` replays the finished turns after that turn instead, so a client that
saved the id of the last turn it read resumes with no turn missed and none shown twice. Both read
the transcript, not the events the daemon keeps in memory. The watch subscribes first, reads the
transcript second, then drops the live events of every finished turn in the transcript, replayed
or not, and shows the rest. A turn that finishes between the two is replayed from the transcript
and its live events are dropped. The turn running at the switch is never replayed from the
transcript: its events arrive live, from the start of the turn. `--since-turn` refuses the id of
the running turn. `--history` and `--since-turn` cannot be combined with `--since` or with each
other, and an empty value is refused for any of the three. With `--json`, each replayed turn is one
line `{"t":"history","turn":{...}}`, the object `session history --json` prints for that turn,
sent before the live events. The `session watch` verb of the command socket, which another client
calls, refuses `--history` and `--since-turn` with an error that names the local CLI: only the
local CLI replays the transcript, and the socket returns the live events alone.

`herrscher session history --name <session>` replays the past turns from the
session's transcript, which survives restarts: for each turn its id and start time,
the prompt, the reply, the notices, and the duration, tokens and cost.
`--since <turn>` keeps the turns after that one, and an id the transcript does not
hold is an error, as is a session the daemon does not know. `--json` prints the
turns as an array. Each turn carries `finished`, true when the transcript holds the end of the
turn: its reply, or its interruption. A turn without an end is not finished, which is the case of
the last turn while it runs. Each turn carries a `tools` array, one entry per tool call in the
order they started, with `id`, `tool`, `detail` (omitted when empty), `state`
(`started`, `succeeded` or `failed`), `started_at`, `ended_at` and `duration_ms`
(the last two omitted while the call is open), `error` (on a failed call) and
`tokens`. `tokens` counts the output tokens between the previous tool event of the
turn and this call's start, and is zero for the first call. `output_measured` is true
when the backend gave the size of the call's result, omitted otherwise, and
`output_tokens` is the estimate of that size, omitted when it is zero. Each call also carries
the measures its backend reported, each omitted when the backend did not report it and written as
`0` when it did report zero: `added` and `removed` (lines added and removed), `results`, `files` and
`lines` (counts), and `paths` (the files the call touched, at most 64 of them, each cut at 4096
bytes). A turn entry written from another session carries `from`, the session that sent it; an
author identifier from a gateway (`author_id`) is a field of the live events only, and the
transcript does not keep it. A backend that reports
fewer tokens than the turn had can make it negative: `--json` keeps that raw value,
while the text form and the terminal UI show it as zero. A call that never got
its outcome keeps the state `started` and has no end. The text form lists the calls
before the usage line of the turn, with the same `✓`, `✗` and `…` lines as the watch.
Each turn of `--json` also carries an `injected` array, one `{"part", "tokens"}`
entry per block the host composes into the turn's context (`memory`, `skills`,
`delegation`, `capabilities`, `identity`), with `0` for a block it left empty.
`tokens` there is an estimate the host makes at about four bytes per token, not a
count from the vendor. The `memory` entry also carries `items`, the number of recalled
memories the model holds in its context. The host counts it only when the memory recall
reaches the prompt whole: a recall cut to the budget, or a memory backend that does not
report its count, leaves `items` out. The `tokens` and `items` of an entry describe what the
model holds in its context this turn, not only what the prompt carried: a block the host
left out of the prompt because it was unchanged since the last turn keeps its full `tokens`,
and an omitted `memory` block keeps its `items`. The memory `keys`, the keys of the recalled
memories, travel on the reply event only, so the ledger below can count them: the turn record
does not keep them, and `--json` never shows them. An omitted `memory` block carries no keys,
so a memory the model still holds from an earlier turn is not counted again.

`herrscher memory list` gives, for each memory, its `kind`, its `summary` (a short excerpt of
its body, omitted when it only repeats the title), its `recalls` and its `lastRecalledAt`, the
time of the last recall (RFC 3339, omitted when there is none). The answer also gives `globals`,
the number of memories without a project scope across the whole catalogue, and `recalledToday`,
with the `memories` last recalled and the `turns` recalled since local midnight; `recalledToday`
is omitted when the counts are unknown. `herrscher memory show --key=<key>` prints the body of one
memory, and `--json` gives its `key`, `kind`, `title` and `body`; a key with no memory, or with a
transcript or a skill, is refused. A recall is a memory whose key
the host wrote into the context of a turn that reached the model. The counts live in
`memory-recalls.json`, in the state directory next to the state file. Its `memories` map gives
each key its `recalls` and its `last`, `counted` is true once the orchestrator has reported its
recall count, `forgotten` holds the forget times still to apply, and `turns` lists the latest
turn identities with the time of their recall, at most 4096, so that a replayed reply is not
counted twice. Beyond that cap the oldest identities are forgotten, so a busier day can undercount
`recalledToday.turns`. A turn counts
once per memory and is identified by its session incarnation and its turn id: two incarnations
that reuse the same turn id count twice. A reply without a turn id is not counted. `recalls`
is absent when the orchestrator does not report its count, and is 0 for a memory never recalled
when it does. `memory forget` removes the count of its memory, and a recall still pending in the
daemon when the forget runs is not counted; a memory recreated under the same key starts at zero.
The daemon writes the file every 30 seconds and at shutdown, and keeps the pending counts while a
write fails. A file that cannot be read is reported by `memory list` with its path, the counts
are then unknown, and the file is left untouched. The host never renames a memory: `memory unlink`
removes links only, so the count follows the key.

`herrscher memory recall` reads and sets the host's recall setting, which applies to every agent,
and it is operator only: a session is refused it. `--items=<n>` sets how many memories a turn may
recall (at most 50), `--budget-tokens=<n>` caps the memory block of a turn in estimated tokens (at
least the floor of the cut notice, 76 today), and either may be given alone, the other keeping its
value. `0` removes a setting; a negative or non-numeric value, or a budget under the floor, is
refused without writing. The reply is the state after the write. `--json` gives `items`,
`budgettokens` and `usedtokens`, each omitted when unset or unknown. `usedtokens` is the estimated
size of the memory block of the last turn that received one, kept in `memory-recalls.json` as
`usedTokens`: a replayed turn changes nothing, and the field is omitted while no turn has received a
block or when the ledger cannot be read. The setting lives in `memory-recall-settings.json`, next to
the state file, and is read on every turn; an unreadable or invalid file refuses the turn and names
the file.

A turn with tool calls and no reply is kept. The `detail` and the `error` of a call are
kept up to 4096 bytes: a longer one is cut at the last whole character under that bound,
and the rest is dropped. Within that bound they are stored verbatim: the `detail` is what
the backend reported, and it is written as it is to the session's local transcript, a file
created with mode `0600` and read back by `session history`. `session watch` shows the same
values from the events the daemon keeps in memory. Both verbs need the same right, the
`viewer` role or above, the one that already lets a user read the turns. A `detail` can
carry sensitive arguments, such as a path, a command or a query, so grant that role only to
people who may read the session's content.

The terminal UI shows the same lines at the end of each turn, before the reply, for
the turns it follows live.

## Health, one command away

`herrscher health` asks the running daemon for a snapshot of everything it depends
on, and prints it as a table grouped by what the checks cover: the daemon and its
key proxy, the gateways, the backends with each account and profile, the
compaction stages, the memory plugins, the key pools and the code forge. Each line says the state
(ok, degraded, down or off), how long the probe took, and the facts the host knows
about the service. Each compaction stage shows when it last ran and how it ended
(done, short, failed, dry run or skipped), read from the usage ledger, or that there
was no compaction in the last 7 days. When the ledger cannot be read, the line says
the last compaction is unknown when no readable run is left to show, and flags the
data as partial. A compaction stage that reads its API key from the environment also
shows whether that variable is set, by its name only (`TYPESAFE_API_KEY`), never its
value, with the time and outcome of its last successful run and the time and note of
its last failed one.

In `health --json`, a check of a backend or a gateway carries the `short_name` its
module declares, and `thread_per_agent` only when the module opens one thread per
agent. Both are omitted when the module declares nothing: no `short_name` key is
written for an empty name, and `thread_per_agent` is never written as `false`.
The `maker` and `access` of a provider check come from its manifest, and only the
values the manifest declares validly are written. A backend's `cli.channel` is `npm global`
when its command resolves through a `node_modules` folder, and `Homebrew` when it resolves
through a `Cellar` or a `homebrew` folder; it is omitted otherwise. A backend carries `waiting_session`
when its own probe says the account is not signed in or that its credentials are refused.
It then names the oldest session of that backend and account whose last turn ended in
failure and that has not run since, with the `session` and, when it has one, the `account`.
Only sessions still stored, not archived, that run on local accounts count: a session that
is closed, archived, renamed or moved to another account drops out. The failure is kept in
the daemon's memory, so a restart clears it, and a turn that opens or succeeds clears it too.

The forge line checks the GitHub connection: where the token comes from and the
login it belongs to, the permission the account has on the repository of the
current directory (the session worktree when an agent runs it), and the requests
left before the rate limit resets, with the time of the reset. The permission part
is left out when that directory has no origin or its origin is not on github.com,
and the rest of the line still shows. When that right cannot be read, the line says
so with the reason the forge gave, and when the quota is also low, that reason
follows the quota warning. No connection is a warning that points to
`herrscher connect github`. A token the forge refuses is an error asking you to
connect again. Fewer than 100 requests left is a warning, and the login stays on
the line beside it. A quota the forge did not report is neither shown nor a
warning. The token itself is never printed.

A gateway the daemon does not run reads as off, and so does a memory plugin that is
not the one in use: the first local memory plugin with a factory is the live one,
so in remote mode (`HERRSCHER_REMOTE=memory`) the local memories show off.

In remote mode the memory group also has a `remote-memory` line, for the memory that
really serves the daemon. It is asked over the connection the daemon already keeps,
and that connection is opened when there is none yet. The line says which instance
serves and at which address. It is down, with its reason, when that connection cannot
be opened: two memories announce themselves, none does, or the one that serves cannot
be reached or stops answering. It is degraded when the daemon keeps its memory while a
second one announces itself. In both cases a session started meanwhile opens a
connection of its own, meets the same refusal and runs without memory.

`herrscher health <service>` shows one service, or every account of it, with its
cause and the remedy when there is one, for instance the login command to run.
A service is named by its plugin, or by `plugin:account` for one account of a
backend. `--json` prints the same snapshot as structured data for a script. A gateway or backend check carries `display_name` and `logo` when its plugin declares them in its manifest, and omits them otherwise.
The `remote-memory` check carries a `remote_memory` object: `instance` and `addr` when a memory serves the daemon, and `reason`
when it is down or degraded, with the `key` of its sentence in the catalogue, its `params` and the `cause`.
A backend check also carries a `backend` object: `enabled` (whether `backends.<vendor>.enabled` leaves the backend on, absent when the configuration cannot be read), `login`
(`connected` or `signed_out`, present only when the probe found out) and `cli` with its `command`, its `path` on this
host (omitted when the command does not resolve) and its `origin` (`env` when the environment sets the command, `default`
when the module declares it). `cli.version` is the version the probe reported, and `cli.install` is the install command the module declares, as a list of words: the host shows it and never runs it. Both are left out when unknown or not declared. A field the host does not know is left out, never set to a zero value. The root of the snapshot carries `language`, the configured setting `auto`, `fr` or `en` (`auto` stays `auto` when the operator language is only deduced), and it is absent when the configuration cannot be read or when its value is not a supported language. The text table adds `disabled` after the
name of a backend that the configuration switches off.

```json
{"group": "backends", "name": "cedar", "state": "off",
 "backend": {"enabled": true, "login": "signed_out",
             "cli": {"command": "cedar", "path": "/usr/local/bin/cedar", "origin": "default",
                     "version": "1.4.2", "install": ["npm", "install", "-g", "cedar"]}}}
```

Each probe runs under a bounded pool with a five second limit. `--deep` lifts the
limit to thirty seconds and asks the plugins that support it for a real round trip
rather than a local check, which costs requests, so it is opt-in. Under
`HERRSCHER_ROUTE_POLICY=gateway-only` a backend stays on its local check. `--watch`
refreshes the table every fifteen seconds until interrupted, and `--quiet` prints
nothing and only sets the exit code. A watch refreshes the successful forge facts,
a low-quota report included, every five minutes, so GitHub is asked once every five
minutes, not every fifteen seconds. A failed repo access check is retried every
minute, and a failed connection is probed again on the next tick; a one-off
`herrscher health` always asks the forge.

The backend, gateway, memory, compaction and connector probes keep their answer in
the daemon: a healthy answer is reused for thirty seconds, any other for five, and
callers asking while a probe runs share it, so a login command or a plugin probe is
not started again on every call. A caller whose own limit ends while a probe runs
stops waiting at once and reports that probe as timed out, even when the probe is a
deep one that is still running. `--deep` always probes and refreshes what is kept.
The rtk version is measured at most every five minutes.

The exit code tells a script the outcome: `0` when nothing is degraded or down,
`2` when the worst state is degraded, and `1` when something is down or the
daemon cannot be reached. An unreachable daemon is reported on stderr with the
socket it was looked for, so a stopped daemon reads as a finding rather than a
silent failure.

## Notices of the daemon's own processes

A bridge that ends by itself, by a signal or a failing exit, publishes one
`unexpected` notice on the events socket, with its session. When the bridge was
killed with SIGKILL and the kernel counted an out-of-memory kill in its cgroup
(`oom_kill` in `memory.events`) between the start and the end of the run, the
notice carries a memory ceiling code instead. `CodeMemoryCeilingLimit` (`Name` and
`Limit`, in bytes) when the cgroup's `memory.max` is finite; `CodeMemoryCeiling`
(`Name` only) when it is not, because the daemon sets no memory ceiling of its
own and names none. Both carry `Command`, the masked command line of the shell call
still running when the bridge was killed, when the host saw one start and no end
after it; a call of a turn that already ended is not named. A SIGKILL with no counted OOM kill, such as a manual kill or
earlyoom, keeps the ordinary exit notice, which is `unexpected` with its detail.

The count belongs to the cgroup, not to the bridge: an OOM kill of another process
in the same unit during the same run is counted too. The check applies only to a
bridge the daemon runs on its own machine. A session on another host is started
over ssh, so the process the daemon measures is the local ssh client, whose cgroup
is the daemon's: such a session keeps the ordinary exit notice. A tool process that
dies inside a bridge is not seen by the daemon: only the bridge's own end is.

## Condensed tool output, through rtk

The switch, its default and its risks, next to the other reductions, are in [Context tokens](context.md#2-condense-bash-output-with-rtk).

Long Bash output fills an agent's context fast. herrscher can condense the Bash output
of an agent with [rtk](https://github.com/rtk-ai/rtk) before the model reads it. The
behaviour below was checked with rtk 1.0.1.

herrscher never gives rtk the command. rtk never runs the agent's command, so it cannot
add flags to it. herrscher runs the command itself, keeps every byte of its output, and
gives rtk only that output, on standard input, through `rtk pipe -f <filter>`.

### Switch

The switch is off by default and is set per agent: writing `on` into the agent's `rtk`
file in its home directory turns it on. Any other content, or no file, keeps it off.
Sessions started without an agent stay off and never rewrite a command.

### What is condensed

When the switch is on, the approval hook rewrites an allowed Bash command to
`herrscher condense --filter <filter> -- <argv>` only if all of these hold. Otherwise the
command is allowed as written, and the approval decision is the same either way:

- the command is one simple command with no shell syntax: none of `; & | ` $ < > ( ) ' " \ * ? [ ] { } ~ #`, and no newline or carriage return;
- its program and subcommand have a filter in the table below, and no argument is a refused flag;
- no `ask` or `deny` rule of the Claude settings matches the command (see below);
- the command is not already run by one of the user's own Claude hooks (a `PreToolUse` hook whose command contains `rtk hook` or `rtk-rewrite`);
- rtk is on the PATH when the hook runs.

| Program and subcommand | rtk filter | Refused flags, also as `flag=value` |
|---|---|---|
| `rg` | `rg` | `--pre`, `--pre-glob`, `--hostname-bin` |
| `grep` | `grep` | none |
| `find` | `find` | `-exec`, `-execdir`, `-ok`, `-okdir`, `-delete`, `-fprint`, `-fprint0`, `-fprintf`, `-fls` |
| `git status` | `git-status` | `-c`, `-C`, `-P`, `--paginate`, `--output`, `--ext-diff`, `--textconv`, `--exec-path`, `--show-signature` |
| `git log` | `git-log` | the same list as `git status` |
| `git diff` | `git-diff` | the same list as `git status` |

The refused flags were checked against the `--help` of the installed tools. Each one
either runs a program (`--pre`, `--hostname-bin`, `-exec`, `-ok`, `-c`, `--paginate`,
`--exec-path`, `--ext-diff`, `--textconv`, `--show-signature` through gpg), writes a file (`-fprint*`, `-fls`,
`--output`, `-delete`), or changes what git runs (`-C`, `-P`). The command with a refused
flag runs as written.

Not condensed, so they run as written: `ls`, `cat`, `head`, `tail`, `wc`, `tree`, `gh`,
`git show`, `git branch`, `curl`, `wget`, package managers, and any command that writes.
rtk 1.0.1 would rewrite `cat`, `head` and `tail` to `rtk read`, which herrscher does not
use, and no filter was measured for the others in this version. This list is a follow-up,
not a claim that these commands are unsafe.

### Claude rules

The `ask` and `deny` rules of `permissions` in `~/.claude/settings.json` (the operator's
file) and in the session project's `.claude/settings.json` and `.claude/settings.local.json`
are read before any rewrite. If one of them has a `Bash(...)` rule that matches the original
command, the command is not rewritten: it runs as written and Claude Code applies its own
rules, as it would without herrscher. A settings file that exists but cannot be read or
parsed also blocks the rewrite. Rules are read from the original command, before any
rewrite.

### What the agent sees

`herrscher condense` runs the command once, with standard output and standard error going
to the same file. It then prints the output that `rtk pipe -f <filter>` gives back, or the
raw output when rtk fails or when the command exits non-zero, and ends with a marker
that names the complete output:

```
[full output: <state dir>/condensed/<session>/out-<random>.raw]
```

The command's exit code is the exit code of `herrscher condense`.

- The complete output is a file of raw bytes, kept under the daemon's state directory
  in `condensed/<session>/`. The directory is `0700` and the files are `0600`. A wider
  directory is narrowed to `0700`, and a symlink or a file in its place is refused, with
  nothing written to its target. The state directory is `HERRSCHER_STATE_DIR` when it is
  set, and otherwise `~/.config/herrscher`.
- The directory keeps the 50 most recent outputs of a session. An older one is removed
  when a newer one is written. The whole directory is removed when the session is removed.
- rtk runs under a 2-second timeout with its output capped at 1 MiB. On Unix its process
  group is killed when the timeout expires. On Windows rtk's processes are put in a job
  object right after start; a process rtk creates before that assignment is outside the
  job. rtk pipe does not fork, so that window is theoretical. The job is terminated when
  the timeout expires and again when the call returns. A process started by rtk before the
  job assignment may survive on Windows. On a timeout, a failure, or an overflow, the raw
  output is shown instead.
- rtk is given the complete output only up to 8 MiB (`MaxCondensedInput`). An output
  above that is printed as written, followed by a line stating the limit, and rtk does not
  run on it. The marker still names the complete output.
- The agent's command itself has no timeout: it runs until it exits, as it would without
  herrscher.
- The file holds the command's output only. The exit code is returned to the agent, not
  written into the file.
- A command that cannot start returns exit code 127, and the error is printed to standard error.

### Health

`herrscher health` shows a line for rtk with the state: the version when rtk is on the
PATH, a note when your own Claude hook already runs rtk, or a note when rtk is not on the
PATH, in which case agent Bash output is not condensed. The line reads only the operator's
settings file (`~/.claude/settings.json`), because a health check has no session and so no
project. The approval hook also reads the session's project settings, so a project hook can
affect a rewrite but not the health line.

Agent Bash output reaches the model unchanged when the switch is off, when rtk is absent,
or when the command is not condensed.

## Usage, from the ledger

`herrscher usage` asks the running daemon for the figures it recorded in the usage
ledger, so the daemon must be up. A one-shot run without a daemon, such as
`herrscher --print` or `herrscher session seed`, writes its usage to the same ledger
through the same recorder as the daemon. When a daemon is up, the one-shot is
forwarded to it and recorded once, by the daemon. A view is named after the command,
and the default is the limits of each account:

- `limits`: the quota windows of each account, under a block per vendor with its plan
  and its state. Each window shows its class (ready above half left, watched from 10 to
  50 percent left, spent below 10 percent, unread), a bar of the quota left with a marker
  where the usage should be at a regular pace, the share left, the time to the reset and
  the rhythm: unused, on pace, ahead, or the projected end of the window when the usage
  runs ahead of the clock. An account with no readable window shows the tokens and turns
  it spent over the last seven days, counted from the ledger whatever the range. The
  footer names the next reset and, when a default model is set, the account a new
  session of its vendor starts on. In `usage --json`, each account carries its
  `projects`, sorted and without repeats, its `projectCount`, and its `label` when one is set. It also carries its
  `issuer`, the service that issues its login or, for a key account, its key, as the backend declares it, and
  `renewedAt`, the instant its login was last renewed on this machine. A key account never carries `renewedAt`, a
  renewal dated after the clock of the machine is left out, and each field is left out when unknown.
- `cost`: the spend of the period, by account, by model and by session.
- `tokens`: the tokens in and out of the period, by model and by session.
- `compaction`: each compaction stage, with its runs and how they ended (done,
  short, failed, dry run, skipped), the calls it examined, kept, truncated and
  pruned, the share of characters it removed, the tokens it removed, its model
  requests, their average duration and the estimated saving. Above the stages, the
  Jev share gives the part of Jev runs that succeeded (done or short), and the part of
  sessions where the backend stage ran behind Jev, linked to the Jev run by the
  passage both stages share. A Jev run is an attempt: its outcome is done, short or
  failed, so a dry run or a skipped Jev is in neither count. A session counts once it
  has an attempt. The backend stage counts as behind Jev when its outcome is anything
  but skipped, so a dry run of the backend does count.

Each session name of the period has a row, in the `cost` view with its cost and the share
of its input read from the prompt cache, and in the `tokens` view with its tokens and the
tokens the host injected into its prompt per turn, and the tokens its tools returned per
turn. The rows come from the herrscher usage
ledger only, so the cost of a row is the cost written with each of its turns. The rows
need not add up to the period total: where the vendor transcripts cover an account, the
total prices those turns from the transcripts, not from the ledger, and a row carries no
share of that total. A row is per session name: a name reused after its session is deleted
adds the turns of both sessions into one row. The herrscher session transcripts are not
read. Vendor sessions read from the vendor transcripts have no row, and the vendor
transcripts still feed the period totals and the by-model figures. The cache
share is the cache read over the input of the session, the input, the cache read and the
cache write together, as the period's cache share is. The rows are sorted by cost and the
text views show the first eight, with a line for the sessions they leave out.

`--json` gives all the rows under `spend.sessionRows`, in the same order, each with:

- `session`: the session name.
- `cost`: the cost of its turns, as the cost view shows it.
- `tokens`: `in`, `out`, `cacheRead` and `cacheCreate`, the tokens of its turns.
- `cacheRatio`: the cache read share of its input, as a percentage from 0 to 100.
- `injection`: `turns`, the turns that carry a measurement, and `tokens`, the estimated
  tokens injected over those turns. The average the text views show is `tokens` divided
  by `turns`. The JSON gives no average: a consumer divides, and skips the division when
  `turns` is 0, which the text views show as `n/a`.
- `outputs`: `turns` and `tokens`, the same shape for the tokens the tools of its turns
  returned: the turns in which a tool call reported a size, mixed turns included, and the
  estimated tokens of their measured results.

The injected figure is an estimate, marked `~`. The host measures each block it writes
into the prompt of a turn (memory, skills, delegation, capabilities, identity), at about
four bytes per token, not a count from the vendor, and records their total in the usage
ledger with the cost of that turn. The average is that total over the turns of the period
that carry a measurement. It comes from the same ledger records as the cost of the row, and
a name reused after a delete adds the measured turns of both sessions, as it adds the cost.

A turn with no ledger record, such as one with no usage, is not counted. A record that
carries no measurement is left out: a session whose turns carry none reads `n/a`.

The tool output figure is an estimate too, marked `~`. A backend that fills the size of a
tool result on its finished call gives the host the bytes of that result, the text blocks
only summed with no separator between them, and the host estimates them at about four
bytes per token, as it does the injected blocks. A result that is measured and empty
counts as measured at zero tokens, so it adds a call and no tokens. A call whose size the
backend did not give is not measured: it is counted apart as unmeasured on its tool and
adds no tokens. The sizes of one turn are summed per tool name: the calls of a tool in
that turn give one count of measured calls, one count of unmeasured calls and one
estimated total. The usage ledger keeps those sums on the first record of the turn, under
`toolOutputs`, each `{"tool", "calls", "unmeasured", "tokens"}`, where `unmeasured` is
left out when it is zero. The list is capped so that the record fits one ledger line of
64 KiB: the tools are ranked by estimated tokens, most first, and each one is kept if the
line still holds it with the record's own fields and the tools kept before it; a tool that
does not fit is skipped, and a lighter one that does fit is still kept. The kept tools are
written in the order they ran. The tools that are skipped are left out of the ledger, with
their calls and their unmeasured count; the spend of the turn (tokens, cost, injected
tokens) is never cut. A turn whose record is too large even without its tool outputs is
still refused by the writer.

The `tokens` view lists the tools of the period, most tokens first, with their measured
call count, the count of unmeasured calls where there is one, and their estimated tokens.
A tool with only unmeasured calls reads `n/a` for its tokens. Under `spend.toolOutputs`
in `--json`, each entry is `{"tool", "calls", "unmeasured", "tokens"}`, and the list
gives every tool that the ledger kept for the period, the text view shows the first eight
and a line for the ones it leaves out. A turn that ran more tools than one ledger line
holds keeps only the heaviest ones that fit, so the list can miss the lighter tools of such
a turn. A turn whose calls are all unmeasured is not counted in the turns of `outputs`,
and neither is a turn whose measured tools were all skipped from its record, since the
ledger then holds no measured call for it. A session whose turns carry
no size reads `n/a`.

The per-session `outputs` figure and the tool rows read the list as it is kept in the
ledger. For a turn whose list was capped, they undercount that turn's tool output tokens
and calls. The tokens, the cost and the injected tokens of the same turn stay exact,
since they come from the model records and not from the tool list.

`--range` takes `24h`, `7d`, `30d` or `90d`, and `--account` and `--vendor` narrow the
figures to one account or one vendor, with the same rule as for turns: a compaction is
kept when its vendor and account match the filter. `--json` prints the same
figures as structured data for a script.

The turns read from the transcripts are priced from the LiteLLM price list. A request whose context (input, cache
read and cache write together) goes past a long context threshold of its model is priced
at the long context rates the list gives for that threshold, for example the
`input_cost_per_token_above_200k_tokens` of a model billed higher past 200k tokens. A
rate the list leaves out for that threshold stays at the base rate.

The limits view reads the quota windows of every account in parallel, and a reading
shared by several callers stops after ten seconds: a vendor slower than that shows a
failed reading. `HERRSCHER_LIMITS_TIMEOUT`, read by the daemon when it starts, sets
another cap as a Go duration between `1s` and `5m` (`30s`, `1m`), so a change takes a
restart of the daemon. A malformed value or one out of those bounds is reported in the
daemon log and the default applies. The cap is counted from the start of the reading, and
a reading that ends before it is kept even when its callers gave up, so the next call
shows it. A reader that ignores its context keeps the account's reading in progress until
it returns: no second reading with the same credential starts meanwhile, and its late
reading replaces the failure shown.

A good reading is reused for a minute. Past that minute and for up to five minutes, the
usage view answers at once with that reading, its `readAt` telling its age, and reads
the account again in the background, so a call never waits on the vendor while a recent
reading exists. A failed or refused reading is never answered that way. A background
reading that fails leaves the good reading it was refreshing in place, which keeps being
answered for up to five minutes. The failure itself is kept for ten seconds: the usage
view answers with the good reading meanwhile, and a strict read, such as the account
choice made when a session starts, answers with the failure without asking the vendor
again. A refused reading replaces the good one and is never reused. The account choice
reads the limits again when its reading is older than a minute, unless a failure is less
than ten seconds old. The daemon reads every account once when it starts, so the first view does not wait either,
and the limits are read while the ledger is totaled rather than after.

The daemon keeps the days of the usage ledger it has decoded and reads only the lines
appended since, so a report reads the whole period from disk once, then only what is new.
A day file that shrinks, or that keeps its size but gets a new modification time, is
decoded again from the start; a rewrite that keeps both the size and the modification
time is not detected: the records already decoded stay, and only the lines appended after the rewrite are read.
A write that was interrupted can leave a last line without its newline: the reader skips that line, and the next write ends it with a newline first, so the record written after it is read.
A line longer than 64 KiB is skipped the same way, terminated or not, and the other records of its day are read: the reader never holds more than 64 KiB of one line. The writer refuses first: a record whose line, its newline included, would be longer than 64 KiB is not written, and `Append` returns `usage.ErrRecordTooLong` with nothing of its batch written; the caller reports it through the session usage warning. The line of a record that the writer accepted is therefore always read back whole, so the reader's skip only meets lines that did not come from the writer. A line of that length that is not yet terminated is skipped once its newline is written; until then each read scans it again and skips it.

Appends to a day file are serialized by a lock per day, kept in a file named `<day>.jsonl.lock`
in a directory beside the ledger directory, `<ledger>.locks`, created on the first write. The ledger
directory itself holds only the day files. Pruning removes a day file past the retention with its
lock file, and also removes any lock file past the retention whose day file is gone. The lock is
taken before the last byte is checked and held until the day file is written and closed. Waiting
for the lock has no timeout. A usage record is not abandoned when the turn that produced it is
cancelled: it is written with a context that cannot be cancelled, so it waits for the lock and is
written once the holder releases it. On a platform without a file lock, such as js/wasm, an append
fails with an error: no fallback without a lock is offered.

The session list reads the context of a session's last turn from its transcript, scanning back from the end of the file. The scan stops after the last 4 MiB of the transcript, so when no turn that reports its context lies in that span, the list shows no context for the session while its last activity time still shows.

The transcript index keeps each file's fold in memory and reads only the bytes appended since the
last read. A file is folded again from its start when it is now shorter than the offset it was read
to, when it is another file (another inode), or when the 64 bytes that precede that offset changed.
It is not folded again when a file rewritten in place changes only the bytes before those 64 bytes,
nor when a new file reuses the inode of a removed one, is at least as long as the offset, and keeps
those 64 bytes. The daemon forgets the folds of the transcripts it removes or moves.

The estimated saving of a compaction is the tokens it removed, priced at the cache-read
rate of the session's model in the LiteLLM price list, counted once per compaction. The
session model is stored with the record when the compaction runs. A model missing from
the price list shows `unknown price` and never `$0`; a model listed without a cache-read
rate is priced at its input rate, as for turns. When only some
compactions are unpriced, the line gives the amount and how many runs have no price.

The fast speed is not priced for compactions. The turns are priced at the fast rate
when their transcript says the fast tier was used, but a compaction record carries no
speed: the session does not expose it to the host when the compaction runs. The saving
is therefore priced at the standard cache-read rate even when the session ran fast.

A failed compaction keeps the class of its error in the ledger, never its text: an
unknown error is recorded as `unknown failure`, a stage that failed without an error
as `fell back`. `herrscher health` shows that class in words. A note that is not one of
the known classes reads as an unknown failure.

## Model routing

No model is written in the code. Each backend answers the models its vendor serves
right now, and the catalog is made of those answers. A route policy picks which of them a
build may use. `all` runs on this machine's own vendor logins. `gateway-only`
runs every turn through a gateway you supply, and refuses the two ways around the
catalog: a free-form `--cmd`, or a session with no model at all.

When a session names no model, the first of these that fits applies:

1. the session's own `--model`;
2. the agent's model, read from the `model` file in its home;
3. the vendor's default, from `HERRSCHER_DEFAULT_MODEL_<VENDOR>` (for example `HERRSCHER_DEFAULT_MODEL_CLAUDE`);
4. the global default, from `HERRSCHER_DEFAULT_MODEL`;
5. the backend's own default, when none of the above is set.

A worker started by a role delegation (see `docs/sessions.md`) passes its role's
model as its own `--model`, so that model is the first item here.

A fallback that belongs to another vendor than the one requested is skipped, and
logged unless it is the global default. An explicit `--model` that the catalog
refuses is an error.

Each backend is asked for its models at startup. The daemon then checks every ten
minutes, and asks again a backend whose last answer is older than
`HERRSCHER_MODELS_TTL`, for as long as it runs. A model a
vendor releases therefore appears without an update nor a restart. The answers are
cached on disk. A model the vendor stops listing becomes hidden, so the sessions
recorded on it still resume. When two backends list the same ID, the first registered
one keeps it. `herrscher models list` shows the catalog, and `herrscher models refresh`
asks again right away. Both take `--state FILE`, the daemon state file whose directory holds the
cache; without it they use the daemon default, the same cache the daemon reads.

A model that a backend answers as `Hidden`, that its vendor withdrew, or that `HERRSCHER_MODELS_HIDDEN` names, is
left out of the selector and of `herrscher models list`, but it still resolves: a
session recorded on it resumes it, and an explicit `--model` naming it works. Each
time the host resolves such a model it logs a warning, and it never switches to
another model in its place.

`herrscher models list --json` gives each model its prices and its window. `--all`
also lists the hidden models, marked `hidden: true`, which still resolve when requested;
without it the output is unchanged. Prices
are in USD per million tokens (`inputPrice`, `outputPrice`, `cacheReadPrice`,
`cacheWritePrice`), and a price of 0 means the price is unknown, never free.
Prices, and the window of a model whose backend gives none, come from the public price
list the usage command downloads; the daemon refreshes it with the model lists.
A vendor that waits for a login is in `signedOut` as `{"vendor", "command"}`, an empty list when there is none.
`contextWindow` is the model's window in tokens, 0 when neither source knows it.
`default` is `true` on the model its backend names as its default, and `false` on the others.
`hiddenBy` is on a hidden model only: `vendor` when the backend declares it hidden, `user` when
`HERRSCHER_MODELS_HIDDEN` hides it.
A backend switched off with `backends.<vendor>.enabled` is
left out of the list entirely, `--all` included, and a new session on it, or a `session switch` onto it, is refused with the
`herrscher config set backends.<vendor>.enabled true` command that turns it back on. The refusal checks the backend a launch
would actually run, as the launch rule picks it from the requested `vendor`, the `cmd` and the `model`. A session created with only a `cmd` or only a `model` that lands on a switched-off backend is refused too, and an
agent's fallback model on such a backend is skipped, the session keeping its planned account. An unreadable configuration
refuses a new session and a `session switch` with the read error, and `models list` returns that error too. A resume and the
rollback of a switch are never blocked. A session already
open keeps running on its own backend. The key is read on each new session, so `config set` takes effect without a restart.
`maker` and `access` are the backend's declared maker and access mode (`subscription`, `key` or `both`), on every model
of that backend, absent when it declares none. `description` and `role` are the model's texts, already translated into
the language the daemon serves, absent when the backend declares none or when its catalog lacks a key: that is logged
as a warning, and the model is still listed.
A turn's cost is the one its backend reports. When the backend reports none, the host
estimates it from the turn's tokens and the resolved model's prices: uncached input,
output, cache read and cache write, each times its price, summed and divided by
1000000. The estimate is stored as the turn's cost, so the transcript, the cost line
and `CostCap` all count it. It is computed only when every category the turn used has
a known price: a turn that uses a category priced 0 keeps no estimate and shows no
cost, so a partial figure is never shown as a cost. A gateway route has no prices and
gets no estimate. Claude reports its cost on each turn's result, so the estimate is a
fallback for it. Claude's `input_tokens` leaves out cache, which is why the estimate
prices cache separately. Codex and cursor report neither token counts nor a cost, so
their turns show no cost.

| Variable | Default | Effect |
|---|---|---|
| `HERRSCHER_MODELS_DISCOVER` | every backend | comma-separated vendors that may be asked (`claude,codex`), or `none`, which also stops the background refresh of the price list; with `HERRSCHER_ROUTE_POLICY=gateway-only` vendors are asked only through the gateway, and only when its credentials are set |
| `HERRSCHER_MODELS_TTL` | `1h` | how long a cached list is kept before it is asked again |
| `HERRSCHER_MODELS_TIMEOUT` | `15s` | longest wait for one vendor's answer |
| `HERRSCHER_MODELS_HIDDEN` | none | comma-separated model IDs hidden from the list and the selector; a session already on one still resumes it, with a warning |
| `HERRSCHER_DEFAULT_MODEL_<VENDOR>` | none | default model of one vendor |

The cache is `models-discovered.json`, next to the daemon state file: the directory of
`--state` when given, otherwise `HERRSCHER_STATE_DIR`, otherwise `~/.config/herrscher`.
It is created on first write, readable by its owner only. Writers take an exclusive lock
(`flock` on Unix, `LockFileEx` on Windows), so two writers never drop each other's vendor.
A vendor that fails or stays silent past its timeout keeps its last known list, and the
daemon logs a warning, except for a vendor that only waits for a login. The daemon waits
for the answers at startup only when no model is known yet; otherwise it starts on the
cached lists. A command or a session that names a
model while none is known, such as the first `herrscher --print` on a new machine, waits for
the answers too. When no list could be obtained or saved, the next 10 seconds reuse that
failure instead of waiting again.

A vendor whose CLI is not signed in lists no models. The host asks the vendor's default
account, then the login of the machine, then its other accounts, and uses the first that is
signed in. When none is, the vendor keeps its last known list and is marked as signed out:
`herrscher models list` and `herrscher models refresh` name it with its login command
(for example `grok login`), and the error on an unknown model does too, since the model may
belong to that vendor. The daemon asks a signed out vendor again at every ten minute check,
whatever the age of its list. A command or a session that names an unknown model asks the
signed out vendors again before it fails, at most once every 10 seconds, so its error can
come as late as `HERRSCHER_MODELS_TIMEOUT` plus 2 seconds when a vendor stays silent.
`herrscher account add` and a login made from `herrscher setup run` ask that vendor again as
soon as the login succeeds. After a login made directly with the vendor's CLI,
`herrscher models refresh` lists the models without waiting for the daemon.

A bridge started by a local daemon receives that daemon's `--state` and reads its cache; a
remote bridge reads the cache of its own machine and receives no `--state`. A clash warning
is logged once per backend and model ID for the life of the process, and each bridge keeps one
model discovery for its whole life. Under `gateway-only` the host drops every native answer
whatever the backend returned; a backend that ignores the policy would still launch its own
CLI, which only that backend's gate prevents.

## MCP tool weight, per agent

The schema weight of each server in the context, with the reductions for it, is in [Context tokens](context.md#mcp-schema-weight).

`herrscher mcp weight --agent <name>` reads the agent's `mcp.json` and reports, for each
MCP server, the size of its tool definitions: the number of tools, the size in bytes of
their raw JSON as the server sent it, and an estimated token count. These numbers are the
weight of what the server advertises, not what the model sees in its context. `--json`
prints the same results as a list of objects with `name`, `transport`, `measured`,
`tools`, `bytes`, `tokens`, `cause`, `detail` and `stderr`. `detail` is the Go error text,
a machine field that the text report never shows; `stderr` is the tail of the server's own
stderr, which is data from a third party.

The file is parsed once, strictly: an empty server name, or a server that runs as a local
process (no `type`, or `stdio`) without a `command`, refuses the whole report with an
error, as the Codex configuration does. A missing file is an empty report.

Without `--deep` nothing is started. A stdio server is listed as not started, and a
server with any other transport (`http`, `sse`, a URL) as not stdio. Those are the
only two causes that come without starting anything.

With `--deep`, each stdio server is started as a child process and asked over
newline-delimited JSON-RPC for `initialize`, then `notifications/initialized`, then
`tools/list`. The probe follows `nextCursor` for at most 100 pages. The tool count is
the number of definitions across all pages. The byte count is the sum of the raw JSON
of each definition as the server sent it, not re-serialized. Each server is started:

- in a fresh scratch directory under the system temporary directory, removed afterwards;
- with the whole environment of the daemon process, not that of the client running
  `mcp weight`: the variables the daemon was started with, tokens included, are passed to
  the server unfiltered, plus the `env` declared for that server in `mcp.json`;
- with every `{{WORKTREE}}` in its `command`, `args` and `env` values replaced by the
  scratch directory path.

The whole exchange with one server is bounded by a 15 second timeout, from the start
to the last answer. The definitions of all its pages together may not exceed 16 MiB,
and no single message may exceed 4 MiB. A server that exceeds the timeout, exits early,
refuses a request, answers outside the protocol, or exceeds a size limit is reported
with its cause. The text report shows the localized cause, then, on the line below, the
last 1 KiB the server wrote to its stderr, quoted under the label `stderr`. When the caller
cancels the measure, the cause is `canceled`, not `timeout`. Messages the server sends with
a method of their own (requests to the client, notifications) are skipped, and an answer is
matched by its id alone. No server is dropped from the report.

The servers of a report are measured under one budget of 40 seconds shared by all of them.
Each stdio server takes one of four slots before it starts, and the slots belong to the
daemon, not to the report: two `mcp weight --deep` requests at the same time share the same
four, so the daemon never runs more than four measured servers together, whatever the
number of clients. A server still running when the budget is spent is stopped and reported
with the cause `budget`, not `timeout`. A server still waiting for a slot when the budget is
spent, or when the caller cancels, is not started and is reported with the cause `budget` or
`canceled`. Each started server keeps its own 15 second timeout inside that budget. The
report lists the servers sorted by name, as `mcp.json` is read, whatever order they finish
in.

`mcp weight` runs in the daemon, and it needs one listening: without a daemon it is refused
with the same message as the other daemon-owned verbs, with or without `--deep`. It is
read-only and does not wait for the daemon's dispatch lock, so it answers while another
command is being applied. The command client waits at most 50 seconds for the report. If
the client gives up or disconnects, the measure is not cancelled: it runs on until the
budget is spent. Stopping the daemon cancels it, and the probes kill the process groups they
started, reporting the cause `canceled`.

The probe kills the server, waits up to two seconds for its output to end, and then waits
for the process to exit. On Unix the server runs in its own process group and the probe
kills the whole group, so the subprocesses it starts die with it. A subprocess that leaves
the group itself (for example by starting a new session) can keep the output open past that
wait: the probe then closes its end of the output, so the reader does not stay blocked, the
report keeps the tools already listed and gives the cause `stop`, and the text report prints
a second line for it. On Windows only the direct child is killed, and its subprocesses may
keep running after the probe returns.

**Tokens are an estimate.** They come from `contextwindow.EstimateTokens`, which counts
about four bytes per token. They are not counted by the model's tokenizer, and the
report says so in its footer.

What is not measured:

- servers that are not stdio, which are never contacted;
- tools a server would hide from the agent through its own configuration, since the
  probe reads what the server advertises;
- the system prompt, the tool results and the model's tool-selection cost.

`--deep` runs the commands declared in the agent's `mcp.json` on this machine, with
the permissions of the operator. Run it only on agents whose `mcp.json` you trust.

### Role profiles

An agent home may hold a `mcp-profiles.json` that maps a role to the names of the MCP
servers a session of that role keeps:

```json
{"worker": ["filesystem", "github"]}
```

The file is optional and off by default. Without it, for a session whose role has no
entry, and for a session with no role, every server of `mcp.json` is kept.
The role of a session is the delegation role the coordinator gives it: a session spawned
by a lead is a `worker`, and a top-level session has no role. `worker` is the only role
the provisioning assigns, so it is the only key the file accepts. Any other key (`lead`,
`Worker`, `workers`, a typo) is refused, and so is a `null` entry: the error names the
key and the accepted roles, and it applies to every session of the agent. A lead keeps
every server, because a lead is only recognised once its workers report, after its
session is provisioned.

When a session is provisioned with a role that has an entry, its `.mcp.json` and its
`.codex/config.toml` both keep only those servers, and the servers left out are written
to neither file. Each kept server keeps every field it declares in `mcp.json`, `env` and
`headers` included. The other top-level keys of `mcp.json` are kept with their values, but
the file is rewritten: its keys come out sorted, it is reindented with two spaces, and it
is written without HTML escaping. Both files are written with mode `0600`, since they can
carry `env` values, even when a file of that name already existed with a wider mode. Only
the kept servers are validated, so a dropped server never blocks the session. Each file the
provisioning writes is refused when it is a symbolic link, and so is any directory on its
path that is one: `.mcp.json`, `.codex/config.toml`, `.claude/settings.json`,
`.claude/settings.local.json`, `.claude/CLAUDE.md`, `.claude/USER.md`, `AGENTS.md` and the
grok approval hook `.grok/hooks/herrscher-approve.json`. The session is not provisioned,
and nothing is written through the link, so neither its target nor its mode changes. The
writes go through an `os.Root` on the worktree or on the agent's home, so a path that
resolves outside it is refused even when a component is replaced by a link after the
check. A link inside the home is followed by `os.Root`, so the component walk refuses it before
the write. The walk refuses any component that `Lstat` reports as a symbolic link or as irregular.
On Windows, the irregular case covers every reparse point, not only junctions: `Lstat` reports a
junction as irregular on Go 1.27 (`GODEBUG=winsymlink=0` reports it as a symbolic link instead),
and so does a cloud on-demand file or an app execution alias. This broad refusal is intended, and
it applies to reads as well as to writes, so such a file is refused with the same
`SymlinkedFileError` rather than read or replaced. On Windows, `os.Root` follows a junction that
stays inside the root and refuses one that leaves it, so the walk is what keeps an in-home
junction out. A link created after the walk, inside the home, is followed by `os.Root` as well,
and the write lands inside the home. The Windows junction test
(`TestMaterializeRefusesInRootJunctionParents`) runs in the `windows-lock` CI job, where `cmd`
creates the junction. The daemon logs one line, `mcp profile applied`, with the
session, the role, the kept servers and the dropped ones, and the session's banner names
the same servers.

An entry that names a server `mcp.json` does not declare is an error, and the session is
not provisioned: the message names the agent, the role and the server, in the operator's
language, and nothing is written, not even the git excludes. A malformed
`mcp-profiles.json` is an error too, for every session of the agent. So is an entry that
names a server by an empty name, written as `null`, `""` or blanks: the message names the
agent and the role, and nothing is written.

`herrscher mcp weight --agent <name> --role <role>` measures the servers a session of that
role keeps, with the same flags otherwise. A role that is not assignable is refused. The
text report ends with the kept and the dropped servers of the role, or with the note that
no profile matches the role and every server is loaded. `--json` reports only the kept
servers, and has no note. `--deep` launches only the kept servers. When `mcp.json` does
not exist, the report is the same as without a role: an empty list.

### Lint exclusions

The file `.golangci.yml` holds the path exclusions. The table below is not the complete list of them:
it gives the reasons, which are written here, for the gosec exclusions of the files that run a command
or read a file by path, and for a few other rules listed with them. Some exclusions in `.golangci.yml`
have no row in this table.

| Path | Linter | Reason |
|---|---|---|
| `tools/contextab/herrscher.go`, `tools/contextab/run.go` | gosec G204 | `herrscherCLI.run` runs the herrscher binary that `-herrscher` names, with arguments built from fixed verbs and the run's own names. `initRepo` runs `git` with fixed arguments, and `execVersion` runs `claude --version`. No shell is involved, and no file of tasks is read: the tasks are Go literals. |
| `core/internal/mcp/mcpweight/rpc.go` | gosec G204 | `start` runs the server command that a registered MCP server declares, with its arguments. No shell is involved, and only the owner registers a server. |
| `core/internal/mcp/mcpweight/fake_test.go` | revive deep-exit | `TestFakeServer` and `serveFake` end the test binary's process, so that it acts as a server that exits, fails or stops answering. The file builds only into test binaries. |
| `core/internal/agent/budget.go` | gosec G703 | `budgetDirectoryAbsent` stats the agent home, whose path is built from the agent name. `validateName` checks the name first. `readBudgetFile` reads `skills-budget` and `memory-budget` through `filepath.Clean`, so G304 needs no exclusion, and G204 does not apply. Only G703 is excluded for this file, and only here. |
| `connector_browser.go` | gosec G204 | `openBrowser` runs the system opener (`open`, `rundll32` or `xdg-open`, chosen by the operating system) with the sign in link as its only argument. `httpsLink` parses the link with `net/url` and refuses it before any command unless it is `https` with a host. The command name is a constant of each system, and no shell is involved. |
| `daemon_status.go` | gosec G204 | `launchDaemon` starts the daemon by running the herrscher binary that `os.Executable` reports, with the fixed verb `serve` as its only argument and the log switch `HERRSCHER_DAEMON_LOG` in its environment. No shell is involved, and the binary is the one already running, so no path comes from the user. |
| `core/internal/operatorpost/book.go` | gosec G703 | `load` and `setAside` read, rename and chmod the ledger the host opens at `<dir>/operator-posts.json`, where `dir` is the hub part directory or the connector catalog directory that the host builds itself, and the file name is a constant of `connectors`. No caller value reaches the path. The taint analysis finds a path there only on some runs. Only G703 is excluded for this file. |
| `core/vault/vaultcmd/export_file.go` | gosec G703 | `refuseExistingExport` and `writeExportFile` check and create the file that `vault export --out` names. Choosing where the export lands is the point of the flag. The `vault` family is refused to the operator role and to every session role (`core/vault/vaultcmd/family.go`, `Family`), so only the owner role reaches it. `ExportFile` is called only from the local CLI, so the path always comes from whoever types the command at the host. The file is created exclusively so an existing path is never overwritten. The taint analysis finds a path there only on some runs. Only G703 is excluded for this file. |
| `core/internal/agent/agent.go`, `store.go`, `selftools.go` | gosec G204, G304, G703 | These files read and write files under the agent home and the worktree, and under constant file names. The agent home is `<store root>/<name>`, and the store checks the name with `validateName` on each lookup, such as `Get` and `SkillsBudget`. |
| `core/internal/rtk/rtk.go`, `core/internal/rtk/condense.go`, `core/internal/rtk/rules.go` | gosec G204, G304 | `rtk.go` runs the rtk binary that `exec.LookPath` finds, with the fixed `pipe -f <filter>` arguments and no shell, and reads the Claude settings and the version output. `condense.go` runs the argv of the agent's command, after its allowlist check, with no shell, and reads the complete output that it has just written. `rules.go` reads the Claude settings files at the paths `SettingsPaths` gives: the operator's `~/.claude/settings.json` and the session project's `.claude/` files. |

## Context resend on change

The switch, its default and its risks, next to the other reductions, are in [Context tokens](context.md#1-resend-a-block-only-when-it-changed).

Each turn, the bridge prepends a context block to the user message: memory recall,
skills, delegation, capabilities, identity and self tools. A backend that keeps its own
history still has a block sent on an earlier turn in front of the model. With the switch
on, a block whose content has not changed since it was last sent in the same session is
left out of the next prompt.

The switch is off by default. The first setting that is present wins:

1. `<home>/context-delta` in the agent home, holding `on` or `off` (or `1`, `true`, `yes`,
   `0`, `false`, `no`). A file that is absent or empty leaves the next setting in force. A
   file holding any other value is read as off, with a warning that names the file.
2. `HERRSCHER_CONTEXT_DELTA`, with the same spellings. Unset or empty leaves the next
   setting in force. Another value is read as off: the daemon starts, warns once naming
   the variable, and `herrscher health` lists it.
3. `contextDelta.enabled` in `config.json`, `true` or `false`. Omitted means off. Any other
   value is read as off, with a warning at start that names the key and the value.

The keys are written in the sample `config.json` that `herrscher config` prints, next to
`contextLimits`, so an operator finds them where the other settings are. An unparsable
`config.json` stops a bridge session from starting, switches included, as it does on
master. The switch does not change that.

### Before you turn it on

The limit below was accepted in review 4 of #328. Read it before turning the switch on:

- A compaction the bridge itself signals (`compactwire.EventRequest`) always forces a full
  resend on the next turn: the route through `turnRouter.route` ends in `ledger.reset`.
- Only a vendor compaction the stream does not signal is exposed. The turn during which the
  vendor compacts sends only the changed blocks, and the fall is seen on the next usage
  report. A block the vendor dropped can be missing from that one prompt.
- A subagent's usage can cause one extra full resend, or hide a real fall until the next
  reset. See [Subagent usage](#subagent-usage). The fix is the parent-only filter, which
  waits for the contracts lot of #209.

### Delta effective only with usage reports

The delta applies to a session only once its backend has reported input tokens during that
session: a `usage` event with `InTokens` above zero. Until that first report, and for every
backend that never reports input usage, each turn sends the full context. A backend that
never reports usage therefore never gets a delta, whatever the switch says.

| Backend | Keeps its own history | Delta effective |
|---|---|---|
| claude | yes | only with usage reports |
| codex (v0.11.1) | yes | no, it reports no input usage today: every turn is full |
| cursor (v0.9.1) | yes | no, it reports no input usage today: every turn is full |

A bridge process serves one session on one backend, so there is no backend switch inside
a process to reset for: the ledger is per bridge process and starts empty with it.

### Where each backend places the context

`contracts.Prompt.Context` is prepended to the current user message in every backend, so
it sits after the history, never before it. No backend places it before the history, so
nothing is moved into `CLAUDE.md` or `AGENTS.md`: the earlier turns stay byte-identical,
and only the current message grows.

| Backend | Where the context lands | Keeps its own history | Source |
|---|---|---|---|
| claude | `withContext` in the stream path, fenced as `<memory data-only="true">` | yes, resumable session | `claude-backend` `stream.go` (`withContext`, `turnContent`), `stream_responder.go` (`ResumeToken`) |
| codex | `withContext` before the turn content | yes | `codex-backend` `prompt.go`, `stream.go` (`ResumeToken`) |
| cursor | `withContext` in the stream and one-shot paths | yes | `cursor-backend` `stream.go`, `backend.go`, `ResumeToken` |
| grok | `withContext` in `runTurn` | yes | `grok-backend` `prompt.go`, `backend.go` (`ResumeToken`) |
| antigravity | `withContext` in the turn | yes | `antigravity-backend` `backend.go` (`ResumeToken`) |
| pixellab | does not read `Prompt.Context` | n/a | `pixellab-backend` |

Sources are the module versions pinned in `go.mod` at the time of writing.

### What counts as history kept

A backend keeps history for this feature when it implements `backend.ResumeAware`. That
signal is a proxy: the bridge cannot see the vendor's history, only the token. The ledger
does not check the token before it reads the backend as keeping history: a turn that
leaves the token empty resets the ledger, so the next turn sends the full context. The
explicit capability flag (`KeepsHistory`) comes from the contracts lot of #209.

### Digests and reset triggers

The ledger keeps one sha256 digest per block, per session. Once the input has been reported,
a block is sent only when its digest differs from the one sent last. The full context goes
out again when one of these happens first:

- the session incarnation changed (`Event.SessionIncarnation`);
- the vendor resume token changed, or was lost after the turn;
- the backend announced a resume notice, or reset its attempt during the turn;
- the turn failed;
- a compaction or a history prune ran (`compactwire.EventRequest`, `historywire.EventPrune`);
- the turn is a slash command (`/...`, after leading spaces): the backend sends a slash
  turn's text without the context, so the model holds nothing new from it;
- the input size reported by a `usage` event fell below three quarters of the one before
  it, which is what a compaction looks like from the stream.

Nothing else resets the ledger. The size of the input alone never forces a full resend: as
the input grows toward the vendor's compaction point, the bridge keeps sending only the
blocks that changed.

A turn without a session incarnation, and every one-shot path, always sends everything.
A reset that lands while a turn is in flight is not committed, so a stale digest is never
stored. The ledger is guarded by a mutex, since a backend may call its event handler from
another goroutine than the one that runs the turn.

### The three quarters rule

A compaction shows in the stream only as a fall in the reported input. The rule compares
each `usage` input with the one before it, and resets the ledger when the new input is below
three quarters of the old one. The threshold is three quarters because a compaction from
40 000 to 21 000 tokens is a ratio of 0.525: a rule at one half would miss it. A small
wobble is ignored: 60 000 then 55 000 is a ratio of 0.92 and resends nothing. The rule is a
heuristic that sees a compaction only after the turn in which it happened.

### Vendor compaction: what is covered and what is not

The claude backend (v0.19.1) does not relay the `compact_boundary` system message to the
bridge: its parser keeps only the `init` and `api_retry` subtypes. So a compaction the
vendor runs on its own is seen only through the `usage` events, by the rule above. The turn
during which the vendor compacts sends only the changed blocks, and the full context goes
out on the turn after the fall is seen. A block the vendor dropped can therefore be missing
from the prompt for that one turn, and the model may answer without it. This is the reason
the switch stays off by default. A contracts event for vendor compaction and the explicit
omitted flag belong to the contracts lot of #209; when they land, they become extra
triggers, not replacements.

### Subagent usage

A subagent's `usage` event is read as the session's own. The contract carries no parent
marker on `usage`, and the claude backend (v0.19.1) does not decode one, so the bridge
cannot tell the two apart. Whether a subagent's usage reaches the bridge depends on the
claude stream, and that has not been verified. When it does, two effects follow:

- a smaller subagent input can trip the three quarters rule, which costs one extra full
  resend;
- a subagent input close to the parent's can hide a real fall. When the last value seen is
  the subagent's, a parent compaction that leaves the input above three quarters of that
  value goes unnoticed, and the full resend waits for another reset.

The second effect is a missed resend, not only an extra one. The fix belongs to the
contracts lot of #209: a parent marker on `usage`, decoded by claude-backend, then a
parent-only filter in the bridge after the bump.

### `/context`

An omitted block is still in the model's window, so `/context` reports its full estimated
size, not 0: the sizes add up to what the vendor's gauge counts. The bridge does not tell
the operator per turn that a block was left out; that needs the explicit omitted flag of
the contracts lot.

## Also

Cross-backend skills, where one `SKILL.md` works on every backend. The playbooks
come from the plugins in the build and are installed into `~/.claude/skills`,
kept current, because a playbook is instructions and a stale one is the agent
following last release's rules. A copy still bytewise the one we wrote is
replaced when the shipped text changes, and removed when no build ships it any
more. A copy you edited is left alone and named at startup, so you learn the
rewrite is not in effect instead of finding your version gone. See
[Cross-backend skills](skills.md).

And per-node memory budgets, in [Budgets](budgets.md).

Each settled turn can also be exported to an OpenTelemetry collector, following the GenAI
semantic conventions. The export is off unless an endpoint is configured or the
`telemetry.enabled` key allows it; see [Turn telemetry](env.md#turn-telemetry-opentelemetry).

