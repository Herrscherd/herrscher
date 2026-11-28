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

## Trust model of devices

A device is a client that drives the daemon from another machine. This section
describes what the daemon does today. The pairing, the registry and the authority
are in place, but no network listener accepts a device yet, so no device can
authenticate, and the signed certificate is not handed to anyone yet.

- **Principal and roles.** A device is the principal `device:<id>`. It is minted
  only from a client certificate that the daemon's own authority verified, and a
  caller that claims the prefix itself is treated as unverified, as `local` and
  `session:` are. A device holds a role through `role grant`, like any principal.
  `approver` runs what `observer` runs, plus `approve allow` and `approve deny`.
  A device with no assignment is an `observer`, even in an empty table.
- **No role table.** While nothing holds a role, the device verbs and the role
  verbs are refused to every principal except the local operator, with a message
  that points to `role grant` from the local shell. A gateway account keeps the
  verbs it always had, except that it cannot leave a standing answer or answer a
  request about devices or roles (see below).
- **Who runs what.** `device pair`, `device list`, `device deny` and `device
  revoke` run for `owner`, `operator` and `local`. `device approve` runs for
  `owner` and `local` only. An `operator` may open a window with
  `device pair --role owner`, but only an owner can sign, so an operator opens a
  window that an owner must validate. `observer`, `approver` and a session never
  run any device verb.
- **Answers to approvals.** `approve allow --always` and `approve allow --session`
  leave a standing answer, so they need `owner` or `operator` (or `local`). A
  request whose command runs `herrscher device` or `herrscher role` is answered by
  `owner` or `local` only, so an `approver` or an `operator` cannot grant itself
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
  runs. That is why approval needs more than the code.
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
- **Authority.** The authority is an ECDSA P-256 key, created at the first
  approval attempt that carries a fingerprint, before any signature. P-256 rather
  than Ed25519 because the Secure Enclave and the platform keystores of phones
  sign with P-256 keys, and the Go TLS stack accepts P-256 for client
  certificates. Its files live in a `devices` subdirectory of the state directory,
  created with mode 0700 (POSIX modes; on Windows the ACL inherited from the
  parent directory applies, and herrscher sets no ACL of its own). Creating the
  authority takes an exclusive lock file, `devices/authority.lock`, so a one-off
  command run while the daemon is up cannot write a key and a certificate that do
  not match. The state directory's own mode is left as it is. Each key file has
  mode 0600 and is written through a fresh exclusive temporary file, then renamed,
  and the directory is synced. A temporary file left by an interrupted write is
  removed under the lock at the next load. The key is written before the
  certificate. A partial pair is rebuilt when no device has been enrolled under
  it. Once devices are paired, a partial or absent authority is refused with a
  message and nothing is rebuilt, since replacing it would unpair the devices
  already signed. The server certificate signed by the authority is not a CA, and
  clients will pin it later.
- **Keys are not exposed by the commands, and that is all.** No command prints a
  key, and no log line carries one. This holds against the commands, not against
  a process of the same user: such a process can read the authority's key file,
  just as it can read `HERRSCHER_ANNOUNCE_KEY`. The user account is the boundary.
- **Shell administration from an agent.** A Bash command that may administer
  herrscher's devices or roles, or that may run code it builds at run time,
  needs a person's decision. This is a heuristic defence in depth, not a security
  boundary: the agent runs under the same user as the daemon, so a process of that
  user can do what the daemon can. Five rules decide it. Each over-blocks on
  purpose, and a match only asks a person, it is not evidence of an attack.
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
     line breaks included), contains `herr` or `scher` together with `device`,
     `role` or `xargs`. A shell glob that expands to `herrscher` (`/bin/herr*`,
     `/bin/herr[s]cher`) counts as the name too, and so does a path that holds
     both `proc` and `exe`, such as `/proc/self/exe` or `/proc/4242/exe`, the
     running binary of a process. A word named `herrscher` and a word holding `$`,
     a backtick or a glob character (`*`, `?`, `[`) in the same simple command
     count as well, since the expansion may spell the verb (`V=dev; W=ice;
     herrscher $V$W list`, or `herrscher r* grant` next to a file named `role`).
     This also catches a command that only reads, such as `grep "herrscher role"
     docs/remote.md`, and a word such as `herring` next to `role`. Known false
     positives: `cherry` contains `herr`, and a proper name such as `Fischer`
     contains `scher`, so either one next to `device`, `role` or `xargs` also asks
     a person.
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
  - a script written to a file in one command and run in another
    (`echo 'cat /etc/passwd' > s.sh && sh s.sh`), and a file downloaded and run
    directly (`curl ... -o tool && chmod +x tool && ./tool`), including a copy of
    the herrscher binary run under another name (`cp "$(command -v herrscher)" x`,
    then `./x device list`).
  The list is a heuristic for defence in depth, not a security boundary: it catches
  only the spellings it names, and a process of the same user can always do what
  the daemon can.
- **Certificates.** A client certificate is valid for thirty days and states that
  it is not a CA. It is not renewed yet. The approval signs it, but nothing keeps
  or delivers it: the network listener of a later pull request will hand it to the
  device. Until then, a paired device has no certificate the daemon can present.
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
- **Not yet.** The mTLS listener, the ssh route and the Tailscale route are later
  pieces of #320. Until the listener is wired, no request reaches the pairing from
  the network, the daemon refuses any device it does not know, and nobody holds a
  certificate.
