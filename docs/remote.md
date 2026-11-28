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
A session forwarded by a build from before that change keeps dialling the old `/tmp`
paths while the new daemon listens in the new directory. Restart each remote session once after the upgrade to
forward the new paths. Until then its bridge cannot reach the daemon, and the
session shows no answer.

Three refusals replace a blind start: a host that was never provisioned, a host
running a different build than this daemon would ship, and `--clone` combined
with `--host`, since the forge client runs here and would clone onto the wrong
machine. `host check build1` says in four lines whether ssh, the binary, the
workspace and git are there.

## Trust model of remote sessions

A session on a remote backend is a runner over there, and the daemon keeps every
decision. What crosses the network and what stays here:

- **Crosses the network:** the prompt of each turn, as the backend receives it
  (its content and its settings). On an SSH placement, the remote environment also
  carries the session's name and its approval settings (mode, session, binary).
  The daemon's approval answers come back on the same connection.
- **Stays on this machine:** the session token (`HERRSCHER_SESSION_TOKEN`). It is
  never written into the remote environment, so no process on the remote side can
  answer an approval for any session. The local outbox path is dropped from the
  prompt, because it names a directory of this machine. A gateway model and an
  account are refused on a remote backend, since they resolve in this daemon's
  store.
- **Who decides an approval:** the daemon, always. The remote backend asks through
  the approval stream the turn carries, and the answer is the daemon's desk
  decision for that session. A turn that reaches the remote backend without an
  asker opens no approval stream, as
  `TestARemoteBackendWithoutAnAskerTakesThePlainPath` proves. An approval that
  reaches the transport proxy without an asker is refused, as
  `TestTheTransportProxyDeniesAnApprovalWithoutAnAsker` proves, so nothing is
  granted by default. A session's approvals reach the daemon desk over mTLS and
  the desk's decision comes back, as
  `TestAnApprovalOnTheRemoteTurnComesBackWithTheDaemonsDecision` proves.
- **Daemon unreachable:** a remote session needs the daemon's address and the
  backend's announcement to start. When the resolver cannot reach the remote
  backend, the turn fails with that error and nothing runs in its place on this
  machine.
- **Attribution:** the session's name reaches the remote environment on SSH, but
  the approval stream does not carry it. The daemon attributes each approval to
  the session whose turn asked it, through the asker bound to that turn in the
  daemon (`askerFor` in `core/host/approval_desk.go`), so the name is
  informational on the remote side and never the basis of a grant.

No token reaches a bridge on a remote machine: `remoteEnvBlock` does not carry
`HERRSCHER_SESSION_TOKEN`, so the bridge's local hook has no credential to present.
Its approvals go through the asker that the turn attaches (`core/bridge/approval.go`).


## Plugins on another machine

A plugin category can run in a plugin-host on another machine. Name the category
in `HERRSCHER_REMOTE` and point `HERRSCHER_NATS` at the shared NATS server. Two
settings guard it:

- `HERRSCHER_ANNOUNCE_KEY` authenticates the announcements a plugin-host publishes.
  Every host and plugin-host that exchanges them must hold the same secret of at
  least 32 random bytes, and a host with a remote category refuses to start
  without a valid one. The key signs announcements only: it neither encrypts the
  traffic nor grants a caller any right. The hub, its plugin-hosts and its bridges
  receive it. It is kept out of the environment the agent's vendor CLIs inherit,
  but processes running as the same user can still read it, from the `.env` file
  or from `/proc`, so the boundary is the user account.
- The gRPC connections use mTLS (`HERRSCHER_TLS_CA`, `HERRSCHER_TLS_CERT`,
  `HERRSCHER_TLS_KEY`). With mTLS configured, the host dials any address an
  authenticated announcement advertises. Without it, the host dials loopback
  addresses only, so plaintext traffic never leaves the machine.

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
  says how many were ignored. No daemon announces itself yet (see below), so
  this browse finds nothing on a network where no other herrscher publishes.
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

Every candidate is unverified, including a daemon that announces itself. Names
and addresses that come from the network are cleaned before they are shown:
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

### Announcement of a daemon: not published yet

Nothing announces a daemon today. The DNS-SD browse above is in place, but no
daemon publishes the service it looks for, and `device pair` does not publish
anything either. The announcement, its records and its ten-minute window are
therefore not part of this release. They come back with the wiring to
`device pair` (#323), behind a config flag that is off by default. Until then,
a machine on the local network is found only through the ssh configuration, the
tailnet or an address the operator adds by hand.

### What discovery never does

- It never trusts a machine it finds. A daemon on the local network still needs
  to be paired or added, and its key checked, before a session runs there.
- It never adds a host, and it never writes the ssh configuration or the tailnet.
- It never reads the content of a session, a token or a secret from a peer.
- It never checks a host key. Every ssh command the daemon runs for a host uses
  `BatchMode=yes` (`core/internal/runner/runner.go`), so ssh refuses an unknown
  host key instead of asking the operator, and nothing is accepted on first use.
  The host key must therefore already be in `known_hosts` before the command that
  uses the host. Pinning a key in the host record is not wired yet.
- The fingerprint shown with a candidate (`fp`, when a daemon announces one) is
  informative. Nothing compares it with the key the machine presents, so a
  matching or a different fingerprint changes nothing for the operator.
