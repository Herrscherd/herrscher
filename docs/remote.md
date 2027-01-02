# Remote sessions

## Sessions that run on another machine

```bash
herrscher host add build1 --ssh me@build1 --workspace /srv/work
herrscher session create --name x --host build1
```

The whole session lives over there: its worktree, its agent files, its backend
process. An agent can carry a default host, so a fleet member always lands on the
machine its work belongs to.

Registering provisions. Herrscher reads the target's platform, cross-compiles a
binary for it, copies it into `~/.herrscher/bin`, and records the version it put
there. There is nothing to install by hand and nothing to keep in step.

The daemon stays the only one holding state, and the remote side is a runner
rather than a second daemon. The session's control socket and this daemon's
command socket are forwarded back over the same ssh connection, so the bridge
over there dials a unix socket exactly as it does here, and `herrscher <verb>` in
the agent's own shell reaches the daemon that started it. Each session forwards
its own path and each launch owns its connection, so a second session on the same
host cannot take the first one's socket away.

Every socket lives in the per-user directory on the remote machine too. The daemon
resolves that directory over ssh once per host, with the same rule as locally
(`/run/user/<uid>/herrscher` when the systemd user session provides it,
`/tmp/herrscher-<uid>` otherwise), and creates it with mode 0700 if it is missing.

Three refusals replace a blind start: a host that was never provisioned, a host
running a different build than this daemon would ship, and `--clone` combined
with `--host`, since the forge client runs here and would clone onto the wrong
machine. `host check build1` says in four lines whether ssh, the binary, the
workspace and git are there.

### Pinning the host key

`host add` does not trust a machine on first contact. Without `--host-key` it
connects once, prints the SHA256 fingerprint of the key the server presented, and
registers nothing:

```bash
herrscher host add build1 --ssh me@build1 --workspace /srv/work
# host key of build1: SHA256:... Check it on the machine itself, then repeat ...
herrscher host add build1 --ssh me@build1 --workspace /srv/work --host-key SHA256:...
```

The fingerprint is checked on the machine itself (`ssh-keygen -lf
/etc/ssh/ssh_host_ed25519_key.pub` there), then passed back with `--host-key`. A
value that does not match what the server presents now registers nothing. Once
confirmed, the key is written to a known_hosts file that only herrscher reads
for this host, under the state directory. Every connection to the host uses it
with `StrictHostKeyChecking=yes`, and the user's own known_hosts is not consulted.
A `KnownHostsCommand` in `~/.ssh/config` is switched off for these connections
too (`-o KnownHostsCommand=none`, OpenSSH 8.5 and later). An ssh older than
OpenSSH 8.5 is refused outright, see [Security baseline](security.md). The scan
that learns a key does not log in: it runs with `PreferredAuthentications=none`
and reads the key during the key exchange, so a server that refuses the login
still gives its key.

A host whose record holds a pinned key but no known_hosts file is refused, with
the instruction to run `host trust` again. It never falls back to the user's own
known_hosts.

`--host-key` takes the fingerprint in the form `SHA256:` followed by the
base64 digest that `host add` prints. Any other form is refused before the
comparison.

A key that later differs from the pinned one blocks the host. The connection
itself is refused, `host check build1` records the key it saw and reports the
change, and `host list` shows the host as blocked. Nothing repairs the pin on its
own. Once the change is verified on the machine, `host trust build1 --host-key
SHA256:...` accepts the new key, and the same command without the flag only shows
the fingerprint, as `host add` does.

### Binary digest

Provisioning records the SHA256 of the herrscher binary it copied to the host, and
checks that the copy matches the staged file before it is ever run. Every
launch of a remote session digests the binary again and refuses to start when it
differs from the record, in addition to the version check at session create.
`host check` reports a binary that changed.

The bridge echoes the call id of each compaction frame. A remote binary whose bridge
does not echo it leaves its compactions waiting out their 10-minute deadline instead of
completing; see the call id paragraph in `docs/context.md`.

Admission and launch treat the failures differently. An ssh that cannot reach the
host is transient: under `--when-full wait` the session keeps waiting for it. A
binary that is missing, a digest tool that fails, a digest that cannot be read
and a changed key are definitive and refuse the session at once, because waiting
does not repair them.

### Projects, session cap and load

A host can restrict what runs on it and how much:

```bash
herrscher host add build1 --ssh me@build1 --workspace /srv/work \
  --host-key SHA256:... --allow-project app,api --max-sessions 4 --when-full wait
herrscher host set build1 --allow-project app
herrscher host set build1 --allow-all-projects
```

An ephemeral host is a machine that is started on demand, for instance a cloud
instance. It takes a start command, run on the daemon's machine without a shell:

```bash
herrscher host add build1 --ssh me@build1 --workspace /srv/work \
  --host-key SHA256:... --allow-all-projects --ephemeral true \
  --start-command "gcloud compute instances start build1"
herrscher host start build1
```

- `--start-command` takes the words of the command, split on blanks. Quotes group
  the words that hold a blank, and a backslash escapes the next character. An
  unclosed quote is refused, and the command is never echoed back. It needs
  `--ephemeral true`, and `--start-command ""` on `host set` clears it.
- `host start` runs the command, then waits for the host to answer for about two
  minutes. It does nothing when the host already answers, and it refuses a second
  start of the same host while one is running. A command that exits with an error
  is reported with its exit code and its output, with the secrets masked.
- `host list --json` marks a host that can be started with `"startable": true`.
  The start command itself never appears in the list. `startseconds` is the duration, in whole
  seconds, of the last start that made the host answer; it is absent until a start is measured.
- `host list --json` gives the local host `"nearimages": true` when the `images` family is mounted on this machine. It is absent otherwise.

- `host add` needs a project choice: `--allow-project` with the projects the host
  may run, or `--allow-all-projects` to allow every project on purpose. Without
  either, it is refused. `--allow-project` takes a comma-separated list of project
  names, as the daemon resolves them in the workspace. A project name starts with a
  letter or digit and goes on with letters, digits, `_`, `.` and `-`, never a comma, and a list with no valid
  name is refused rather than read as "every project". A session on another
  project is refused on that host before anything is cloned. A session that
  names no project is refused the same way on a host that has a project list,
  since such a host runs only the projects on it. Both refusals come before the
  host is asked for a place, so a session that the host would refuse never waits.
  The same project check runs when an archived session is resumed, so a session
  whose project the host no longer takes stays archived and never waits either.
- `--max-sessions` caps the sessions running on the host at once. Zero, the
  default, means no cap.
- `--when-full refuse` (the default) fails a session that meets a full or
  unreachable host. `--when-full wait` holds it until a slot frees, for at most
  ten minutes, and then fails it. Waiting sessions for a host are admitted in the
  order they arrived. A session never moves to another host on its own: placing
  it elsewhere is always the operator's choice.
- When a new session is refused for a full or unreachable host, the refusal lists
  up to three other hosts that could take it now, each with the command that
  starts the session there: `session create --name <name> --host <host>`, with
  `--project` when the session names one. Hosts with no cap come first, then the
  ones with most free places, then by name. This machine is listed too, since it
  takes sessions without a cap. A host is listed only when it is provisioned, its
  key has not changed, it takes the session's project, its herrscher build matches
  this daemon's, and it has a free place by this daemon's own count. The list
  contacts no host, so it does not guarantee that a host answers now, nor that the
  project is checked out on it or on this machine. Nothing
  moves on its own: the session starts somewhere else only when the operator runs
  one of those commands. A resumed archived session is never offered another host,
  because it can only run on the host it was created on.
- The cap counts live sessions and the creates in progress on the host, under one
  lock. Two creates started at the same moment cannot both take the last slot.
  Resuming an archived session takes a place on its host the same way: under
  `--when-full refuse` it fails at once when the host is full, under `wait` it
  waits like a new session. Resuming a session that is already live takes none.
- `host check` reads the 1-minute load average on the host and stores it, and
  `host list` shows each host's key state, sessions and last measured load. The
  same figures are in `host list --json`. The independent ssh calls of one host
  run at the same time, and their notes are printed in a fixed order.
- `host check` also reads the CPU count and the total RAM of the host, and stores them
  beside the load: `host list` and `host check` print them, and `host list --json` carries
  them as `cores`, `memorybytes` and `resourcesat`, and `host check --json` as `cores` and
  `memoryBytes`. A host never measured says so.

### Moving a session

`herrscher session move --name <session> --host <host>` moves a session to another host. Name `local`
as the host to bring it back to this machine. Add `--wait` to queue the move behind the turn in
progress: the daemon polls the session every 200 milliseconds, moves it as soon as the turn ends,
and gives up after 30 minutes, reserving nothing, when the session stays busy. Without `--wait` a
busy session still refuses at once. A caller that goes away stops the wait too.
(`TestE2EMovingASessionToTheHostAndBackKeepsItsWork`). Nothing moves a session on its own: the
operator asks for it, and it runs only between two turns. A turn in progress, or messages still queued
for the session, refuses the move before anything is touched.

`herrscher session move --check --json` moves nothing and tells what the move would do. When the destination
answers, the answer carries an `agent`: the backend of the session, whether it is `installed` there, the
`account` the session uses and whether that account is `accountAvailable`. A field the host does not say is
absent, never false. `resumesConversation` is true when the move keeps the conversation, the rule the move
itself applies. With `--wait`, when the turn in progress would delay the move, `awaited` names the session
and gives `seconds` left: the duration of its last turn minus the time the current turn has run, rounded up.
`seconds` is absent when no turn has ended yet or when the running turn already exceeds the last one. The
agent and the wait are read only for a caller who may act on the session, and the read of the destination
is bounded to 30 seconds.

A session can ask to move itself: when `--name` is the session the call runs in, the daemon checks the
request as usual, replies at once that the move runs when this turn ends, and performs it after the turn,
waiting at most 30 minutes as `--wait` does. An agent's `session move` still waits for the operator's
approval first. A session keeps at most one deferred move: a second request while one waits is refused.
The move is checked again when it runs, after the turn: the session must still exist, it must not already
be on the destination, and the destination must still be a known host. If the deferred move fails, the
session stays on its origin host, the daemon logs the reason, and the notice is seeded into the session's
conversation at once, where the agent finds it.

`herrscher session handoff --name <session> --to <new> --host <host>` starts the new session on another
host. `--host` is the operator's only: an agent hands off without `--host`, and the daemon refuses the
flag from an agent. An agent that wants another machine for its own session runs
`session move --name <own session> --host <host>`, which asks the operator for approval and runs after the
current turn ends. An agent's handoff stays within the limit of three handoffs an hour for its session tree.

What travels:

- the unpublished work of the worktree: local commits, tracked changes, and untracked files that are
  not ignored. It is captured into a `git bundle` that streams over the ssh link, with no temporary
  file left on either side;
- the Claude conversation transcript, placed under the destination worktree where `--resume` looks
  for it. The daemon reads it whole, up to 256 MiB, before anything else, so a transcript that cannot
  be read or arrives cut stops the move at its first step
  (`TestRunStopsWhenTheTranscriptStreamFailsBeforeAnythingMoves`). The daemon holds it in memory
  for the move, so each move in flight costs up to 256 MiB.

What stays in the daemon that owns the session: approvals waiting for a decision, bound gateways,
approval rules, and budgets. They belong to the daemon state, not to the host, so they do not move and
a pending approval is still answered by the same daemon. Ignored files do not travel.

Guarantees:

- The destination reports the digest of the bytes it read, and it must match the digest the origin
  recorded before anything is applied (`TestRunRefusesABundleWhoseDigestDiffersFromTheOriginsRecord`).
- The order is fixed: the work is applied, the transcript is placed, the daemon points the session at
  the destination and restarts it there, and only then is the origin removed
  (`TestRunMovesTheWorkAndRetiresTheOriginLast`).
- A failure at any step before the switch leaves the session on its origin, untouched and usable, and
  empties the destination (`TestAMoveThatStopsLeavesTheSessionOnItsOrigin`, and over ssh
  `TestE2EAnInterruptedMoveLeavesTheSessionOnItsOrigin`). The error names the step and its cause.
- If the destination cannot be emptied, the error says it may hold a partial copy, and the operator
  removes it by hand.
- If the session runs on the destination but the origin cannot be removed, the move still succeeds and
  the reply says the origin copy is left to remove.
