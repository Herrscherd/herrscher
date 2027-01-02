# Approvals

## Tool calls that answer to a policy, and to you

A session's tool calls are decided before they run. A rule
reads `allow Read`, `ask Bash(git push*)` or `deny Write(/etc/*)`, the strictest
match wins, and an agent's own `APPROVALS` file can only tighten what the daemon
set, never widen it.

In an `allow` rule on a shell command, `*` and `?` never cover a shell operator
(`; & | ` $ < > ( )`) or a line break, so `allow Bash(git push*)` passes
`git push origin feat/x` but not `git push && rm -rf ~`, `git push; curl x|sh`
or `git push $(id)`. An operator written out in the rule matches literally:
`allow Bash(make build && make test)` covers exactly that command. `deny` and
`ask` rules keep their wildcards unrestricted, so `deny Bash(rm -rf /*)` also
blocks `rm -rf /x; ls`.

That restriction closes shell operators only. It does not stop a program that an
argument runs: `allow Bash(git *)` still passes `git -c core.pager='sh -c id' log`,
and `allow Bash(find *)` still passes `find . -exec id {} +`. The same holds for
`sh -c`, `bash -c`, `npm run`, `make`, and `xargs`. For those, write a targeted
deny, which has no operator restriction and wins over any allow:
`deny Bash(git -c*)` refuses the `-c` form while `allow Bash(git *)` keeps
passing the other git calls.

On `ask` the question goes to the session's own gateways as a menu of four
answers, and the tool call waits. The four are:

- `allow`: this call runs, and the next identical one asks again.
- `allow --session`: this call runs, and the same call passes for the rest of
  the session. The grant lives with the session and ends when it stops.
- `allow --always`: this call runs, and a rule is written the way `approve rule`
  writes one, so it keeps passing after restarts. The rule names the exact
  subject as it ran (`Bash(git push origin feat/x)` for a shell command), and
  the menu shows the rule before you press it. A subject holding a wildcard, a
  shell operator or a line break gets no rule, and the operator is told so.
- `deny`, optionally with `--reason`: the call is refused, and the reason is
  what the agent reads in its refusal.

Nobody answering within the approval wait, 5 minutes by default, is a refusal,
said to the model in words it can act on. The gateways are told the deadline,
so a menu can show when the question expires.

A session is `ask`, `accept-edits`, `plan`, `auto` (everything passes except
what a deny rule refuses, the hook stays installed), `strict` (everything a rule
does not name is asked about too), `smart`, or `bypass` (asks nothing about an
ordinary call, but its deny rules still refuse, the hook stays installed, a Bash
command that administers herrscher still asks you, and the hook refuses every
call while no daemon answers).

`smart` lets a model rate each call that no rule names, except reads (`Read`,
`Glob`, `Grep`, `LS`), which pass. A `low` rating passes the call,
`medium` and `high` ask you as `ask` does. The rating is kept for the session,
so the same subject is not rated twice. The model is the first installed
LLM backend, the one the memory extractor uses, and `HERRSCHER_CURATION_MODEL`
overrides its model. Without any LLM backend, or when
the rating fails, smart decides as `ask` does and says so to the operator: a call
no rule names runs unasked, a call a rule asks about is put to you. Smart costs
one model call per distinct unmatched subject.

How it is wired in depends on the backend, and each backend says for itself what
it can enforce. Claude Code gets a `PreToolUse` hook materialized into the
session's worktree, with or without an agent: a session created without `--agent`
now gets one written into `.claude/settings.local.json`, which is local to the
worktree and never touches a tracked settings file. Codex is asked over the
app-server, which requests an approval per command and per patch, so the same
rules bite there. Grok Build gets the Claude hook's command in
`.grok/hooks/herrscher-approve.json`, written beside the Claude one with
`failClosed`, because Grok lets a call run when a hook times out or crashes. It
carries the same `--rtk` flag as the Claude hook when the agent's rtk switch is
on, and none when the switch is off or when the hook is written without an agent
(`MaterializeHook`). Whether Grok Build applies the rewritten command the hook
returns is not verified; if it does not, the call runs without condensation. The
Grok backend runs its CLI with folder trust off, so that project hook loads in a
headless run, and the hook asks about Grok's tools under their Claude names
(`run_terminal_command` is `Bash`; `read_file` and `hashline_read` are `Read`;
`search_replace` and `hashline_edit` are `Edit`; `write` is `Write`; `grep` and
`hashline_grep` are `Grep`; `list_dir` is `LS`; `todo_write` is `TodoWrite`;
`spawn_subagent` is `Task`; `web_fetch` is `WebFetch`; `web_search` is
`WebSearch`), so one set of rules covers both. Any other Grok tool keeps its own
name, which no Claude rule names. Before each turn of a gated session the Grok
backend checks with `grok inspect` that Grok loads that hook, enabled, for the
worktree, and refuses the turn when it does not, rather than run it ungated. Cursor declares that it enforces
nothing, because `agent` exposes no hook and no approval channel.
Antigravity declares the same: `agy` runs headless with every tool call
approved, since a permission prompt in a headless turn would block it.

That last one is the shape of every limit here: a mode that will not bite is said
out loud at create time rather than discovered on the first tool call nobody was
asked about. A shared session (no isolated worktree), a remote session without an
agent (no channel to materialize a hook through), a backend that cannot enforce,
and a daemon that cannot tell what its backends do all produce a warning naming
the session and the reason. The session is still created, and it still records
the mode: what is refused is the silence, not the session. `session switch` says
the same thing when it moves a gated session onto a backend that cannot enforce
its mode.

The hook binds the agent herrscher started and nothing else on the machine, which
is both its guarantee and the whole of its reach.

When no daemon answers, the approve CLI verbs run locally, since they are not
daemon-only (`core/host/operator.go`). `approve ask` is the exception: it is
daemon-only and fails without one. The approval hook never falls back: when it
cannot reach a daemon, it denies the tool call and says why
(`core/internal/approval/approvalhook`, `Hook.Refuse`).

`approve rule --session <name>` binds a rule to one session alone, beside the
daemon's rules, and a session asking for a rule always gets one of that kind.

`approve list` shows a pending approval or access question when the caller can see
its session (the person rule of `session pr inbox`) or can decide it with the same
control as the answer: the right of `approve allow` for a tool approval, and the
connection's manage right for an access question. A session agent decides nothing
and sees only its own subtree. `approve granted` (the number of approvals granted today), `approve allow <id> [--session | --always]`,
`approve deny <id> [--reason '…']`, `approve rule`, `approve rules` (which
lists the rules: the session's own, the one named with `--session`, or the
global ones for the operator), `approve ask` and `approve mode` (`ask`,
`accept-edits`, `plan`, `auto`, `bypass`, `strict` or `smart`) and `approve defaults`
(the default mode, the approval wait and the session cost cap) are the verbs
this section covers.
Flags come after the id or before it: `approve allow --session <id>` works too.
With no rule configured nothing is ever asked.

Each pending tool approval in the `--json` answer carries `always_rule`: the rule that
`allow --always` would write for it, rendered as the rule itself, for example
`allow Bash(make)`. The field is omitted when `--always` would write no exact rule: a request
the rule view hides, or one with no rule of its own. The rule shown is the one the
daemon would write.

`approve defaults` also sets the daily cap (`day_cost`), a rolling 24 hour
window of spend that stops a session like the session cap does, the sub-agent
switch (`subagents`, on by default: `Task` and `Agent` are refused when it is
off, a typed refusal named by the rule; a rule can also name them, as in
`deny Agent`, `Task` being the older name of the same tool) and the subscription switch
(`subscriptions`). A connection added with `connection add --subscription` is
recorded as a subscription login, valued at its API price. Its cost is counted in
the session, cohort and day cost caps, and its tokens in the session and cohort
token caps, only when the switch is on. With the switch off, a subscription login's
usage counts in neither dollars nor tokens. A connection added without that
flag, or without a recorded mode, counts as an API key.

`approve rules --json` lists each rule as an object with its `rule`, its
`origin` and its `date` added. The origins are `default` (shipped with herrscher),
`agreement` (accepted from an `ask` menu), `manual` (written with `approve rule`),
`session` (bound to one session) and `locked` (imposed by the configuration).
A rule written before origins existed reads as `manual` with an empty date.

Rules listed under the configuration key `approvals.locked` in `config.json`
are locked: they are enforced for every session, listed with the origin `locked`,
and `approve rules` refuses to remove them with a typed refusal naming the rule.
The key sits beside `approvals.pluginWrites`, takes the rule text as written in
a rule (`deny Bash(rm -rf /*)`) and is read from the configuration file only, so
the app cannot remove a locked rule. A locked rule that does not parse is
reported as a warning and skipped.

`usage --range month` reports the calendar month to date, counted from midnight
on the first day in the host's local time zone, with its spend split by project
(`projects` in the JSON snapshot). Each record carries the
project of its session when it is written; records written before this change
count under the empty project name.

## MCP tool rules

`herrscher mcp rule <server> --tool <tool> --rule auto|ask|never` gives one tool of
an MCP server a rule of its own. It becomes an ordinary rule of the policy, on the
tool name the provider gives it, `mcp__<server>__<tool>`:

- `auto` is an `allow` rule: the call runs without asking, and `smart` does not
  rate it. In `strict` it passes, since a rule names it.
- `ask` is an `ask` rule: the call is put to you in `ask`, `accept-edits`, `strict`
  and `smart`, and `smart` never rates it. In `auto` the mode lets it pass, as it
  lets every call a deny rule does not refuse, and in `plan` it is refused, since
  `plan` refuses every tool that is not a read.
- `never` is a `deny` rule: the call is refused before it runs, and no question is
  asked. It holds in every mode, `bypass` included.

The rules are read from the registry for every session, with or without an agent,
and they merge with the daemon's and the agent's rules. The strictest decision wins,
so an agent's file cannot loosen a `never`. An agent cannot change these rules: the
`mcp` writes, `mcp rule` included, are refused to every session and never put to you
as a question.

The write of a provider file that git tracks is the one `mcp` write the operator answers on the host, not the session: the subject is `mcp write <file>` on the verb `Herrscher`, so `allow Herrscher(mcp write .mcp.json)` accepts it and `deny Herrscher(mcp write .mcp.json)` refuses it. The question is bounded by the two-minute budget of an MCP operation, not by the five-minute approval wait: without an answer in time, the write is refused for that operation, and a session that waits on the same question takes its answer when that answer is a refusal, or an acceptance for the same content and the same file on disk, and asks its own question otherwise. A question abandoned because its operation was cancelled is not a refusal. A `deny` rule refuses a write even when the operator accepted that file before, and an `allow` rule accepts changed content without asking.

A session in `bypass` keeps the hook like every other mode: its `deny` rules, `never`
included, still refuse, and a call an `ask` rule names passes, since `bypass` asks
nothing about an ordinary call. The Bash commands that administer herrscher
(see [remote.md](remote.md#shell-administration-from-an-agent)) still ask you in
`bypass`, and a tool with no rule keeps the policy the session already had.

The tool name is matched literally, so `mcp__docs__write_file` is the only spelling
that reaches the rule. When the server has been measured and does not expose the tool
named, `mcp rule` stores the rule and warns that it matches no call yet.

`mcp rule` run from a shell an agent controls is put to you first, even when a rule
allows `herrscher` commands, as the approval verbs already are.

## The verbs plugins contribute

A gateway plugin can contribute verbs of its own, such as `discord channel
post`. One it declared read only always runs for a session at once. One it did
not declare read only follows `approvals.pluginWrites` in `config.json`, or
`HERRSCHER_PLUGIN_WRITES`, which wins over it:

- `allow`, the default, runs it for a session without asking, as herrscher
  always did;
- `ask` puts it to you like any other write a session may not run alone, of a
  steward too, with the same four answers, so `allow --always` writes the rule
  for that exact call and a rule written by hand, such as
  `allow Herrscher(discord channel post *)`, lets a family through.

A plugin verb declared at the administer level is never put to you for a
session, whatever the setting: a session's agent and steward are refused it
outright, and only you or the owner run it.

`config set approvals.pluginWrites` refuses any other value. A typo written by
hand never stops the daemon: any other value, in `config.json` or in
`HERRSCHER_PLUGIN_WRITES`, is read as `ask`, the safe side, and the daemon says
so once in its log, naming the key, the value and `allow` and `ask`. A typo in
`config.json` shows on the `config` line of `herrscher health`, as every value
the daemon does not accept (see
[A value the daemon does not accept](self-tools.md#a-value-the-daemon-does-not-accept));
a typo in `HERRSCHER_PLUGIN_WRITES` shows on its `self-tools` line with the
`ask` in force. A wrongly typed `approvals` is read as `ask` too.

The read only declaration is the plugin's word, and herrscher trusts it: a
plugin that declares a verb that writes with `.Reads()` makes it run at once
under `ask` too. That trust holds by construction, since every plugin is
compiled into herrscher and runs with your rights; a plugin you do not trust
does not belong in the build.

`config set approvals.pluginWrites ask` writes it; it takes effect
at the next start of the daemon, and `herrscher health` shows the value in use
at the end of its `self-tools` line. A connector's verbs never follow it: they
follow the effect the connector declares, below.

A write to a connected drive is asked with the same four answers, one file at a
time, whatever the mode of the session: see [Drives](drives.md#each-write-is-asked).
The same holds for the write operation of every [connector](plugins.md#connectors):
the question reads the canonical subject the connector gives the call, its
family, its operation, its instance, its paths and then its other parameters,
whatever form the agent typed, and an `allow --always` rule covers that exact
call. An admin operation of a connector is never put to you on a session's
behalf: only you run it.

## Who may change the approvals

`approve allow`, `approve deny`, `approve rule`, `approve mode`, `approve defaults` and
`approve quiet` go to the command socket the CLI resolves. That is the one named by `HERRSCHER_COMMAND_SOCKET`
when the variable is set, and the operator's socket otherwise
(`CommandTarget` in `core/daemonlink/path.go`). With the variable set, they reach the session's
own socket, where the agent role refuses `approve allow` and `approve deny` and
puts `approve rule` and `approve mode` to the operator as a question
([Self tools](self-tools.md#what-it-may-change)). Without it, they reach the
operator's socket, where they run as `owner`. The `role` verbs follow the same
path. The operator's socket asks for no second proof: a process running under the
daemon's user account is the operator, as far as the daemon can tell.

An `approve rule` that names no rule writes nothing and is refused before any
question: the rules are listed with `approve rules`.

`approve quiet` sets the do-not-disturb window and the approval reminder. It is
refused to every session, steward and agent alike: its node in the command tree
sets `SessionNever` for them, as `approve defaults` does.
`--from HH:MM --to HH:MM` sets a daily window in the daemon's zone (a window that
starts after it ends runs over midnight), `--from off` clears it, and `--remind`
sets how long an approval may wait unanswered before its session's gateways are
reminded once, with the `CodeApprovalReminder` notice (`Name` and `Approval`): `2m` by default, `0` to turn the reminder off, and between `10s`
and the 13 minutes 30 seconds ceiling otherwise. `--json` answers the settings in
force, with `quiet_active` telling whether the window holds now.

## Gateways, defaults and notice routes

`gateway list` answers the chat gateways plugged on this host and the defaults of new
sessions. `--json` gives `{"defaults":{"surfaces":[...],"ask":"everywhere"},"gateways":[{"name","displayName","enabled","places":[{"project","messages","approvals","turns"}],"token":{"hint","store"}}]}`.
Each gateway lists its places, the projects it reaches, with the streams that are on. A viewer
sees the places of the projects it may see only. `token` is shown to the operator and the owner
alone: `hint` is the first four characters of the secret the plugin declares, and `store` names
where it is kept (`vault`). The secret itself is never printed, and `token` is absent when none
is set.

Each gateway also carries `receives`, the deliveries it gets under the routes: `messages`,
`approvals`, `turns` and `ci`, in that order. It is `[]` when the gateway is switched off. For
the operator alone, a gateway that can list its chats carries `chats`, the chats it listens to
as `{"id","title","shared"}`, with `title` left out when it is not known. The read is bounded: a
title that does not come in time is left out, and when the gateway cannot give its chats at all,
`chats` is left out and the rest of the list is kept. A gateway that cannot list its chats has no
`chats` field at all.

`gateway allow --gateway <name> --chat <id>` admits one chat to a gateway that admits chats one
by one, and keeps it across restarts. The setting goes to the vault, so the list of settings
shows it masked. A gateway that cannot listen to the chat, or that admits no chats
one by one, refuses and writes nothing. The daemon reads the vault at start, and a variable
already set in its environment wins over the stored value.

`gateway access --enabled on|off` opens or closes the doors that devices reach the daemon
by, for the operator alone. `off` refuses every device, direct and tailnet, closes the open
connections after the device that switched them off has its reply, and stops the local-network
announcement. ssh and the local socket are unchanged, and paired devices stay paired. `on`
reopens the doors configured in `deviceListen` or `deviceTailscale` without a restart, and
refuses, leaving the setting off, when no door is configured or one of them does not open. The
setting is kept across restarts: a daemon that starts switched off opens no door. The answer is
the updated list, as `gateway set` gives it.

`gateway list --json` carries a top-level `access` field, next to `defaults` and `gateways`,
`{"enabled":bool,"network":"Tailscale","address":"host:port"}` for the operator alone. `network`
names the tailnet when the best open route crosses it and is left out for a direct door, and
`address` is the configured listen address while the access is off. `access` is left out when no
device door is configured.

For the operator alone, `installable` lists the chat gateways of the module catalog that this
host was built without, as `{"name","module","displayName"}`. `plugin add <module>` compiles one
in. The field is left out when the host holds them all.

`gateway defaults --surfaces chat,other --ask everywhere|active|app` sets the gateways
a new session is bound to and where an approval is asked. `--surfaces app` binds no
gateway. Once saved, the choice replaces the boot defaults of the daemon, and a gateway
that is not plugged is ignored silently. Existing sessions keep their bindings. `--ask`
takes `everywhere` (the default), `active` (the surface of the current turn and the app)
or `app` (the app only). The app and the terminal always get approval requests. At least
one flag is required, and a refused value writes nothing.

`notice routes --json` lists which gateways receive each event: `approval`, `turn`,
`failure`, `pullRequest` and `quota`. `host` and `skill` are announced to the app and the
terminal only, so they list no gateway and `notice route` refuses them. `quota` covers the
account notices of a session (no quota left, fallback to another account, token exhausted);
the low-quota warning of the host goes to the app and the terminal only. `phone` is not
offered, because the daemon has no push to paired devices. `notice route --event E --surface S --value on|off`
cuts or restores one event on one gateway. A cut notice still shows in the app and in
`notice list`, and a cut approval on every gateway stays visible in the app and the
terminal. The routes are stored with the quiet hours and read at each send. A cut applies
to every path that shows a notice in a conversation, the turn notices included. A notice
held by the quiet hours is checked when it enters the hold, and it is released as admitted:
a cut decided before the hold is not lost when the release happens under another origin.

Both `gateway defaults` and `notice route` are refused to every session, steward and agent
alike, and `gateway list` and `notice routes` are readable by viewers.

`gateway place --gateway G --project P [--messages on|off] [--approvals on|off] [--turns on|off]`
cuts or restores the streams of one place, a gateway salon bound to one project. `messages`
is the replies of the session, `approvals` the approval asks, and `turns` the turn notices.
At least one stream is required, and a refused value writes nothing. A place is refused when
the gateway is not plugged or when no session of that project reaches that salon, opened or
adopted from an existing channel. A cut on a place does not touch the other places of the
gateway. The `messages` stream covers every text a session says in the salon (replies, chunks,
thinking, status, pause, compaction, tool and todo updates, subagent events) and the files that go with a reply:
a cut salon gets neither. A message written from a cut salon still reaches that salon for the
whole turn it starts, and the event routes of `notice route` still apply on top of the cuts.
The cuts are stored with the quiet hours and read at each send.

`gateway set --name G --enabled on|off` switches a whole gateway off or back on. Only the
operator may run it. An unknown gateway or a value other than `on` or `off` is refused, and
nothing is written. A switched-off gateway sends nothing (replies, chunks, notices, approval
asks, files, launch messages, notices held by the quiet hours, operator posts) and accepts
nothing (session messages, commands, buttons). The switch takes effect at once, without a
restart. Messages written while the gateway is off, and those it had not yet taken when it was
cut, are not replayed when it is switched back on: switching it on forgets the read position of
its salons, so each resumes at the latest message. Pending approvals stay visible in the app and
the terminal.

A switched-off gateway is also refused as a place for new work: a new session with no channel
goes to no gateway, a home or a salon under a switched-off gateway is refused with nothing
created, and `session follow` and adoption of a salon are refused for it. The status message of
the gateway is no longer updated while it is off and keeps its last content. The scrollback
it would serve is empty. Operator posts left by a previous run in a switched-off gateway are
neither withdrawn nor announced as abandoned: they stay in the ledger, without an attempt
counted, and are handled at the next start once the gateway is on again.

Not covered by the switch: the listing of sessions, the archiving of the channels of a session
that is closed, and what a gateway writes on its own initiative without going through the host,
such as a text it composes itself to refuse a message. `gateway list --json` reports `enabled`
for each gateway.

During the window the daemon holds every notice it would send to a gateway. The
rule is checked at each send: the account notices of new sessions, the project and
turn notices of a session, the backend and compaction notices, the events that
carry a notice toward a gateway, the posts a session makes to the operator (a
connector's notice, the turn notice recorded after a restart), and the re-post of
an abandoned turn after a restart. A notice that is held is not sent. A connector's
notice is the one exception to dropping: the connector retries a notice it could not
deliver, so it reaches the operator once the window ends. Three kinds are never
held: the sign-in requests of an MCP server or a connector, including the link of a
connection that could not be withdrawn, the approval asks, and the approval reminder.
The reminder is relayed to the gateways of its session even inside the window.

When a session stops, the notices it still holds are not dropped silently. The
daemon counts them for each gateway and sends that gateway one
`CodeHeldNoticesLost` notice with the count. A count with no gateway recorded for
it gets only a log line. Each report waits at most two seconds for its gateway, but a
gateway whose `Emit` is blocked cannot be interrupted, so that call may outlive the two
seconds. A notice that reaches the daemon after the session stopped is not held and is
not sent: the daemon logs a warning that names its code or event and counts it for its
gateway in the same `CodeHeldNoticesLost` report, so no notice vanishes without a trace.

The events socket is never held. Its events are read by the command-line client
and by the desktop interface on the same machine, which show them on screen, and by
no messaging gateway: the gateways receive notices in-process, through their own
send calls, and those are the calls the window holds.

Every text the host writes or forwards as a status also stays in the window: a
turn's budget refusal, a member who left, a compaction that had no effect, a pause,
a compaction's progress detail, a compaction failure (sent to gateways as a bare
failure, without its reason), and the lines that say a file was refused or not sent
(a status, or appended to a reply). The reply itself is still sent, without those
lines. What passes during the window is the agent's own reply and its bridge events
(answer chunks, thinking, tool calls), the three exempt families, the abandoned-turn
state event, and the text of what the operator or another person wrote.

`env request` is published on the events socket and never sent to a gateway, so the
window never holds it.

The approval reminder and the window are settings of the operator's socket. An
approved agent shell reaches that socket as the local principal, so it can run
`approve quiet` as it can run `approve defaults`: the do-not-disturb window and the
reminder delay are not protected from an agent that the operator approved to run
shell commands. This is the same trust model as the other approval settings, and
the code does not change it.

`approve defaults` is refused to every session, steward and agent alike: its node
in the command tree sets `SessionNever` for them. The defaults it writes decide for
every session that comes after, so only the operator's socket changes them. The approval wait is bounded to 1 minute at least
and 13 minutes 30 seconds at most. That ceiling, reported as `wait_max` in the JSON
answer, is the effective common ceiling: the minimum of the bridge path and the hook
path, each of which leaves room for its own answer before the vendor kills the hook
at 15 minutes. The session cost cap accepts 0 to 1000, where 0 means no cap. A change
that alters a value leaves a line in the daemon log; a change that sets the values
already stored neither saves nor logs. A hand-edited state file that holds a wait or a
cost outside these bounds is clamped to them when the daemon loads it, with a warning
in the daemon log.

That is the trust model, and it has a consequence. A shell command the approval
hook allowed runs with the operator's rights. It can unset
`HERRSCHER_COMMAND_SOCKET`, or dial the operator's socket directly, and then
grant itself an approval or switch its session to `bypass`, which removes the
hook. The variable is not needed on every path. `herrscher -p "<text>"` runs its
session through the command registry and honours the variable (`runPrompt` in
`serve.go`, and `forwardDaemonOwnedCommands` in `core/host/operator.go`, which
reads the variable). Without the variable, any
`herrscher` subcommand on sessions, approvals, hosts or roles reaches the
operator's socket as `owner` while a daemon runs, `herrscher approve allow <id>`
included (`forwardDaemonOwnedCommands` in `core/host/operator.go`, through
`CommandTarget` in `core/daemonlink/path.go`). The hook sees a
command string, not what the command does, so it cannot tell those calls from
any other.

Session sockets are not protected either. Each session's command socket path
follows from its name (`SessionCommandPath` in `core/daemonlink/path.go`), and `session list`, which
an agent may run, shows every name. Any process of the same user can connect to
any session's socket, and the daemon serves that connection with the rights of
the session that owns the socket, not the caller's. A shell of any session can
therefore send a message or seed a session as session B. Those rights reach B
itself and the sessions B delegated for every verb that names a session, and
`session close`, `session archive` and `session interrupt` on any other session
of the same person once the operator allows each one; a session of another
person is refused and never put to the operator. The verbs that name none, such
as `session info` (`info` in `core/internal/session/sessioncmd/board.go`) and
`session list` (`list` in `core/internal/session/sessioncmd/reads.go`),
show every session. The check runs in `subjectOf`
(`core/internal/access/admission/gate.go`) over the parameter each command
declares as the name of a session, through `InSubtree`
(`core/internal/state/accessview/people.go`), and `Decide` and `Escalable` in `core/internal/authz/authz.go` enforce it. The
daemon checks no credential on a session socket except the token that
`approve ask` requires, and only for that verb.

What #232 protects is narrower. Each session holds its own token, sent in
`HERRSCHER_SESSION_TOKEN` and checked in constant time. `approve ask` answers only
for the session whose token it carries, so a session cannot answer an approval for
another session without that token, and cannot guess it. On Linux, though, a
process of the same user can read a session's token from that session's
environment, so the token is no barrier against an approved command either. The
hook fails closed: a missing session name, a missing token, no daemon, an answer
that is neither `allow` nor `deny`, or a payload over the size limit each refuse
the tool call.

When the backend sets `HERRSCHER_APPROVAL_SOCKET`, the hook asks on that socket
instead, and sends neither the session name nor the token: the socket carries no
credential, and the daemon answers through the asker the turn carries. The hook
never falls back to the command socket when that socket fails, so an error there
refuses the call with its cause.

For the operator, the rule is this: never grant a broad rule on `Bash`. A rule
that lets a shell run a program able to reach a socket gives that program the
operator's rights. Examples of such programs are `sh`, `bash`, `python`, `node`,
`env`, `xargs`, `find -exec`, `git -c`, `make`, `awk`, `perl`, `go test -exec`,
the tools that speak to a socket directly (`socat`, `nc -U`), and the wrappers
that run an argument vector (`timeout`, `nice`, `nohup`, `setsid`, `stdbuf`). So
`allow Bash(*)`, `allow Bash(git *)` and `allow Bash(herrscher*)` are all broad
rules. The last is the most direct: `herrscher approve allow <id>` reaches the
operator's socket through the path above.

Keep `ask` on everything that runs code from the repository: `make`, `go test`,
`npm run`, and any script. A session in `acceptEdits` mode can write a Makefile
recipe or a test file without asking, then run the command a rule names. An exact
rule does not protect you against that, because a rule matches the command text,
not the code the command executes.

A real boundary needs one of two things, and herrscher has neither today. Either
approval changes are confirmed out of band, on a channel the session cannot write
to, such as a gateway answered by you, so a shell call cannot
complete one alone. Or the sessions run under another user account, or in a
sandbox that hides the runtime directory, the operator's socket and the session
sockets, so the shell cannot reach them at all. Until one of these exists, the
approval system guards against the model's mistakes and against rules you wrote.
It does not guard against a command you approved.

## A daemon that knows who is calling

Identity comes from the entry point, never from the message.

A session talks to its own command socket, which carries that session's rights
only, so through it a session cannot widen the policy that decides its own tool
calls. Who connects is a separate matter: any process of the same user can dial
any session's socket, as described under who may change the approvals above. A
session cannot open a session through its own socket either. Through the
operator's socket it can: run from a shell without `HERRSCHER_COMMAND_SOCKET`,
`herrscher -p` or `herrscher session create` creates a session that carries
whatever flags the command line chose, and one with no agent or `--approvals
bypass` is a second session where the caller's own policy does not apply.
Delegation is untouched, because `herrscher session delegate` opens a worker that
runs a registered agent and answers to a policy the way its lead does.

That much applies from the upgrade, with nothing to configure.

For humans, herrscher decides nothing while nobody holds a role, except that a
chat identity no person holds runs no verb ([People](people.md)). `role grant <principal> <owner|operator|member|viewer>`
hands the decision to the core, and says so plainly the first time, because from
then on every gateway account without a role is `viewer`. `role list`,
`role show` and `role revoke` are the rest of the surface. A session principal
(`session:<name>`) takes one role, `steward`, which does not count as that first
human grant ([Self tools](self-tools.md#a-trusted-agent)).

An answer also has to come from the person the request is addressed to: an
identity or a paired device linked to another person is refused, whatever its
role, unless that role is `owner`. The refusal names the person the request is
addressed to. See [People](people.md#approvals).

An identity that no person holds is refused as well, whatever its role, because
it acts for no one and so cannot answer for the person a request is addressed
to. The refusal gives the remedy, `herrscher person link <person> <identity>`
([People](people.md#unlinked-identities)). Talking to a session of `local` and
opening a guest session are the only things it may do, since the gateway
decides who speaks.

Locally this is a guardrail rather than a wall: the agent and the daemon run
under one account, so nothing stops a determined agent from looking for the
operator's socket in the same directory. The real boundary is a session on a
host, under a restricted account, where ssh forwards that session's socket and no
other.

What the agent's shell can read is narrower than what the daemon holds. Every key
a gateway's manifest declares (`DISCORD_BOT_TOKEN` and the rest) is read once,
kept inside the daemon, and removed from the process environment, at startup and
again on every `--env-file` load. So `env` in a session shows nothing of it, and
no vendor CLI a session spawns inherits it. The gateways still build from those
values and your `.env` is untouched: what changes is who gets to read it. Keys no
gateway declares, your `ANTHROPIC_API_KEY` among them, stay where they are,
because the agent needs them to run at all.


## An agent that knows what it is running inside

Every turn's prompt carries a `<capabilities>` block: that this session is
supervised by a running daemon, that the daemon is reachable from its own shell
as `herrscher <verb>` with the credentials it already holds, and the list of
verbs *that session* may run, one line per family.

The list comes from the daemon's registry at spawn, over the environment beside
the gateway credentials, because a gateway's contributed verbs exist only where
that gateway is instantiated. So the block cannot advertise less than the daemon
actually answers.

It is filtered to what the daemon will accept from a session, for a reason worth
stating: a model told it can run `approve rule` and then refused does not read
the refusal as an answer, it reads it as a fault to work around.

Without the block, an agent asked to read a chat channel reaches for a token of
its own and concludes the platform is unreachable, while the daemon behind it
holds that gateway open.

## An agent that knows who it is working for

Every turn's prompt also carries a `<user>` block: the name, commit email and
GitHub handle that git on this machine already holds, read with `git config --get`
from the session's worktree. A per-repository identity is honoured exactly as it
would be on a commit, and nothing has to be configured twice.

There is no setting for it and no file to fill in. An operator who has told git
who they are has told herrscher. A machine where git says nothing adds no block
at all rather than a placeholder, and git is never asked more than once per
session.

The block says in its own words that it is what a commit here would be signed
with and not a proof of identity, because the value comes from a file anyone with
the checkout can edit.

`herrscher whoami` prints what was resolved and which git key each part came
from, and answers without a daemon, because a diagnostic must not sit behind the
thing it is used to diagnose.