- The destination receives the bundle into a temporary directory of the system (`os.MkdirTemp`,
  honouring `TMPDIR`), created with mode 0700. The bundle is checked with `git bundle` and fetched
  from, then the directory is removed before the step returns, so no bundle is left on either side.
- If the daemon cannot switch the session back to the origin after the destination failed to restart
  it, the destination is kept and nothing is removed on either side. The session stays registered on the
  destination, the origin is intact, and the error says so: the operator repairs the entry by hand
  (`TestAMoveThatCannotBeTakenBackKeepsTheDestination`).

Limits:

- A vendor that can resume keeps its conversation: the move carries the transcript and resumes it. Any
  other vendor restarts without a resume token, and the daemon re-seeds the recorded turns of the session
  into it, so the work goes on in substance but not as the same backend conversation
  (`TestASessionThatCannotResumeIsHandedItsConversation`).
  If the destination does not take the seed, the move is refused and the session stays on its origin
  (`TestAMoveThatStopsLeavesTheSessionOnItsOrigin`).
- A bundle larger than 1 GiB is refused while it is received, and the move stops before the switch.
- The conversation token must be a single file name. A token with a separator or `..` is refused
  before any path is built (`TestTokenMustBeASingleFileName`).
- Only worktrees under `.herrscher-sessions/<instance>` of the project can move. Scratch sessions
  and sessions that run in a subdirectory of their worktree are refused.
- The destination goes through the same checks as a new placement: the host is provisioned, its host
  key is unchanged, the project is allowed there, and a slot is free. The moving session counts once.
- The end-to-end tests need `HERRSCHER_E2E_SSH`. They run in the `e2e-ssh` CI job against another
  account, and refuse to run against the account that runs them.

## Using an account connected on the host

An account belongs to the machine where it was connected, and a session uses the accounts of the
machine it runs on. A session on a host runs over there, with the files of the host and an account
connected on the host, subscription included. The accounts of this machine never serve a session of a
host, and no credential crosses the network in either direction.

```bash
herrscher host add build1 --ssh me@build1 --workspace /srv/work
herrscher account add claude perso --host build1
herrscher host accounts --name build1
herrscher session create --name x --host build1 --account perso
```

- `account add <vendor> <name> --host <host>` opens the login of the vendor on the host, in this
  terminal, over an ssh connection of its own. The vendor CLI installed on the host does the login and
  keeps the credential there. Herrscher neither reads nor stores the code or the token. The same command
  run again connects an account of the host that is disconnected.
- `host accounts` lists the accounts of every registered host with their state, `connected`,
  `disconnected` or `unknown`. `--name` reads one host, `--json` gives the same data. The hosts are read
  at the same time, 20 seconds at most each, and a host that does not answer is reported on its own line.
  `account list` only reads this machine, so an unreachable host does not slow it down.
- A connected account also carries its `login`, the identity its vendor CLI reports, when that CLI names one.
  It is shown after the state in the text output and in the `login` field of `--json`, which is left out when
  the login is unknown, when the account is not connected, or when the value is not a plain line of text of
  at most 254 bytes. The login is not written to the logs nor to `health`. `host accounts --json` carries it
  too, and that command is for the operator only, since it reads the accounts of every host.
- `session create` says in its reply that the session runs on the host, and under which account.
- A named account that the host does not have, or that its vendor CLI says is disconnected, is refused
  before anything is created, with the `account add` command that connects it. The same check runs when a
  session changes account, is handed off, or moves to the host with `session move`. A session that moves
  back is checked against the accounts of this machine. When the host comes from the project, the account
  is checked there too. Herrscher never falls back to an account of this machine. An account whose state is
  `unknown` is accepted, and the vendor CLI has the last word.
- Each account also carries the facts its host knows of it, when the host knows them: `plan`, `status`
  (`ready`, `unavailable` or `failed`, the outcome of the last limits read on that host), `authMode`
  (`subscription` or `key`), `limits` with the same shape as `usage --json`, `projectCount` (the projects
  of the sessions that run on that host) and, for a key account, `keyHint`, which shows only the public
  prefix and the last four characters of the key, `issuer`, which follows the same rule as in `usage --json`, and
  `renewedAt`, the last renewal of the login, which a key account never carries and which is left out when it is
  in the future or before 2000. A fact the host does not know is left out of the JSON,
  never printed as a zero or an empty text. Reading these facts makes no call to the vendor. When the
  account is exhausted, the message of the vendor CLI shows in the conversation.
- Without `--account`, a session of a host uses the default account of the host: the one chosen over there
  with `herrscher account default`, or else the login that the vendor CLI keeps outside the accounts.
- The vendor CLI is looked up in the `PATH` of a non-interactive ssh login, then in `~/.local/bin`.

## Changing the account of a remote session

A session on an SSH placement changes account with the same command as a local one. The daemon
asks the remote herrscher to resolve the profile in its own account store, so no account identifier
or secret crosses the network. The steps, in order:

- Check: the remote herrscher checks that the profile exists under the backend and that the vendor CLI
  does not say it is disconnected, within 30 seconds. Otherwise the change is refused with the command that
  connects the account on the host, and the session is unchanged.
- Carry: the daemon generates the token of the copy itself and sends it with the conversation token. The
  remote herrscher copies the conversation up to its current position under that token, and answers with
  the token it used. It refuses to overwrite a transcript that already has the token, and an answer that
  does not repeat the requested token is refused before anything is recorded. The carry is bounded to 2
  minutes. A conversation without any message yet makes no copy, and its token is cleared.
- Record: the daemon records the new account and token only if the session still has the host, the
  account and the resume token it had when the change started. Otherwise nothing is recorded and the copy
  is discarded.
- Undo: when the carry fails, including when its reply is lost (a timeout or a dropped connection), the
  daemon asks the remote herrscher to discard the copy under the token it sent, within 30 seconds. The undo
  runs even when the command was cancelled. When recording fails, the copy is discarded the same way.
- An unreachable host or a missing remote herrscher is reported as a failure of the other machine, and
  the session stays on its account. An older remote herrscher that does not know the carry step is
  reported the same way: no dedicated message for it.
- A conversation the backend over there cannot read is refused with the same message as on a local host.
- The remote step is named in the error, but the raw stderr of the remote command goes to the daemon log
  only. The short remote commands of an account change send keepalives every 15 seconds and drop after
  three missed ones; the long-lived bridge connection of a session sends none.
- A session in the middle of a turn is refused, as on a local host.
- The remote directory of a session is its worktree. After a move the run directory follows the worktree,
  and the account steps and the remote bridge work in that directory. A session with no run directory is
  refused before ssh runs, since its bridge has no folder to start in.

The herrscher over there resolves the profile in its own environment, so the backend
binary sees the same profile variables as a local launch.

## Trust model of remote sessions

A session on another machine runs its bridge and its agent over there, and the
daemon keeps every decision. What crosses the network and what stays here:

- **Crosses the network:** each turn, through the control socket ssh forwards (its
  content and its settings), and the remote environment, which carries the session's
  name, its approval settings (mode, session, binary) and the allowlist described in
  [Ephemeral runner](#ephemeral-runner). The daemon's approval answers come back on
  the same socket.
- **Stays on this machine:** the session token (`HERRSCHER_SESSION_TOKEN`). It is
  never written into the remote environment, so no process on the remote side can
  answer an approval for any session.
- **Who decides an approval:** the daemon, always. The bridge asks through its control
  socket, and the answer is the daemon's desk decision for that session. A request the
  daemon cannot read is refused, and so is one asked once the daemon is gone, as
  `TestApprovalChannelRefusesWithALocalizedReasonWhenTheHubIsGone` proves: nothing is
  granted by default.
- **Attribution:** the daemon attributes each approval to the session whose control
  socket it came through, by the asker bound to that session in the daemon
  (`Broker.Asker` in `core/internal/approval/consent`). The name in the remote
  environment is informational and never the basis of a grant.

The window between the digest check and the start of the bridge is two ssh
connections, made in sequence by the same user. A process that runs as that user
on the host can replace the binary in that window. The user that runs herrscher
on a host is trusted with that host, so the window is outside the threat model;
the digest check guards against a binary that changed since provisioning, not
against that user.

No token reaches a bridge on a remote machine: `remoteEnvBlock` does not carry
`HERRSCHER_SESSION_TOKEN`, so the bridge's local hook has no credential to present.
Its approvals go through the asker that the turn attaches (`core/bridge/approval.go`).

### Ephemeral runner

A remote runner starts for one session, carries nothing of the daemon, and goes away
at the end. Three promises describe it.

- **Started for one session.** Each launch starts its own ssh process and its own
  sockets, named after the session. A runner is never shared between two sessions nor
  reused, and no session resource is created on the host before that launch. The
  preparation only creates the runtime directory (mode 0700), which the host's sessions
  share. The ssh connection that carries the runner is its own (`OwnConnection`,
  `TestOwnConnectionForwardsThroughAConnectionOfItsOwn`, which checks the arguments
  only): the forwards it asks for belong to that ssh process. The multiplexed
  connection, which stays open 60 seconds after its last command (`ControlPersist=60`),
  serves only the preparation and the cleanup, with no runner and no socket. A forward
  requested through the master is held by the master, not by the runner's process; this
  is OpenSSH behaviour that no test here reproduces, and it is the reason for the
  separate connection.
- **No key of the daemon reaches the host.** The environment sent to the bridge is an
  allowlist, not a denylist: only `HERRSCHER_CAPABILITIES`,
  `HERRSCHER_SELF_TOOLS_BYTES`, `HERRSCHER_SELF_TOOLS_EXPOSE`, `HERRSCHER_CONTEXT_DELTA` and
  `HERRSCHER_STABLE_PREFIX` pass (`remoteBridgeEnvNames`, `core/host/remote_env.go`).
  Every other key is dropped, a key added later included, so the gateway token, the
  gateway URL, the announcement key and the session token never get there. No command
  line argument carries one. ssh runs with `ForwardAgent=no` and `ForwardX11=no`, so
  the operator's ssh agent does not follow the session. Checked by
  `TestRemoteEnvironmentCarriesNoDaemonCredential`,
  `TestRemoteCommandLineCarriesNoDaemonCredential`,
  `TestRemoteSSHNeverForwardsAgentOrX11` and `TestSSHNeverForwardsTheAgentOrX11`.
- **Gone at the end.** The remote bridge does not outlive its ssh. Its standard input
  stays open for the whole run, and the daemon closes it only when the run ends
  (`TestRemoteBridgeStdinStaysOpenUntilTheRunEnds`). When the local ssh dies (killed,
  link cut, daemon gone), the remote side reads end of file: the bridge cancels its
  context, closes its hub and kills its backend. This path works on every platform.
  Checked by `TestRemoteBridgeEndsWithItsStdinAndItsChildren` and, on a real sshd, by
  `TestE2EStoppingTheLocalSSHEndsTheRemoteBridge`, which also proves that the session
  starts a new backend afterwards. On Linux the daemon also arms `Pdeathsig` on the
  local ssh client (`tieRemoteToDaemon`, `TestRemoteSSHClientArmsPdeathsig`).
  `Pdeathsig` follows the thread that started the process, and the repository never
  calls `runtime.LockOSThread`; the end of standard input does not depend on that
  detail, which is why it is the one that counts.
  While the daemon lives, it also removes the forwarded sockets on the host after each
  run, when the launch fails or is stopped too (`TestRemoteRunClearsItsSocketsWhenItEnds`,
  `TestRemoteRunClearsItsSocketsWhenItFails`, `TestStoppingARemoteRunStillClearsItsSockets`).
  `TestE2EEphemeralRunnerLeavesNoSocketBehind` (tag `e2e`, job `e2e-ssh`) goes through
  that real cleanup: an orphan socket at a session's path is removed, and the socket of
  another session on the same host stays. The session's worktree stays on disk while the
  session is archived, on purpose.

Limits:

- The user that runs herrscher on the host is trusted. That user can read everything
  the bridge sees, and this model does not protect against it.
- ControlMaster shares the ssh connection of the preparation and cleanup commands
  between the sessions of one host. The runner opens its own.
- Outside Linux nothing arms `Pdeathsig`. If the daemon dies, the local ssh client can
  outlive it with its standard input open, and the remote bridge goes on until that ssh
  is cut. At the next launch of the same session the daemon removes the sockets left
  behind and warns `remote socket left by an earlier run was removed`; it does not
  repair in silence.
- OpenSSH does not always remove a forwarded socket when the client goes, so a stale
  file can stay on the host. The daemon removes it before the next launch, since a
  forward cannot bind over it.
- The goroutine that reads the bridge's standard input stays blocked on the read if the
  bridge returns before the end of its input. It goes with the process.
- The backend learns of the end through its context and the closing of the hub only. A
  process that leaves the group (double fork, `setsid`) is not guaranteed to be killed.
- The remote cleanup has a 15 second limit. When the host does not answer, the daemon
  warns `remote cleanup could not reach the host` and leaves the socket to the next
  step.
- The command socket forwarded to the host acts as the session's principal.
  `authz.Decide` (`core/internal/authz/authz.go`) bounds it to the session and the
  subtree it delegated. Two kinds of call go to the operator instead of being
  refused: `session close`, `session archive` and `session interrupt` aimed at
  another session, and `session end` run by an agent on its own subtree. The
  operator decides each call (`Escalable` in
  `core/internal/authz/authz.go`). The verbs that touch drives (`drive`), the
  environment (`env set/unset`, secret keys refused) and the budget (capped by
  the parent) are guarded by `guardSessionCall`
  (`core/host/session_guards.go`). A restart of the daemon by a session is
  limited to once per window. A process on the host can act on its own session
  and on the sessions it delegated, and on nothing else.

## Route ssh

`herrscher proxy <command|events>` relays one local socket of the daemon over its
standard input and output. A client that wants to drive a daemon on another machine
runs it through ssh, one channel per socket, so no port opens on either side:

```bash
ssh build1 herrscher proxy command    # one request line in, one answer out
ssh build1 herrscher proxy events     # NDJSON stream of events
```

The command socket takes the same line as on this machine: a JSON object with
`argv`, and optionally `token` and `lang`, then one answer line. The events socket
takes the cursor line that `daemonlink.Subscribe` writes first, the session and
the sequence number already seen, then streams. The proxy never reads these
messages: it copies bytes in both directions. It finds the sockets of the daemon
serving the remote user's state by its own rule: the id stored in that state wins,
otherwise `HERRSCHER_INSTANCE_ID`, otherwise `instance` in `config.json`. Unlike
the operator CLI it never derives an id from the owner. With no id at all it
reports that no daemon answers, without dialling anything.

Trust model: the route is trusted as local. The ssh login authenticates the
client, and the proxy runs as the user that owns the daemon, so it reaches the
sockets exactly as a process on this machine would. The command socket answers as
the local operator, the principal `local` that always holds the `owner` role, as
`herrscher <verb>` does on this machine: the proxy adds no check and removes none.
The session tokens stay in the daemon: the proxy forwards whatever token the
client sends and never creates one.

The route runs on Unix only. On Windows `herrscher proxy` refuses at once, with the
message that the route is not available there and exit status 1: a named pipe in
byte mode cannot end its write side, so the daemon would never see the end of
input. The remote machine is the one that runs `herrscher proxy`, and remote hosts
are provisioned with sh, so the limit does not stop a Windows client from dialling
a Unix daemon with `daemonproxy.Dial`.

Ending a channel:

- Closing stdin ends the request side. When stdin ends before the daemon closes,
  every byte read from it is sent first, and the daemon then sees end of input on
  its socket.
- The proxy returns when the daemon closes its side, with status 0. It does not wait
  for stdin to end: a read still blocked on stdin, such as a terminal or a pipe that
  stays open, is left behind with the process, and input not yet read by then is not
  sent.
- When no daemon listens for the channel, the proxy prints that the daemon does
  not answer on this machine and exits with status 1. The client learns the
  daemon is absent from that exit status, not from a socket that hangs.

Go code that opens the route calls `daemonproxy.Dial(ctx, target, bin, channel)`. It
starts `ssh <target> <bin> proxy <channel>`, where `bin` is the binary that
`host add` recorded in `~/.herrscher/bin`, so the login PATH does not matter. An
empty `bin` falls back to `herrscher` on the login PATH. The returned connection
reads what the daemon answers and writes to it. Its `Stderr()` method keeps the
last 64 KiB of what the remote proxy wrote to its standard error.

The route has no approval channel, by choice. A client follows the approvals
waiting for an answer on the event stream: `herrscher proxy events` relays the
daemon's event socket, which carries an `approval` event with the identifier and
the deadline, then `approval_risk` and `approval_subject` (the request, such as
`Bash(make test)`), all with the session's name. The outcome follows as
`approval_answered`, whose text is the outcome and is read as one of `allow` or `deny`, `expired` when the deadline passed
with no answer, or `ended` when the session finished or was cancelled first. The
client answers with
`approve allow|deny <id>` through the command socket, which `herrscher proxy
command` relays. The approval socket is the agent's side of a session, where the
session asks for a decision. The proxy relays only the command and events
channels, so a client cannot pose as the agent asking.

## Memory on another machine

The memory can run in a plugin-host, a process of its own that may live on another
machine. Set `HERRSCHER_REMOTE=memory` and point `HERRSCHER_NATS` at the shared NATS
server. Every other plugin runs in the host's process: the daemon refuses to start
when `HERRSCHER_REMOTE` holds any other value. A server on another machine takes a
`tls://` or `wss://` URL: a plaintext `nats://` URL is accepted only for `localhost`
or a loopback address (see
[security](security.md#outbound-connections)). The host hands that URL to the
plugin-host it starts through its environment, never on its command line,
where another process could read the credentials it carries; `plugin-host` reads
`HERRSCHER_NATS` itself unless `--nats` names a server. Two
settings guard it:

- `HERRSCHER_ANNOUNCE_KEY` authenticates the announcements a plugin-host publishes.
  Every host and plugin-host that exchanges them must hold the same secret of at
  least 32 random bytes, and a host with a remote memory refuses to start
  without a valid one. The key signs announcements only: it neither encrypts the
  traffic nor grants a caller any right. The hub, its plugin-host and its bridges
  receive it. It is kept out of the environment the agent's vendor CLIs inherit,
  but processes running as the same user can still read it, from the `.env` file
  or from `/proc`, so the boundary is the user account.
- The gRPC connections use mTLS (`HERRSCHER_TLS_CA`, `HERRSCHER_TLS_CERT`,
  `HERRSCHER_TLS_KEY`). With mTLS configured, the host dials any address an
  authenticated announcement advertises. Without it, the host dials loopback
  addresses only, so plaintext traffic never leaves the machine.

A hosted memory announces which optional capabilities its plugin serves: creating
the root of a project or an agent, locating a note, deleting one. A session sees a
remote memory with exactly those, as it would in-process. Host and plugin-host run
the same build: an announcement with a field the reader does not know is refused.

The daemon starts the plugin-host itself, on its own machine, and starts it again when
it exits. That plugin-host stops with the daemon, even when the daemon is killed: it
follows its standard input, which the daemon holds open (`--stop-with-stdin`). When
the memory runs elsewhere, name its plugin-host: launch it there with
`herrscher plugin-host --instance <name>` and set `HERRSCHER_MEMORY_INSTANCE=<name>`
for the daemon and for the commands run without one. The sessions on the machine of
the daemon receive it from the daemon. The daemon then starts no plugin-host, and only
the memory announced under that name is used.

Two memories that announce themselves at once are refused, with an error that names
both, because nothing says which vault to use. A plugin-host relaunched at another
address, or under another name, is not a second memory: the old one has gone quiet.
Telling them apart takes a little more than one announcement interval, two seconds:
opening a connection waits two and a half seconds after the first announcement, and as
long again each time the plugin-host that speaks is not the one heard just before. Two
memories are living ones when each is heard more than one second after the first
announcement of the other, so the last announcement of a stopped plugin-host may
arrive up to one second late.

The refusal happens when a connection opens. When a second memory starts later, the
connections already open stay on the first one: a session keeps its own until it
ends, and the daemon keeps its own as long as that memory answers. Nothing is cut,
and the daemon warns. It goes on listening to the announcements for as long as it
holds the memory, and its log says which memory goes on serving it, which one has
just appeared, and to set `HERRSCHER_MEMORY_INSTANCE`. The warning is written once
for each memory that appears, and again when one comes back after more than six
seconds of silence. With `HERRSCHER_MEMORY_INSTANCE` set, the choice is
already made: the daemon does not listen after opening.

A session started while two memories announce themselves runs without memory, as it
does when no memory answers, and the log of the daemon warns with the two names.
`herrscher health remote-memory` gives the same reason: the memory is down when the
daemon has none either, degraded when it still holds its own. This lasts until one
of the two stops or `HERRSCHER_MEMORY_INSTANCE` names the right one.

Everything that reads or writes the memory goes through that one: the sessions, the
`memory` commands, `skill list`, `skill promote`, the skill watch and a one-shot
turn. The daemon keeps one connection for them and opens it again when it drops.
A remote memory that cannot be reached is an error that names it, never a silent
return to a memory of this machine. A command cut while the memory was running it
may have been applied: the error says so, and the command is not run again.

While a daemon runs, the commands above run in the daemon, so the vault is the one
that the environment of the daemon names, not the one of the shell. This holds for a
memory of this machine too. Without a daemon, the command opens the memory itself,
from its own environment. Inside a session there is no such second way: when the
command socket of the session no longer answers, the command is refused.

An agent on an [ssh host](#sessions-that-run-on-another-machine) dials the socket of its session, forwarded back
to the daemon, so it reaches the same vault as an agent on this machine. The daemon
applies the rights and the language of that session in both cases: the project
rights of the session decide what it may read and write, and `memory forget` keeps
the approval rule it has for every agent.

## Discovery

`herrscher host discover` lists the machines a session could run on. It reads
three sources and proposes what it finds, without adding anything. Every source
has the same deadline of two seconds. A source that does not answer by then, or
that fails, is listed as unavailable with its reason (no answer before the
deadline, connection refused, not a regular file, file above one megabyte, a
refused status request, an unknown failure), while the others are still shown.
The sources:

- **Local network (`lan`):** a DNS-SD browse for `_herrscher._tcp` lasting two
  seconds. It only sends multicast questions and changes nothing on the network.
  The browse reads answers as they arrive. The multicast library drops an answer
  when its buffer is full, so a burst of more than 256 answers that the reader
  has not taken yet is lost without a message. The browse keeps at most 256
  announced daemons: each further one is dropped and counted, and the output
  says how many were ignored. A daemon announces itself only while a pairing
  window is open (see below), so this browse finds nothing on a network where no
  daemon has one open.
- **Tailnet (`tailnet`):** the online peers that tailscaled reports on its local
  socket, read up to 4 MiB. This source exists on Linux only: the socket path it
  reads is the Linux one, and on macOS and Windows the source is not added at
  all, so no tailnet peer is listed there. Without Tailscale on a Linux machine,
  this source is empty and silent. A socket that accepts and never answers is
  unavailable, and so is a socket left behind by a tailscaled that stopped, which
  refuses connections.
- **SSH configuration (`ssh`):** the concrete `Host` aliases of `~/.ssh/config`.
  Patterns with wildcards (`*`, `?`) or negations (`!`) are skipped, and files
  named by `Include` directives are not followed. A path that is not a regular
  file, such as a named pipe, is unavailable without being read, and so is a file
  above one megabyte. The source is left out when the home directory is unknown.

The deadline holds for every source, including a read of `~/.ssh/config` that
blocks inside the system call, for instance on a hung network mount. Such a read
cannot be interrupted: the command reports the source unavailable and returns at
the deadline, and the blocked read stays in its own goroutine until the system
call returns. This is the one exception to the rule that a source stops with its
context. The other sources stop with it.

The browse ends when its two seconds elapse or when the deadline of its context
comes, whichever is first. A Ctrl-C does not interrupt a browse that is already
running: the multicast library stops only on its own timer, so the command
returns at most two seconds after the interrupt.

A candidate is unverified unless the tailnet probe below recognised its chain. A daemon that
announces itself on the local network is unverified too. Names and addresses that come from the
network are cleaned before they are shown:
control characters, the C1 range, format characters (zero-width marks, the soft
hyphen, bidirectional controls, the byte order mark) and line or paragraph
separators are removed, so a machine cannot write to the terminal of the
operator. Addresses are compared in lowercase without the trailing dot.

Candidates that share a route, a name, an address and an ssh target are listed
once. The same machine found on two routes stays on two lines, one per route,
because each route leads to a different `herrscher host add` command. The lines are
not merged across routes.

The output shows the route, the fingerprint when one is announced, and the
`herrscher host add` command that would register the candidate. The command is
proposed only when the name and the target are plain host names (letters, digits,
`.`, `-`, `_`, `@` and `:`, starting with a letter or a digit), or an IPv6 address
in square brackets such as `[::1]` or `user@[::1]`, whose content must parse as an
IPv6 address. A name or target that contains square brackets is written between
single quotes in the proposed command, so that a shell does not read the brackets
as a glob. Any other name gets no command, only a line that says so. The ssh
alias and the tailnet name shown are the real ones. The placeholders stay for what
the operator still has to choose: `NAME` for a daemon found on the local network,
`USER` when no ssh alias exists, and `PATH_TO_WORKSPACE` for the workspace. They
are plain upper-case words on purpose: a shell reads `<name>` as a redirection
when the line is pasted. Nothing is written until the command runs.

### Tailnet probe

`herrscher host discover --tailnet-port N` (N from 1 to 65535) probes each online
tailnet peer on port N. When the flag is absent, the `deviceTailscale.port` key of
`config.json` is used instead, and when that is zero too, no peer is dialed and
the output says that the tailnet was not probed. The probe opens a TLS connection,
reads the certificate chain, and closes the connection without sending anything
after the handshake. A peer whose chain has the shape a herrscher daemon serves, its
server certificate signed by the authority that follows it, is marked as a herrscher daemon chain
(`daemon_chain: true` in `--json`), with the fingerprint of that authority: the same fingerprint as
the announcement and the pin a device stores. Any other peer stays unverified and is still listed. A
silent peer, a refused connection or a foreign certificate is not an error. At
most 8 peers are probed at once, and each for at most one second. The probe runs
where the tailnet source runs, on Linux.

The mark means only that the chain has the shape a herrscher daemon serves. There is no trust anchor
behind it: any machine can generate an authority with the same names and present it, and it is then
marked with the fingerprint of its own authority. The fingerprint is a hint to compare,
never a proof: it is confirmed at pairing, and nothing is pinned or added by the discovery.

Without the flag, the discovery reads `config.json` to find the port. A `config.json` that cannot be
parsed fails the command with the error of the configuration, instead of probing nothing in silence.
Passing `--tailnet-port` skips the configuration.

### Announcement of a daemon

A daemon with a direct listener (`deviceListen`) announces itself on the local
network, as the DNS-SD service `_herrscher._tcp`, only while a pairing window is
open. The window opens when `device pair` prints a code. It closes when the code
expires, when the device has taken its certificate or the operator denies the
request, and when the daemon stops. The daemon checks the window every second, so
the announcement ends at most a second after the window does.

The announcement carries only this:

- the instance `herrscher-<fingerprint>`, where the fingerprint is the first sixteen
  hexadecimal digits of the SHA-256 of the authority's public key, the start of the
  pin that a device stores;
- the port of the direct listener;
- the same fingerprint as its only TXT field, `fp=`;
- the address of the listener, or, when the listener is bound to every address, the
  addresses of the machine's interfaces except the loopback, link-local and tailnet
  addresses (`100.64.0.0/10` and `fd7a:115c:a1e0::/48`, which the tailnet route
  announces on its own).

Its host name is derived from the fingerprint, so the machine's own name is not
sent. It carries no user name, session name, version or path. A browse on the local
network reads the announcement as a candidate, as the `lan` source above does.

The addresses of container bridges and the IPv6 unique local addresses are not
filtered out: a listener bound to every address announces them too. Bind the listener
to one address to choose the only address announced.

The announcement is on by default, but it is sent only while a window is open. To
keep it off even during a window, set `deviceAnnounce` to `false` in `config.json`.
The key is absent by default, which keeps the announcement on during windows.

A daemon that restarts inside a window that is still open announces again, because
the window is stored with the pairing state.

`device pair` says what happened to the announcement. It says that the announcement
is on, that `deviceAnnounce` is off, or that no direct listener runs, in which case
nothing is announced. If the multicast socket cannot start, because no interface
is usable or port 5353 is taken, pairing still works, `device pair` says that the
announcement did not start, and the daemon logs the cause. The daemon does not try
again within that window, and it does not repair the failure without a message.

### What discovery never does

- It never trusts a machine it finds. A daemon on the local network still needs
  to be paired or added, and its key checked, before a session runs there.
- It never adds a host, and it never writes the ssh configuration or the tailnet.
- It never reads the content of a session, a token or a secret from a peer.
- Discovery never checks a host key. `host add` checks it and pins it when given `--host-key`, see
  [Pinning the host key](#pinning-the-host-key).
- The fingerprint shown with a candidate (`fp`, when a daemon announces one) is
  informative. Nothing compares it with the key the machine presents, so a
  matching or a different fingerprint changes nothing for the operator.

## Trust model of devices and routes

A device is a client that drives the daemon from another machine. This section gives the model in one
place: what each route authenticates, what it grants, and what it never grants. The details live in the
sections linked from each route. A guarantee that no test checks is marked as such.

The daemon serves three routes. The device roles apply to the two network routes only: the ssh route
reaches the daemon's own socket, which is always `owner`.

### Route ssh

| Item | Detail |
|---|---|
| Authenticates | The ssh login of the host user, whose key ssh checks |
| Grants | The `local` principal, always `owner` (`access.RefusedLocal`) |
| Never grants | A listening port: `herrscher proxy` relays its standard input and output to a socket |
| Not consulted | The device roles |

Tests: `TestHolderOfLocalIsAlwaysOwner`, `TestGrantRefusesTheStructuralRoleAndTheStructuralPrincipals`,
`TestProxyCommandCarriesOneRequestAndItsAnswer`, `TestProxyEventsStreamUntilTheDaemonCloses`. No test
checks that the ssh route opens no port: the proxy has no code that listens.

### Network listener

| Item | Detail |
|---|---|
| Authenticates | A client certificate signed by the daemon's authority for a paired device |
| Grants | `device:<id>` with its role, decided by `authz.Decide` |
| Never grants | Any command before a certificate, pairing aside |

Tests: `TestAnUnpairedConnectionCanOnlyPair`, `TestAListenerRefusesToStartWithoutAValidAuthority`,
`TestTLS12IsRefused`, `TestAnUnspecifiedListenAddressIsRefused`.

### Tailscale route

| Item | Detail |
|---|---|
| Authenticates | The client certificate, and the peer's node and login as tailscaled reports them |
| Grants | The same roles, only from the node the device paired from |
| Never grants | A connection from another node, even with a valid certificate |

The node is checked when the device pairs and again every 30 seconds, and a device paired outside the
tailnet is refused on this route. The listen addresses come from tailscaled, so the daemon never binds
`0.0.0.0`; no test checks that directly.

Tests: `TestAConnectionFromAnotherNodeIsRefusedWithAValidCertificate`,
`TestAnOpenTailnetConnectionIsClosedWhenItsNodeLeavesTheTailnet`,
`TestTheDaemonRefusesToStartWithoutATailnetAddress`.

Without a listener (`deviceListen` or `deviceTailscale`), no device can reach the daemon.

### Threats covered and not covered

Covered, with the test that checks each one:

- **An unpaired caller runs nothing.** A connection without a client certificate can only pair, and
  a command sent before a certificate is refused (`TestAnUnpairedConnectionCanOnlyPair`).
- **A guessed or replayed pairing code.** The code has ten characters and lasts ten minutes, a
  window closes at its fifth wrong attempt, and a collected code cannot be used twice
  (`TestAWrongPairingCodeIsRefusedAndCounted`, `TestAPairingCodeIsRefusedOnceItsWindowHasExpired`,
  `TestACollectedCodeCannotBeReplayed`, `TestFiveWrongFingerprintsCloseTheWindow`).
- **A man in the middle at pairing.** The device accepts only a daemon whose authority matches the
  fingerprint the operator typed (`TestPairingRefusesADaemonWhoseAuthorityIsNotPinned`).
- **A stolen certificate.** It stops working when the device is revoked or idle for thirty days
  (`TestARevokedDeviceCannotConnectAgain`), it cannot be renewed past one year from the pairing
  (`TestPastTheLifetimeLimitTheCertificateIsRefusedAsExpired`), and on the tailnet route it works
  from the paired node only (`TestAConnectionFromAnotherNodeIsRefusedWithAValidCertificate`).
- **A revoked device loses its open connections.** Its connections are closed within a second, on both
  channels (`TestARevokedDeviceIsCutWhileItsCommandConnectionIsOpen`,
  `TestARevokedDeviceIsCutOffWhileItsEventsAreOpen`).
- **A device writes or reads back a managed secret.** A viewer cannot write a secret or read it back,
  and an owner device never gets a secret value in an answer
  (`TestAViewerCannotWriteASecretNorReadItBack`, `TestAnOwnerDeviceWritesASecretButGetsItHidden`,
  `TestNoVerbAnOwnerDeviceRunsReturnsASecretValue`).
- **A device command that leaves no trace.** Each one is audited with its device, role, route, verb
  and outcome, and a secret it carries reaches no log line, span or count
  (`TestAnAcceptedDeviceCommandIsAuditedWithItsDeviceRoleRouteAndVerb`,
  `TestASecretPassedToEnvSetNeverReachesTheLogTheSpanOrTheCounts`).
- **A machine found by discovery is trusted.** Discovery only proposes an `add` command for each
  candidate (`TestTheDiscoveryProposesAnAddCommandForEachCandidate`).
- **A changed ssh host key.** The host is blocked and nothing repairs the pin on its own
  (`TestE2EChangedHostKeyBlocksThePinnedHost`,
  `TestAdmitRefusesAChangedKeyBeforeAnyCheckOnTheHost`,
  `TestCheckNeverUnblocksAPinnedHost`).

Not covered. These are the limits of this model:

- **A process of the daemon's own user.** It can read the sockets, the authority's key file and
  `HERRSCHER_ANNOUNCE_KEY`, and it can read the pairing code in `/proc/<pid>/cmdline` while `device
  pair` runs. The user account is the boundary, and approval needs more than the code for that
  reason. The ssh route trusts the host user the same way.
- **Flooding before authentication.** At most sixteen unauthenticated connections are held at once,
  and a connection that waits for approval holds its slot for thirty seconds. The cap is tested
  (`TestTheListenerRefusesAConnectionBeyondThePreAuthCap`), but an attacker can still keep the
  listener busy with those connections. This denial of service is not prevented.
- **Secrets that a session prints.** A secret written to a transcript, a log, a memory or a schedule
  is shown to every device that can watch sessions. The write-only rule covers only the values
  herrscher manages itself (see the paragraph on secrets in [Network listener](#network-listener)).
- **Verbs outside the secret tests.** The verbs of the env, device, role and schedule families are
  tested against a managed secret. The other verbs are not, so no promise covers them.
- **The device's own key.** The protocol sends only a certificate request, and the key stays in the
  client that made it (`Pair` and `Renew` in `core/internal/devicelink/client.go`). Where the
  client keeps it, such as the system keychain, is not implemented here and is not covered by any
  test.
- **Node pinning on the local route.** The local route does not ask tailscaled. A device that paired
  over the tailnet is admitted on its certificate alone when a connection reaches `deviceListen`
  from the network, so keep that listener on the loopback address if the node guarantee matters.
- **Shell administration from an agent.** The rules below are a heuristic against an agent that
  administers the daemon by accident or through a decoded command. They are not a security boundary.

### Principal, roles, pairing and certificates

- **Principal and roles.** A device is the principal `device:<id>`. It is minted
  only from a client certificate that the daemon's own authority verified, and a
  caller that claims the prefix itself is treated as unverified, as `local` and
  `session:` are. A device holds a role through `role grant`, like any principal.
  `member` runs what `viewer` runs, plus what a session runs, and never answers an
  approval: `approve allow` and `approve deny` belong to `operator` and `owner`.
  A device with no assignment is a `viewer`, even in an empty table.
- **No role table.** While nothing holds a role, the device verbs and the role
  verbs are refused to every principal except the local operator, with a message
  that points to `role grant` from the local shell. A gateway account that no
  person holds is refused every verb, with the remedy `person link`, except
  talking to a session of `local` and opening a guest session (see
  [People](people.md#unlinked-identities)); a linked one keeps the verbs it always had, except that
  it cannot leave a standing answer or answer a request about devices or roles
  (see below).
- **Who runs what.** `device pair`, `device list`, `device deny` and `device
  revoke` run for `owner`, `operator` and `local`. `device approve` runs for
  `owner` and `local` only. An `operator` may open a window with
  `device pair --role owner`, but only an owner can sign, so an operator opens a
  window that an owner must validate. `viewer`, `member` and a session never
  run any device verb. The `vault` verbs run for `owner` and `local` only, on
  every route.
- **Answers to approvals.** `approve allow --always` and `approve allow --session`
  leave a standing answer, so they need `owner` or `operator` (or `local`). A
  request whose command runs `herrscher device` or `herrscher role` is answered by
  `owner` or `local` only, so an `operator` cannot grant itself
  an owner role through an agent's shell.
- **Pairing.** `device pair` opens one window at a time and prints a code of ten
  characters from an alphabet without the ambiguous symbols, drawn from the
  operating system's random source. The code is valid for ten minutes and is
  usable once. A window closes at its fifth wrong attempt, whether that attempt
  is a wrong pairing code or a wrong fingerprint. The daemon keeps only a salted
  SHA-256 digest of the code and compares digests in constant time. Redeeming the
  code records the device's certificate request as pending and signs nothing. A
  request is refused above 4 KiB. The code is passed on the command line, so a
  process of the same user can read it in `/proc/<pid>/cmdline` while the command
  runs. That is why approval needs more than the code. When `deviceListen` is empty,
  `device pair` still opens the window, since an ssh route may need it, but it prints
  a warning: no device reaches the daemon until the listener is configured.
- **Daemon fingerprint.** `device pair` also prints the daemon's fingerprint: the
  SHA-256 of the public key of the device authority, in 64 hexadecimal digits in
  groups of four. The operator types it on the device with the code, and the device
  accepts only a daemon whose authority carries it. The authority is the pinned part
  rather than the server certificate, because the server certificate is reissued when
  the listening address changes and each year, while the authority keeps its key for
  five years and signs every device certificate. A pin written down once therefore
  holds through those reissues.
- **Approval.** `device approve <code>` only shows the pending request: its name,
  its role and the short fingerprint of the device's key. Nothing is signed.
  `device approve <code> --fingerprint <fingerprint>` signs, and only when the
  fingerprint the operator copies from the device's own display matches the key
  the device sent. The fingerprint carries 80 bits, as sixteen symbols of the
  pairing alphabet. Case and separators are ignored, and the comparison is in
  constant time. A wrong fingerprint signs nothing and counts as one wrong attempt.
  The role given to `device pair --role` is applied at approval, in the same save
  as the device record, so a device is never registered without its role. If the
  save fails, the daemon's memory goes back to what was saved. `device deny <code>`
  closes the window without granting anything.
- **Authority.** The authority is an ECDSA P-384 key, created by `device pair`
  before its window opens, so the fingerprint that command prints is the one the
  device pins. Nothing is signed at that point. P-384 with SHA-384 signatures is
  the curve of the internal CA and of the server certificate, for post-quantum
  margin. The device key in the signing
  request is ECDSA P-256 or P-384, the two curves accepted for devices. A device
  whose hardware keystore signs only with P-256, as the Secure Enclave and the
  platform keystores of phones do today, keeps pairing with P-256, and a
  keystore that offers P-384 can pair with it. The key never leaves the device
  in either case. Any other curve is refused. Its files live in a `devices`
  subdirectory of the state directory, created with mode 0700 (POSIX modes; on
  Windows the ACL inherited from the parent directory applies, and herrscher
  sets no ACL of its own). Creating the authority takes an exclusive lock file,
  `devices/authority.lock`, so a one-off command run while the daemon is up
  cannot write a key and a certificate that do not match. The state directory's
  own mode is left as it is. Each key file has mode 0600 and is written through
  a fresh exclusive temporary file, then renamed, and the directory is synced. A
  temporary file left by an interrupted write is removed under the lock at the
  next load. The key is written before the certificate. A partial pair is
  rebuilt when no device has been enrolled under it. Once a device that is not
  revoked is paired, a partial or absent authority is refused with a message and
  nothing is rebuilt, since replacing it would unpair the devices already
  signed. A revoked device no longer holds the authority in place. The server
  certificate signed by the authority is not a CA. A device pins the authority
  at pairing, so a server certificate reissued under the same authority needs no
  new pin.
- **Keys are not exposed by the commands, and that is all.** No command prints a
  key, and no log line carries one. This holds against the commands, not against
  a process of the same user: such a process can read the authority's key file,
  just as it can read `HERRSCHER_ANNOUNCE_KEY`. The user account is the boundary.
- **Certificates.** A client certificate is valid for thirty days and states that
  it is not a CA. The device renews it itself in the last third of that validity,
  as described in [Renewing a certificate](#renewing-a-certificate). The approval
  signs it and keeps it in the pairing window until the device collects it over the
  listener, then the window closes and the copy is gone. A window that expires
  before collection drops the certificate with it.
- **Expiry, revocation and retention.** A device that has not connected for thirty
  days is expired, and so is a device an operator revokes. Either refuses the
  certificate at every connection. `device revoke` keeps the device's role in the
  table, which does nothing while the device stays revoked. A device is removed
  from the registry, with its role, once it has been revoked for more than thirty
  days, or once it has been inactive for more than sixty days.
- **Journal.** The daemon logs an opened window with its name and role, a denial
  with the window's name, role and whether a request had redeemed it, an approval
  with the device's identifier and role, and a revocation with the identifier and
  role. A log line never carries the pairing code or a key.
- **Not yet.** The frontend of #319 (the pairing screen, the device key in the system keychain,
  the device's storage of the daemon's authority pin) is not in this daemon. The Go client checks
  that pin when it pairs, see `Pair`. The route choice itself is left to
  the client, see [Route announcements](#route-announcements).

### Who sees an approval

- The event socket trusts the uid of the daemon, as the
  command socket does: any process of that user, an agent included, reads the
  whole stream, the approvals and the text of every session. A device sees the
  stream only when its role may `session watch`: `viewer`, `member`, `operator`
  and `owner`. Such a device sees the approvals of every session, with the tool and
  its command or path clipped at 200 characters, and the outcome. A parameter
  declared secret is shown as `…` wherever it was written, as `--value X`,
  `--value=X` or a positional token, and its key stays. The declared secrets are the
  `value` of `env set` and `config set`, and the `mcp` of `agent create`. On a command
  that declares a clone URL, a positional URL is read as a clone and any other
  positional token is shown as `…`. On a command that declares a secret but no clone
  URL, every positional token is shown as `…`, URLs included. On a command that declares
  neither, a positional token is one word, not a command line: only the user and password
  of a URL and a token of a known shape are masked in it, so `use --token to auth` stays
  as it is. The `clone` of `session create` is not hidden
  whole: the user and password of a URL are removed, and its query and fragment are
  dropped, or replaced by `?…` when there was a query. So `https://u:token@host/r.git?access_token=x`
  is shown as `https://host/r.git?…`, while `git@host:r.git` stays as it is. A URL that
  does not parse but holds an `@`, a `?` or a `#` after its scheme is shown as `…`.
  `approve list` and the session overview show the same masked form.
  For a herrscher verb, the risk judge of the smart mode and the warnings it logs get
  that same masked form, so the secret values of those verbs reach neither the judge nor
  the daemon's log through the judge. The chat gateways of the session still get the subject
  clipped at 200 characters: the raw value of an `env set` reaches
  the chat, while the stream and `approve list` never show it. The warnings logged after
  `approve allow --always` use that same masked form too. When the subject of the request
  is shown masked (a secret value, or a clone URL that lost its credentials, query or
  fragment), `--always` writes no rule: the request is allowed this time only, and the
  daemon logs a warning that says so, since a rule would either keep the hidden part or
  match any value in its place. The `always` choice is not offered at all for such a
  request, so the menu shows the other choices only. `approve allow --always` still answers
  it, once, with that warning.
  A tool command (`Bash`, a hook, or the command of `session shell`), the `cmd` of
  `agent create`, `session create` and `session switch`, and the `subject` of
  `approve ask` are shown with their secret forms masked, on the stream, in
  `approve list`, to the risk judge and in the daemon's log. The rest of the command stays
  readable, byte for byte, so the operator can still judge it.
  The chat gateways still get the raw subject, clipped at 200 characters. The masked forms
  are these, and only these:
  - an option whose name holds a secret word, as `--api-key X`, `--api-key=X` or `--db-pass
    'X'`: its value becomes `…` and its name stays. The name is split on `-`, `_` and `.`
    (case ignored), so `--db.pass X` is masked, and a segment counts as a secret word in
    these ways. The long words `token`, `secret`, `password`, `passwd`, `passphrase`,
    `apikey` and `credential` count when the segment ends with them, so `--githubtoken` and
    `--sessiontoken` are masked. All but `token` also count in the plural, so `--secrets`
    and `--credentials` are masked. `token` has no plural on purpose: `--max-tokens 5` stays
    visible, because the token count of a model CLI is not a secret. The short words `pass`,
    `key`, `auth`, `bearer` and `cookie` count only when the segment is the whole word, so
    `--pass`, `--ssh-key`, `--auth-token`, `--oauth2-bearer` and `--session-cookie` are
    masked, but `--author` and `--load-cookies` are not. A segment that starts with
    `authoriz` or `authent` counts too, so `--authorization` and `--authentication-token`
    are masked. `--keyboard` and `--passes 3` stay visible. A name that ends in
    `cookie-jar` names a file and `Idempotency-Key` a request identifier, so these two
    segments are not read: `--cookie-jar jar.txt` and `Idempotency-Key: X` stay visible,
    while `--token-jar` and `--password-cookie-jar X` are masked. An option
    name written alone between quotes, as `"--token" X`,
    `"--token"=X` or a short option such as `"-H"`, `"-b"`, `"-u"` or `"-p"`, is read
    as the option it names. An empty value, as `--token= X`, is empty: `X` is the next
    word, a positional, and stays shown. An empty quoted value, as `--token "" X`, stays
    shown too;
  - an environment assignment `NAME=VALUE` whose name holds a secret word by that same rule,
    as `GITHUB_TOKEN=X` or `MYAPPSECRET=X`. `KEYBOARD=fr` and `MYAPP_TOKENS=3` stay visible.
    A quoted name, as in `env "GITHUB_TOKEN"=X` or `export 'GITHUB_TOKEN'=X`, is read the same way.
    A name with empty quotes after it or an escaped `=`, as in `env GITHUB_TOKEN""=X` or
    `env GITHUB_TOKEN\=X`, is not read as an assignment and stays visible.
    The password variables `MYSQL_PWD` and `SSHPASS` are masked by their exact name, while
    `PWD=/srv/app` stays visible.
    A query string parameter such as `?token=X` or `&token=X`, and the value of an option
    that sets a variable, as `--env=GITHUB_TOKEN=X`, are read the same way;
  - a value is a run of pieces read left to right: a double-quoted string, where a backslash
    escapes the next character; a single-quoted string; a backslash with the character after
    it; or bare characters that are neither a space nor one of `'"&;|`. The whole run is
    masked, so `--token "a\"b c"`, `--password=abc"def ghi"` and `TOKEN=abc'def ghi' cmd`
    each show `…` for every piece. A quote that is never closed runs to the end of the line,
    even when the line ends on a backslash. A backslash-escaped space stays part of the
    value, so `--token a\ b c` shows `--token … c`;
  - a quoted string that is not a secret value is read again as a command of its own, and
    its closing quote is kept, so `tool --msg "hi --token X"` shows `tool --msg "hi --token
    …"` and `bash -c "tool --token X"` shows `bash -c "tool --token …"`. Inside double
    quotes, `\"` and `\\` are read as a quote and a backslash, so `echo "tool --token \"a
    b\" c"` masks the whole `a b`, and the shown string keeps its escaping byte for byte
    around the masked part. When one double-quoted string holds two masked values, the
    text between them is shown with `\\` read as one backslash. Quotes are read
    three levels deep; a fourth level of nested quotes is shown as `…` whole, secret or not,
    so a deeply nested secret does not leak. A quoted string that starts with a secret
    option and `=` is one shell word, so everything after its `=` is masked, spaces
    included: `tool "--token=a b" c` shows `tool "--token=…" c`. A quoted string that starts
    with an assignment is still read as a script, so `bash -c 'GITHUB_TOKEN=x run'` keeps
    `run`, and `env 'GITHUB_TOKEN=a b'` shows its `b`. A
    line that already holds the private-use characters used to set the quoted strings aside
    is read with other ones, so a forged mark changes nothing. A quote left open inside
    nested quotes runs to the end of its enclosing string and joins the value before it, so
    `a "b 'c \"d 'e --token x' f\" g" h` shows `a "b 'c \"d 'e --token …" h`: more is
    masked, nothing leaks;
  - the value of an option with `=` or of an assignment that is not a secret is read again
    for a secret option or assignment nested in it, so `tool --args=--token=X` shows
    `tool --args=--token=…` and `FOO=GITHUB_TOKEN=X cmd` shows `FOO=GITHUB_TOKEN=… cmd`. Values are read
    three levels deep, so a secret behind a fourth `name=` stays visible;
  - a value that starts with one `-` is masked, as `--token -abc`; a value that starts with
    `--` is read as the next option, so `--token --keep` keeps `--keep`;
  - an `Authorization: Bearer X`, `Authorization: Basic X` or `Authorization: token X`
    header, and an `X-Api-Key: X` header, quoted or not. An escaped character such as `\"`
    belongs to the value, so `X-Api-Key:a\" x` shows `X-Api-Key:… x`;
  - on a line that names `curl` or `wget`, a header whose name holds a secret word by the
    option rule, given to a header option: `-H`, `-H` at the end of a group of short flags
    as `-sH`, `-H` attached to the header as `-HX-Auth-Token:X`, `--header X`,
    `--header=X` or `--proxy-header X`. A group of short flags counts only when its other
    letters are flags of curl that take no value, so `-HUser-Agent:X` is a header, not
    `-u`. The name may hold `-`, `_` and `.`, so `X_Auth_Token` and `X.Api.Key`
    count. The shell word after the option is read with its quotes taken out, so a value
    quoted whole, as `-H 'Cookie: session=a; theme=b'`, glued after a quoted name, as
    `-H "X-Auth-Token: "abc`, or in a `$'…'` string, where `\'` is an escaped quote, is
    masked up to the end of that word,
    and a quote still open there is closed: they show `-H 'Cookie: …'`,
    `-H "X-Auth-Token: "…` and `-H $'X-Auth-Token: …'`. Unquoted and spaced, as
    `-H X-Auth-Token: X`, the next word is the value and is masked. A value that starts
    with a scheme word, `Bearer`, `Basic`, `token` or `Digest`, keeps that word and masks
    the rest, so `-H "Authorization: Digest a=1, b=2"` shows
    `-H "Authorization: Digest …"`. A header with an empty value, or with a scheme word
    alone, stays as it is. Outside a header option, `name:value` is not read as a header, so
    `scp key:path/file .`, `docker run auth:latest` and `echo 'token:refresh'` stay
    visible. A line that names neither `curl` nor `wget` keeps `grep -H 'token: x' f`
    visible, but every `-H` after the `curl` or `wget` word is read as a header option, so
    `curl a; grep -H 'token: x' f` masks the grep pattern;
  - the `-p X` option of `mysql`, `mysqldump`, `mysqladmin` and `sshpass`, spaced as `-p X`
    or attached as `-pX`, when the command names one. A quoted attached form, such as
    `mysql "-p$(echo a b)" db` or `mysql "-pSEC"RET db`, shows `mysql "-p…" db`: the whole
    word is masked and the words after it stay. One or more empty `""` or `''` at the start
    of a word, as in `mysql ""-pX db` or `mysql ''""-pX db`, are read as nothing, and so are
    empty quotes inside a header value, as in `Authorization: Bearer ""X`. Elsewhere in a
    word they stay as written. The command word must stand at the
    start of the line, after a space, a quote, a backtick, `;`, `&`, `|`, `(`, `/` or `\`,
    and be followed by a space or the end of the line, so `cp -p a mysql-backup` keeps its
    `-p`. A backtick also ends a value and counts as a boundary before an option or a
    variable, so a command substitution in backticks is read like one in `$(…)`.
    A value that is or holds a `$(…)` substitution counts as one value, spaces included, so
    `mysql -p $(echo -n X) db` and `-H "X-Api-Key: $(cat key)"` hide the whole
    substitution. One level of parentheses inside is read, as in `$(echo $(cat f) x)`,
    and a quoted string or an escaped character inside it is skipped, so `$(echo "a)" X)`,
    `$(echo \) X)` and `$(echo \"X\")` stay one value;
    deeper nesting shows the words after the first space. Inside a double-quoted string a
    substitution is read as one piece, so `"X-Api-Key: $(echo "a b")"` hides `a b`. An
    unclosed `$(` is read as plain words.
    This rule holds for every command named here, `curl` and `wget` included: the name is
    read in any case, with an optional `.exe` and an optional closing quote, so
    `curl.exe`, `"curl"`, `\curl` and `CURL` count. Only the options after the command
    word are read, so `docker run -p 3306:3306 mysql` and `ssh -p 22 db; mysql -p X db`
    keep the first `-p`. In the spaced
    form the value cannot start with `-`, so `mysql -p -h host db` stays visible, while the
    attached form masks any value;
  - the password of `curl -u user:pass` or `curl --user user:pass`, and of the proxy
    forms `curl -U user:pass` and `curl --proxy-user user:pass`, spaced, quoted, attached
    as `-uuser:pass`, at the end of a group of short flags as `-sSu user:pass`, or with an
    equals sign. Only the part after the first `:` outside a `$(…)` substitution is
    masked, up to the end of the value, and a quote opened before the user is closed again,
    so `curl -u 'user:pa'"ss"` shows `curl -u 'user:…'`. A quote is closed after the `…`
    only when it is still open at the `:`, so `curl -u "a"b:c` shows `curl -u "a"b:…`, and
    a `$'…'` string counts its `\'` as escaped, so `curl -u $'a\':b' x` shows
    `curl -u $'a\':…' x`. A
    value with a `:` inside a substitution before that one, or whose only `:` sits in a
    substitution, such as `curl -u "$(echo user:pw)"`, is masked whole. A value without
    `:`, such as `curl -u user`, stays visible as a user name, `$(…)` included. The user
    part before the `:` is read again for the other forms, so
    `curl -u "$(mysql -p X -e 1):pw"` shows `curl -u "$(mysql -p … -e 1):…"`. It applies
    after the `curl` word, wherever that word stands in the line, so `echo curl -u a:b`
    shows `echo curl -u a:…`;
  - the value of `curl -b`, as `--cookie` is masked: spaced as `-b 'session=X'`, attached as
    `-bsession=X` or at the end of a group of short flags as `-sb X`, on a line that names
    `curl`. The whole value is masked, a cookie file name included;
  - a URL whose authority, the part before the first `/`, holds an `@`: a URL with a user
    and a password is reduced as a clone URL is, and one that does not parse is shown as
    `…`, so a password that holds `%`, `#` or a bad port does not leak. A quoted string that
    starts with such a URL is read as one URL, spaces included, so `"https://u:pa ss@h/r"`
    shows `"…"`. The authority is
    read up to the first `/` only, so a URL with an `@` in its query and no `/` before it,
    as `https://host.example?x=a@b`, is shown as `…` too: masking too much beats a leak. Each
    `scheme://` inside a word starts a URL of its own, so a URL with credentials nested in
    the query of another, as `https://h/cb?next=https://u:p@h/x`, shows
    `https://h/cb?next=https://h/x`;
  - a token of a known shape anywhere in the command, even right after a `-`: the prefixes
    `ghp_`, `gho_`, `github_pat_`, `glpat-`, `xoxb-`, `xoxp-`, `sk-` and `AKIA`, followed by
    at least 16 characters of the token. Inside a quoted URL, a token of a known shape is
    masked before the URL is reduced.

  The whole line is read again until it no longer changes, at most four times, since
  masking one value can reveal another form; a line still changing after four reads is
  shown as `…`. A masked line read again is shown as it is.

  A path that follows a secret name is masked too, on purpose: `PASSWORD_FILE=/path` and
  `--key-file path` show `…`, because the name says the value is secret and the heuristic
  does not tell a file path from a secret.

  This is a heuristic of defense in depth, not a guarantee: it masks the forms listed above
  and no other. A secret written another way, such as a bare positional value or a token of
  another shape, is still shown. A word cut by quotes or backslashes is not joined back
  before it is read, so `--to"ken" X`, `TO"KEN"=X` or a known token split by quotes stays
  visible: such a split is a deliberate disguise, not a secret typed by mistake, and it is
  out of reach of this heuristic. A command without a secret, and with at most three levels
  of nested quotes, is shown exactly as it was typed, so `--keep`, `--author`,
  `KEYBOARD=fr` and `--passes 3` stay visible.

  A one-shot seed's approvals are published under its own name. The stream keeps its events in memory
  only, up to 512 per session and 1 MiB per session, for 64 sessions at most. A late
  subscriber replays them, and an approval answered meanwhile replays with its
  outcome, so it is not shown as still waiting.

### Shell administration from an agent

- A Bash command that may administer
  herrscher's devices or roles, or that may run code it builds at run time,
  needs a person's decision. This is a heuristic defence in depth, not a security
  boundary: the agent runs under the same user as the daemon, so a process of that
  user can do what the daemon can. Five rules decide it. Each over-blocks on
  purpose, and a match only asks a person, it is not evidence of an attack. The
  rules hold in every mode, `bypass` included.
  Words split on spaces, tabs, line breaks, the shell operators (`|`, `&`, `;`,
  `(`, `)`, `{`, `}`, `<`, `>`, backticks), `$(`, and quotes are ignored by rules
  2 to 5. A word counts by its base name, so `/bin/sh` counts as `sh`. A `$` that
  cannot start an expansion, because it ends the command or is followed by a
  character other than a letter, a digit, `_`, `{`, `(`, `[` or a special
  parameter, is a literal and is dropped before rules 2 to 5, so
  `go test -run 'TestX$'` and `grep -e 'foo$'` are not caught. Outside quotes,
  `$'` and `$"` stay.
  1. **Administration.** The command, with every ASCII character that is not a
     letter removed (backslashes, quotes, `$`, braces, digits, punctuation and
     line breaks included), contains `herr` or `scher` together with `xargs`,
     or it runs herrscher (the name spelled out, a shell glob that expands to
     it such as `/bin/herr*` or `/bin/herr[s]cher`, or a path holding both
     `proc` and `exe`, such as `/proc/self/exe`) followed by a write: `approve`
     with `mode`, `allow` or `rule`; `session set-mode`; `session create` with
     `--approvals`; `config set` on an `approvals.` key; `host trust`; `host
     set` with an `--allow-` option; `host add` with `--host-key`; `person
     add` or `person link`; `vault set`, `vault rm`, `vault rotate` or `vault
     export`; `skill approve` or `skill reject`; `role grant` or `role revoke`; `connection add`,
     `connection remove` or `connection default`; `device pair`,
     `approve`, `deny` or `revoke`; `mcp` with `add`, `remove`, `restart`,
     `import`, `enable`, `disable` or `rule`; `<famille> add` with `--default`,
     which makes its connection the default; or `grant` under any connector
     family, such as `herrscher drive grant`. Reads such as `approve rules`,
     `role list`, `role show`, `connection list`, `device list`,
     `mcp list`, `vault list`, `person list` or `drive log` are left to the rules.
     `herrscher` counts wherever it stands in the command, so a redirection before
     it, a wrapper such
     as `find -exec`, `ssh` or `docker exec`, a pipe into a shell, a line break
     inside a string, a line continuation (a backslash at the end of a line, as in
     `herrscher vault \` then `set x` on the next line), a name given as the value
     of a variable or of a git option (`GIT_EDITOR="herrscher vault set x" git
     commit`, `git -c alias.x='!herrscher vault set x' x`), or a script written and
     run in the same command (`echo 'herrscher approve mode s1 bypass' > plan.sh &&
     sh plan.sh`) all ask a person. The family and the verb must sit in the same
     simple command, up to the next operator. A backquote glued to a word of the command (``herr`:`scher approve
     mode``) asks a person too, since its name cannot be read statically. A word
     named `herrscher` and a word holding `$`, a backtick or a glob character
     (`*`, `?`, `[`) in the same simple command count as well, since the expansion
     may spell the verb (`V=dev; W=ice; herrscher $V$W list`, or
     `herrscher r* grant`). Known false positives, accepted so that no write is
     missed: a text that only cites a write asks a person, such as
     `rg "herrscher approve mode" docs`, `git commit -m "fix herrscher approve
     mode"` or ``gh pr create --body "see `herrscher device pair`"``. The person
     confirms it and nothing is lost. `cherry` contains `herr`, and a proper name
     such as `Fischer` contains `scher`, so either one next to `xargs` also asks a
     person. Cited reads (`grep "herrscher device list" docs`) and free text
     without a family and a write verb (`git commit -m "herrscher: docs vault"`)
     stay under the rules.
  2. **Decoder.** The command holds a decoder anywhere, whatever runs its output:
     after a `|`, after options, inside `$( )`, after `< <(`, behind a wrapper,
     inside `{ sh; }`, or after a line break. The decoders are `base64` (with `-d`
     or `--decode`), `base64_decode` (PHP), `b64decode` (Python), `decode_base64`
     (Perl), `base32`, `a2b_base64` and `a2b_hex` (Python `binascii`), `codecs`
     (Python `codecs.decode`), `xxd`, `od`, `uudecode`, `openssl`, `rev`, `atob`,
     `unhexlify`, `fromhex`, the decompressors `gzip`, `gunzip`, `zcat`, `xz`,
     `unxz`, `xzcat`, `lzma`, `unlzma`, `bzip2`, `bunzip2`, `bzcat`, `zstd`,
     `unzstd`, `zstdcat` and `lz4`, `echo` with `-e` in any short option group
     (`-e`, `-ne`, `-en`, `-n -e`), `printf` with a `\x` or octal escape in its
     format, and `$'`.
  3. **Expansion in command position.** The first word of a simple command contains
     `$`, a backtick, a glob character (`*`, `?`, `[`, `]`) or a brace list comma
     when that word starts a command: at the start of the line,
     after `|`, `;`, `&`, `&&`, `||`, `(`, `{`, a backtick or `$(`, after the
     keywords `then`, `do`, `else`, `elif`, `if`, `while`, `until`, `exec`,
     `coproc` and `!`, or after assignments (`X=1 $X`). So `$X list`, `"$X"`,
     `/usr/bin/base[6]4` and `{base64,-d}` are caught, and `ls $HOME` is not.
     The wrappers are `env`, `nohup`, `sudo`, `doas`, `exec`, `time`, `xargs`,
     `nice`, `ionice`, `setsid`, `flock`, `timeout`, `stdbuf`,
     `command`, `builtin`, `watch`, `chroot`, `strace`, `ltrace`, `unbuffer`,
     `runuser`, `su`, `parallel`, `taskset`, `chrt`, `nsenter`, `unshare`,
     `firejail`, `systemd-run` and `script`. When a wrapper starts a command, any
     word of that simple command (up to the next operator) that contains `$` or a
     backtick also triggers the rule. Options and their arguments are not skipped, so
     `sudo -u root $X` and `timeout 5 $X` are caught, and so is `sudo sh $X`: the
     rule fails closed.
  4. **Code loaders.** `eval`, `source` and `.` in command position trigger when
     the command contains `$` or a backtick anywhere. `source ./env.sh`, `. ./run.sh`
     and `eval ls` do not.
  5. **Inline code from an expansion.** An option word that holds `$` or a backtick
     itself (`python3 -c"$X"`, `node --eval="$X"`) triggers. So does a short option
     group that ends in `c`, `e`, `r` or `p` in either case (`-c`, `-xc`, `-E`,
     `-r`, `-p`, which covers `find -exec` and `-execdir`), or `--eval`, `--print`,
     `--command`, `--exec`, `--execute`, `-Command` and `-EncodedCommand` in any
     case, when a later word of the same simple command contains `$` or a backtick.
     `find`'s `-ok` and `-okdir` count too. So `sh -c "$X"`, `php -r "$X"`,
     `node -p "$X"` and `pwsh -command "$X"` are caught. Plain file tools are left
     out of the option rule (`mkdir`, `cp`, `mv`, `rm`, `ls`, `ln`, `chmod`,
     `chown`, `touch`, `grep`, `rg`, `wc`, `sort`, `head`, `tail`, `cut`, `diff`,
     `du`, `df`, `stat`), so `mkdir -p "$DIR"` and `grep -e foo "$LOG"` are not.
  The rules leave these ordinary commands under the other rules: `cat "$FILE"`,
  `ls $HOME`, `echo $PATH`, `cd "$DIR" && go test ./...`, `echo aGk= | sh` (no
  decoder), and `go test ./... | tr -d '\r' && bash scripts/ci.sh`.
  Not covered, named so that nobody reads the list as complete:
  - a decoder or compressor outside the list, such as `basenc`, `ocaml`, or Ruby's
    `pack("m")` and `unpack("m")`, and a payload decoded that way then run
    directly (`basenc -d > x && chmod +x x && ./x`);
  - a program that executes code without a decoder and without an expansion, such
    as an editor or pager that escapes to a shell (`vim -c '!sh'`, or `less`
    followed by `!sh`), and `sed` with the `e` command (`sed '1e id' notes.txt`);
  - a program outside the wrapper list that runs one of its arguments as a
    command, and an interpreter option outside the rule 5 list, when no decoder is
    present;
  - a name built at run time by an interpreter or a script, such as
    `python3 -c "import os; os.system('her'+'rscher vault set x')"`, `node -e` with
    `'her'+'rscher'`, or `perl -e 'system("her"."rscher vault set x")'`: no whole
    herrscher word appears in the text, so it is not caught;
  - a copy or a link of the herrscher binary under another name, run by its path,
    such as `cp "$(command -v herrscher)" x && ./x device pair` or `ln -s
    "$(which herrscher)" h && ./h device pair`: the name holds no herrscher word;
  - an alias or a shell function defined earlier in the session whose body names
    herrscher, when a later command uses only its short name;
  - a script or a command that runs the copy through a placeholder, such as
    `cat name | xargs -I{} ./x {} device pair`, for the same reason;
  - a file downloaded and run directly (`curl ... -o tool && chmod +x tool && ./tool`).
  The list is a heuristic for defence in depth, not a security boundary: it catches
  only the spellings it names, and a process of the same user can always do what
  the daemon can. The real guarantee for these cases is an authorization enforced by
  the daemon, not text analysis: the rules warn a person before a write, they do not
  stop an agent that deliberately hides its command.
### Renewing a certificate

A device renews its own client certificate, without an operator, over a connection
that its current certificate authenticates. It opens the `renew` channel and sends a
new certificate request. The daemon checks the request, signs it for the same device
identifier and role, records the serial, the key fingerprint and the expiry of the new
certificate in place of the old ones, and replies with the new certificate and the
authority. `Renew` in the `devicelink` package is the device side of the exchange. It
pins the authority as pairing does, and it refuses a certificate that the pinned
authority did not sign for the new key.

- **Window.** A renewal is accepted only in the last third of the validity, which is
  the last ten days of a thirty-day certificate. Before the window the daemon refuses
  the renewal with the generic `refused` reason and writes nothing. `RenewalDue` and
  `Credentials.RenewalDue` give a device the same answer on its side.
- **One certificate per device.** The record holds one certificate per device, so there
  is never an interval in which two certificates are valid. Once the new one is
  recorded, the old one stops authenticating at once, not at its expiry: its next
  connection is refused as a certificate mismatch, even when the device renewed with the
  same key, and an open connection that used it is closed within a second. The cost is
  that a reply lost on the way leaves the device with a certificate that is refused, so
  it pairs again. A device that keeps its credentials on disk must write the new
  certificate atomically, a temporary file then a rename, and only then count the
  renewal as done.
- **Pairing limit.** A pairing lasts one year from the approval, the constant
  `maxDeviceLifetime`. No renewal runs a certificate past that limit: the expiry of the
  renewed certificate is cut to it. Once the limit is reached the certificate expires,
  it is refused with the `certificate_expired` reason, and the device pairs again with
  `device pair`, then `device approve` on the operator's side. The limit bounds how long
  a stolen certificate and its key stay useful without a revocation: whoever holds them
  can renew only until the limit.
- **Expired certificates.** A certificate past its expiry, whether its own or the pairing
  limit, cannot be renewed. Every channel refuses it with the `certificate_expired`
  reason, and the operator's text says to pair the device again, as above.
- **Revocation.** A revoked device is refused before any channel opens, whatever the
  window.
- **The request.** The daemon checks that the request is signed with the key it
  carries, and it ignores the subject and the names the request asks for: the new
  certificate names the authenticated device identifier and no other name. The key must
  be ECDSA P-256 or P-384, as for pairing.
- **Budget.** Each device has three renewal attempts in a burst and then one every ten
  minutes. Only an attempt from an authenticated device that is in its window takes from
  that budget, so a device outside its window, or one whose certificate is refused,
  cannot use up the budget of another device. An attempt past its device's budget is
  refused as busy. The budget is kept per device for every route together, so the local
  and the tailnet route draw on the same one. An attempt takes from the device budget
  only once the guard admits it, so a guard refusal spends nothing. A guard caps all
  devices together at thirty attempts in a burst, refilled at one a minute. A device whose budget has refilled is forgotten, so the table stays
  bounded. The budget bounds the writes: an attempt that takes from it writes the state
  file, whether it renews or fails on the request, while a refusal before the window
  writes nothing.
- **Tailscale route.** A renewal over the tailnet route goes through the same checks as
  any authenticated connection there. The pinned tailnet node must match, and a device
  paired outside the tailnet is refused.
- **Listing and journal.** `device list` shows the expiry of each certificate and the
  pairing limit. It marks a certificate in its window as renewal due, an expired one as
  expired, and a pairing in its last renewal window as approaching its limit. The daemon
  logs each renewal with the device identifier and the new expiry, never a key.
- **Link lifetime.** `device list --json` carries `linkSeconds`, the length in seconds of
  a pairing link once opened, read from the daemon's pairing window and never copied.

## Network listener

The daemon serves paired devices on a TCP address over mutual TLS. It is off by
default: the `deviceListen` key of `config.json` names the address as `host:port`,
and the empty value opens no socket. An address that is not `host:port` with a port
from 1 to 65535 is read as empty: the daemon starts without the listener and warns
once at start. When an address is set, the daemon checks the
listener before it starts anything else. It refuses to start if its device authority
cannot provide a valid server certificate for the address, and the refusal names the
cause. It refuses an address with no host or an unspecified one such as `0.0.0.0` or
`::`, because no device could check a certificate for an address it does not reach:
name the host devices reach, as an IP address or a DNS name. It never falls back to
listening without TLS.

The connection, in order:

- The TLS handshake requires TLS 1.3, and the only key exchange the daemon accepts is
  `X25519MLKEM768`: a client that offers only `X25519` is refused. The daemon presents its server certificate,
  signed by the device authority and valid for one year, followed by the authority
  certificate. The server certificate names the configured host (as an IP address or a
  DNS name) and the loopback addresses, and with the tailnet route the tailnet addresses
  and name (see [Tailscale route](#tailscale-route)). It is reissued when those names
  change, under the same authority, so the pin of the authority still holds. A client may present a
  client certificate. The handshake does not judge it: the daemon verifies it against the
  authority and its own clock before it serves the connection, so an expired certificate
  gets its `certificate_expired` reason and not a TLS alert.
- **Pairing.** A connection without a client certificate can do one thing: pair. It
  sends one JSON line, `{"code": "<pairing code>", "csr": "<base64 DER request>"}`.
  The daemon redeems the code with the same limits as `device pair`: five wrong codes
  close the window, and a window lasts ten minutes. Once `herrscher device approve`
  has run, the same connection, or a new one that sends the same code and request,
  receives the signed certificate and the authority certificate. The window then
  closes, so the code cannot be used twice. Until the approval, the daemon answers
  `pending` after thirty seconds and the device asks again. Nothing else is served
  without a client certificate: any other first line is refused.
- **Refusals.** Every refused code gets the same answer, `refused`, whether the window
  is closed, expired, already redeemed or the code is wrong. The daemon's log keeps
  the reason for the operator, so an unknown client cannot learn whether a window is
  open. Five wrong codes close the window, so an anonymous client can close a window
  it does not know by sending five wrong codes within its ten minutes. That denies
  the pairing without opening anything: the operator opens a new window with
  `device pair`. Pairing attempts pass a budget of ten at once, refilled at one every
  six seconds, and an attempt past the budget gets `busy`. At most sixteen connections
  may be unauthenticated at once. A connection beyond that is closed at once.
- **Pre-authentication slots.** The sixteen slots are held by every connection that has
  not yet authenticated. A connection that stays silent holds its slot for at most ten
  seconds, the handshake and first line limit below. A connection that starts a pairing
  and waits for approval holds its slot for up to thirty seconds more, while the daemon
  answers `pending`. A client that opens sixteen such connections therefore keeps the
  listener from accepting any other unauthenticated connection for that long. This
  denial of service is not prevented: it costs an attacker nothing but connections,
  and it ends by itself when the slots are released. A connection that has authenticated
  releases its slot at once, so a paired device is never blocked by it.
- **Timeouts.** A connection must finish its handshake and send its first line within
  ten seconds, or it is cut with a `malformed` answer. A first line longer than 8 KiB
  is refused as `malformed`.
- **Device channels.** A connection with a client certificate opens with one line,
  `{"channel": "command"}` or `{"channel": "events"}`, and the daemon answers
  `{"status": "open"}` or a refusal. A command channel then speaks the protocol of
  the local command socket: one request line with `argv`, one answer line. An events
  channel then streams events as the event socket does. Commands run as the principal
  `device:<id>`, so the role of the device decides what it runs, and the answer
  barrier of the approvals (`RequiresHuman`, `refuseUnsafeAnswer`) applies to it as
  it does to any caller that is not the local operator. A device whose role does not
  watch sessions is refused on the events channel.
- **Revocation and expiry.** A device that is revoked, or that has not connected for
  thirty days, is refused before its channel opens. A connection that is already open, on either
  channel, is closed within a second of the device's revocation or expiry, and its
  event subscription is released with it. A renewal closes the connections that
  authenticated with the certificate it replaces, in the same way.
- **Last seen.** Each authenticated connection records the device as seen, so
  `device list` shows when it last connected. The record is written once per
  connection, not per command.

Secrets through a device. The write-only guarantee covers the secret values that
herrscher manages itself: the values of `env`, the key references of `config`, and
the presence of the tokens that `agent show` reports. `env get` shows a secret key as
`(set, hidden)` whatever the role, and `env set` and `env unset` write a secret without
returning it. A device runs those verbs only if its role does. The tests run the verbs
of the env, device, role and schedule families as an owner device and check that the
value of a known secret appears in no answer.

Nothing filters the content of transcripts and lists. `session log`, `history`,
`scrollback`, `watch`, `approve list`, `approve rules`, `memory search`,
`memory show` and `schedule list` print what they read. A secret that appeared in a session, a
transcript, a memory, an approval rule or a schedule is therefore readable by any
device with at least the `viewer` role. Keeping such a secret out of sessions is
the operator's job, and no device guarantee covers it.

The other verbs have not been checked against the rule for managed secrets, so this
document does not promise that no verb can print a secret.

Limits of this first version:

- **Trust on pairing.** The device trusts the daemon it pairs with only because the
  operator typed the daemon's fingerprint, which the operator read from the daemon's
  screen. Once paired, the device accepts only a daemon whose authority matches that pin. The pairing code is not what protects the exchange: it only opens the window.
  A device that is given the wrong fingerprint refuses the daemon and sends no code,
  so an attacker in the middle gets nothing from the device. Keep the window short and
  close it with `device deny` when a pairing is not expected.
- **Secrets in transcripts and lists.** As described above, a secret that a session
  printed is visible to every device that can watch sessions. The write-only guarantee
  does not extend to it.
- **Pre-authentication slots.** Sixteen unauthenticated connections can hold the
  listener for up to thirty seconds at a time, as described above.
- **Client library.** `devicelink.Pair(ctx, addr, code, pin, key)` takes the pin the
  operator typed, and `devicelink.Dial` opens a channel with the credentials it
  returned. They are the Go reference for the protocol, not a command for devices.

## Tailscale route

The device listener can also serve devices on the tailnet. The route is off by
default. The `deviceTailscale` key of `config.json` takes a `port`, and the default
`{"port": 0}` opens no socket. A port outside 0 to 65535 is read as 0, with a warning
at start. With a port set, the daemon listens on the tailnet
addresses of this node, IPv4 and IPv6, and never on `0.0.0.0`. It reads those
addresses from the local API of tailscaled, the same socket that discovery reads,
so the config names only the port.

When the route is on, the daemon refuses to start if tailscaled is absent or stopped,
or if this node has no tailnet address. The refusal is a typed error, translated like
the others. The daemon never falls back to another interface.

The server certificate names the tailnet addresses and the node's MagicDNS name, the
`DNSName` of the status without its trailing dot. It is issued under the same
authority as the local route and reissued when those names change, so both routes
present one certificate.

The connection, on the tailnet route, in order:

- **Peer identity.** Before reading anything, the daemon asks tailscaled, through
  `whois`, which node and user own the peer address. A peer that tailscaled does not
  know is closed at once, pairing included. An error from `whois`, or no answer within
  three seconds, also refuses the connection.
- **Certificate.** The rest is the protocol of the local route: pairing, the command
  and events channels, the roles, revocation and the pre-authentication slots are the
  same code. A client certificate is verified against the authority.
- **Node pinning.** A device paired through this route keeps the stable ID of the
  node it paired from and the login of that node's user. On this route, a connection
  presenting a valid certificate from another node of the tailnet is refused, so a
  certificate copied to another machine does not work there. The local route does not
  pin (see below). `device list` shows the route, the node and the login of each
  device.

What each check establishes:

- Tailscale establishes that the peer is a node of this tailnet, and tailscaled
  attributes an address to a node and a user. The daemon trusts that answer and does
  not read the tailnet's access rules.
- The certificate establishes that the device holds a key that the daemon's authority
  signed for an approved device.
- Together, a connection comes from the node the device paired from, and the device
  holds its certificate. Neither check is enough alone.

A device paired outside the tailnet, through the local route, has no node. The
tailnet route refuses it, because accepting it would let its certificate work from
any node of the tailnet. Such a device keeps working on the local route, and an
operator who wants it on the tailnet pairs it again through the tailnet route.

Node pinning applies to the tailnet route only. The local route does not ask
tailscaled and does not compare nodes: a device that paired over the tailnet is
admitted there on its certificate alone. The `route ssh` path reaches the device
through the local loopback, so it depends on this and keeps working for such a
device. An operator who needs the node guarantee for every connection must not
place `deviceListen` on an address that the network can reach. Keep it on the
loopback, or leave the tailnet route as the only one that serves the device.

The identity is also checked while a connection stays open. Every 30 seconds, the
daemon asks tailscaled again who owns the peer address. The connection closes when
that `whois` fails, times out, or answers with a node other than the one the device
paired from. A connection whose node leaves the tailnet therefore closes within that
interval. Revoking or expiring the device closes the connection too, as on the local
route.

## Route announcements

The daemon says which routes it serves, so that a client can pick one that works. The
`routes` verb lists them, and the `issued` reply of a pairing carries the same list.

- `direct`: the local listener (`deviceListen`), with the `host:port` it is bound to. A listener
  bound to every address (`:7443`, `0.0.0.0:7443`, `[::]:7443`) is announced as `:7443`: the
  client keeps the host it reached the daemon by and takes the port.
- `tailscale`: the tailnet route, with one `host:port` per tailnet address it is bound to.
- `ssh`: `herrscher proxy` over ssh. It has no address, since the client knows its own ssh
  target. It is announced on Unix only.

Each route carries a `preference`, a hint only: direct first, then tailscale, then ssh.
A route is listed only once its listener has started. A listener that fails to start
stops the daemon, so a route that never started is never announced.

`authority` is the SHA-256 of the device authority's key, the value a device pins. It
appears when a TLS route is served, so a client checks the same authority whichever
route it takes.

Nothing else leaves the daemon through this verb or this reply: no user name, session
name, version, path or secret. The routes reply has only the fields above.

The `routes` verb is read-only. Every paired device may run it, with the viewer
role, on every route, the ssh one included.

The addresses are those the listeners were bound to at startup. A tailnet address that
changes afterwards is not followed: restart the daemon to bind the new one.

## Audit

Every command a device sends on its command channel leaves one audit entry, on the
local route and on the tailnet route alike. The entry is written to the daemon log, at
Info level, as a `device command` line with these keys: `device` (the device ID), `name`
(the name given at pairing, empty when there is none), `role`, `route` (`local` or
`tailnet`), `verb` and `subverb`, `outcome`, and `duration`.

A line that is not a valid request, because it is not JSON or its `argv` is empty, leaves
an entry too, with the verb `unknown` and the outcome `error`. Its content is never logged.

The `role` is one of `owner`, `operator`, `member` or `viewer`. The value `none` is the
role of a principal that holds no role at all. A device never has it: a device with no
grant is a `viewer`, so no device entry carries `none`. It is there only so that the
field is never empty.

The outcome is one of:

- `accepted`: the command ran.
- `refused_role`: the device's role does not run the command. A device with no grant is an
  `viewer`; grant it a role with `role grant`.
- `refused_human`: the command is an answer that only the owner may give, such as an
  approval about the devices or the roles. An `operator` is refused here, and the entry
  carries the role `operator`.
- `error`: the command ran or was looked up and failed, including an unknown verb, a line
  that is not a valid request, and a command the device cut off by hanging up.

When the device hangs up while its command runs, the command's context is cancelled. A
command that stops because of it returns an error, so its outcome is `error`. A command that
finishes anyway keeps the outcome its result gives. If a command panics, the daemon stops
and writes no entry for it: the audit does not recover panics, by design.

The verb is the name the command registry resolved, never the text the device typed. A
verb the registry does not know is recorded as `unknown`, so a mistyped secret in the verb
position does not reach the log either.

**Never logged:** the arguments of a command, their values, and any secret. `env set`
records the verb `env` and the subverb `set`, nothing after them. A secret written
through a device appears in no audit entry, no span and no counter. The tests hold this
against the log, the span and the counts.

When an OpenTelemetry exporter is configured (see [Turn telemetry](env.md#turn-telemetry-opentelemetry)
in the environment reference), each device command is also one span, named
`herrscher.device.command`, of kind server, with the same fields under stable attribute
names:

- `herrscher.device.id`, `herrscher.device.name`, `herrscher.device.role`,
  `herrscher.device.route`;
- `herrscher.command.verb`, `herrscher.command.subverb`, `herrscher.command.outcome`.

The span starts when the daemon begins the command and ends once the command has run, so its
duration is the duration of the command. Only an `error` outcome marks the span as failed: a
refusal is the access working, not a fault. The export only queues the span, so the command
never waits for the collector. A daemon without an endpoint opens no connection and exports
nothing; its log line is written either way.

Counts are kept per outcome and per role in the in-process counter `device_commands`, which
the health snapshot shows (see [Health](observability.md#health-one-command-away)). It is not
an OpenTelemetry metric: the dependency set has no metrics SDK, and a second exporter for one
counter would split the export path in two. Its labels are the outcome and the role, never the
device, so its size depends on the number of roles and outcomes, not on the number of devices.
For a count per device, count the spans by `herrscher.device.id`.

Two choices sit outside the device audit:

- **Local socket commands are not audited.** The `local` principal (the operator at the
  shell) and the `session:` principals (sessions calling herrscher from their own socket)
  do not produce `device command` entries or spans. The case the audit answers is which
  device ran what; the operator and the sessions run many commands each turn, and a
  session's turns already reach the collector through turn telemetry.
- **Lifecycle events keep their existing log lines.** Pairing accepted or refused,
  renewal, revocation and a refused connection are already logged with a stable reason.
  They are not turned into spans or counts. A renewal, for instance, logs the device and
  its new expiry, and nothing more.

To turn the export on, follow [Turn telemetry](env.md#turn-telemetry-opentelemetry): the
device spans use the same endpoint, protocol and `OTEL_*` variables as turn spans, and the
`telemetry` key of `config.json` turns both off.
