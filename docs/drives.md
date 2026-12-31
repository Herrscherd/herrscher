# Drives

A session sees its worktree and its memory. A drive adds a folder of Google
Drive, Dropbox, OneDrive, Proton Drive, an S3 bucket or Cloudflare R2, with an access set for
each agent: none, read, write or send. The agent reaches it through its
[self tools](self-tools.md), and every write is put to you first.

Drives are the `drive` family of [connectors](plugins.md#connectors). The
[herrscher-rclone-drive](https://github.com/Herrscherd/herrscher-rclone-drive)
plugin declares the kinds and the operations `ls`, `read` and `write`, and
owns rclone; herrscher gives them their verbs, their tools, the access, the
questions, the local files, the journal and its quotas, as it does for every
connector.

## What it needs

herrscher drives [rclone](https://rclone.org), through the
herrscher-rclone-drive plugin compiled into the binary. Install it once
(`sudo pacman -S rclone`, `brew install rclone`, or the script of rclone.org)
and check it with `herrscher health`, whose `drives` line gives the rclone
version and the number of drives. `HERRSCHER_RCLONE` names another command,
split on spaces.

The plugin keeps its own rclone configuration, `drives/rclone.conf` beside
`state.json`, readable by you alone, and never touches the one in
`~/.config/rclone`. Every rclone it starts gets `--config` on that file and an
environment with every `RCLONE_` variable removed, so your own rclone setup
neither leaks in nor gets written.

Only rclone writes that file: `rclone config create` when you sign in,
`rclone config delete` when you remove a drive, and rclone itself when it
refreshes a token. Neither herrscher nor the plugin ever edits it. Every rclone run that may refresh a
token holds a shared lock, `drives/rclone.conf.lock`, and a sign in or a
removal holds it alone, so neither runs while a refresh may rewrite the file.
A sign in or a removal that waits closes a gate, `drives/rclone.conf.gate`,
that every new run passes first, so a steady flow of reads cannot keep it
waiting. A sign in in progress makes the verbs of the OAuth and Proton drives
wait until it ends.
An S3 or R2 drive never touches the file, so it takes no lock and never
waits.

The OAuth tokens and the Proton sessions live in `drives/rclone.conf`. The
drives keep signing in through rclone, so the host's own OAuth flow of
[plugins](plugins.md) is not used by them yet. An S3 or R2 drive never enters
it: its settings are kept with the drive in `drives/drives.json`, its secret in
the vault as `connector.drive.<name>`, and both reach rclone as `RCLONE_CONFIG_<NAME>_*`
variables in the environment of each run, which only your account can read.
The secret is written before the drive and forgotten after it, so a failure in
between leaves at most a secret no drive names, which is ignored and replaced by
the next add of that name, never a drive without its secret. No
token or key is ever in a worktree, in the arguments of a process, in an
approval question or on a gateway.

## Connecting a drive

`herrscher drive add` runs in your terminal, not in the daemon, so the sign in
and the secret stay between you and rclone. Typed in a session's shell, it goes
to the daemon instead and asks you, as [below](#a-session-asks-for-a-drive).
A connector kind that signs in with OAuth is the host's sign in instead of
rclone's: the terminal prints its authorization link and opens the browser, and
a session that asks for it gets the same link privately, after you allow it,
as [plugins](plugins.md) describes.

```bash
herrscher drive add gdrive --kind gdrive --folders Neublox,Karamon --agents read
herrscher drive add box --kind dropbox
herrscher drive add work --kind onedrive --folders Shared/Reports
herrscher drive add assets --kind r2 --account <cloudflare account id> --access-key <key id> --folders assets-bucket/game
herrscher drive add backups --kind s3 --access-key <key id> --region eu-west-3 --folders my-bucket/herrscher
herrscher drive add pd --kind proton --username alice@proton.me --folders Documents
```

- `--kind` is `gdrive`, `dropbox`, `onedrive`, `proton`, `s3` or `r2`.
- `gdrive`, `dropbox` and `onedrive` sign in through the browser: herrscher
  runs `rclone config create` attached to your terminal, rclone opens the sign
  in page and writes the token into herrscher's configuration. Google Drive
  gets the full `drive` scope, and OneDrive asks which drive to use.
- `s3` and `r2` use an access key. `--access-key` is the key id. The secret is
  typed in the terminal without echo, or read from the variable that
  `--secret-env` names; it is never a flag value, so it stays out of the shell
  history and the process list. `r2` needs `--account`, the Cloudflare account
  id, and derives its endpoint. `s3` takes `--region`, `--endpoint` for a
  store that is not AWS, and `--provider` (`AWS` by default, any provider
  rclone knows otherwise). An empty value, or one with a space or a control
  character, is refused.
- `proton` signs in to Proton Drive with `--username`, the password and, for
  an account with two factor authentication, the current code. Both are typed
  in the terminal without echo, or read from the variables that `--secret-env`
  (the password) and `--code-env` (the code) name, so neither is ever a flag
  value. herrscher hands the password to `rclone obscure -` on its standard
  input, then, under the exclusive lock, runs `rclone config create <name>
  protondrive username=<username>` and one stat of the root of the drive with
  the obscured password and the code as `RCLONE_CONFIG_<NAME>_PASSWORD` and
  `RCLONE_CONFIG_<NAME>_2FA` in the environment of that run alone. That
  environment is readable, for as long as the run lasts, by any process of
  your account through `/proc/<pid>/environ`, as `drives/rclone.conf` is;
  what it keeps out of is the process list other accounts see. rclone signs
  in and keeps the session it gets (its tokens and the key it derives) in
  `drives/rclone.conf`, and refreshes them itself. Neither the password nor the
  code is written anywhere: when Proton ends the session, the verbs fail with
  rclone's message, and you remove the drive and add it again. A sign in that
  fails removes the remote, so no half written remote is left.
- `--folders` lists the folders the agents see, comma separated, relative to
  the root of the remote (for `s3` and `r2`, the bucket comes first). Without
  it, the whole remote is exposed.
- `--peer-folder` names the one folder the drive offers to the other connectors,
  such as `Herrscher/Deposits`, relative to the root of the remote. A connector can
  add a new file to an existing folder under it, never overwrite or remove one. On
  Google Drive it can also give named addresses read access to one of its files, and
  take it back; Google sends them no mail. Without it, the drive offers nothing to
  another connector.
- `--agents` is the access of every agent the drive does not name, and of a
  session that runs no agent: `none` by default, `read` or `write`.

A drive name is 1 to 32 lowercase letters, digits, `-` or `_`. It is also the
name of the rclone remote.

## A session asks for a drive

A session cannot connect a drive by itself, but it can ask:
`drive add <name> --kind <kind> [--folders A,B] [--agents none|read|write|send]`,
through `herrscher_run` or `herrscher drive add` in its shell, which goes to the
daemon instead of running locally. It takes no secret: besides the name, the
kind, the folders and the default access, it takes only `--access-key`,
`--region`, `--endpoint`, `--provider` and `--account` for `s3` and `r2`, and
`--username` for `proton`. Any other parameter, such as `--secret-access-key`,
`--password`, `--2fa` or `--token`, is refused before you are asked anything,
so no secret reaches a question or a gateway. Every setting holds only ASCII
letters, digits and `.`, `_`, `/`, `:`, `@`, `+`, `=`, `-`: a quote, a
backtick, a `$`, a space or any other character is refused before the
question. A folder may hold what a drive path holds, spaces and accented
letters included (`Données/Mon Drive/Rapports 2025`), but never a backtick;
a control or invisible character, and a `..` segment, are refused as for any
drive path. The posted command quotes the folders for the shell and sits in a
fenced code block, so it carries nothing a shell or a Markdown renderer would
read otherwise. The bucket of an `s3` or `r2`
drive is the first segment of `--folders`, as for your own command. A name
the catalogue or the rclone configuration already holds is refused before the
question too.

Every `drive add` of a session is put to you, of a `steward` too, with the four
answers of [Approvals](approvals.md). Once you allow it:

- for `gdrive`, `dropbox` and `onedrive`, the daemon runs
  `rclone authorize <type> --auth-no-open-browser`, with no lock on the rclone
  configuration, so every other drive verb keeps running while it waits for
  you. rclone serves the sign in callback on `127.0.0.1:53682` of the daemon's
  machine. The daemon posts the link it prints for the operator alone, through
  each gateway bound to the session that can keep a message out of every
  session (the `OperatorPoster` port of the gateway): Discord marks the post so
  it never enters the channel context, the quoted reply of a turn or its own
  `channel read`, and Telegram, which never reads a message back, drops a
  forward of it. The daemon deletes the post once the sign in ends, done,
  failed or cancelled; a deletion that fails is tried once more, and if it
  fails again you are asked on the gateways, by a message without the link,
  to delete it by hand. Until it is deleted, the post is listed in
  `drives/operator-posts.json` (its gateway, conversation and message id, never
  the link), so a daemon stopped during a sign in deletes it when it starts
  again, through the same gateway. A list that cannot be read is moved aside as
  `operator-posts.json.corrupt` (readable by you alone) and a new one started,
  with one warning in the daemon's log. It never
  goes through a port a session reads back, on the events socket or in its
  journal, so neither the agent's result nor `session watch`, `session log`,
  `session history`, `herrscher attach` or a paired device ever shows it. A
  session none of whose gateways can do that is refused before you are asked, with the advice to add the drive
  from your terminal; a post that reaches no gateway ends the sign in at once. Open the link in a browser on
  the daemon's machine, or from another machine through a tunnel to that
  port, `ssh -L 53682:127.0.0.1:53682 <daemon host>`: the tunnel listens on
  your machine's loopback, so it serves both `http://127.0.0.1:53682` and
  `http://localhost:53682`, where Dropbox and OneDrive send you back, while
  rclone only listens on the daemon's loopback. One sign in runs at a time; a second is refused while
  the first waits. You have ten minutes. A call the agent cancels, or one that
  reaches the deadline, kills rclone, and nothing has been written.
  Once you signed in, the token rclone printed stays in the daemon's memory,
  and under a short exclusive lock the daemon checks again that neither the
  catalogue nor the configuration holds the name, then has rclone write the
  remote: `rclone config create <name> <type> config_is_local=false
  --non-interactive`, then `rclone config update <name> --continue` with the
  token as `RCLONE_RESULT` in the environment of that one run, never in its
  arguments, a log, the journal or the verb's output, and the default answer
  to each question rclone asks after it. A name taken while you signed in
  makes the add fail without touching the remote that took it; any other
  failure there removes the remote this add created. OneDrive takes the drive
  rclone offers first; to pick another, add it from your terminal.
- for `s3`, `r2` and `proton`, which need a secret only you type, nothing is
  recorded and rclone does not run. The exact `herrscher drive add` command,
  its non secret flags filled in and quoted for the shell, is posted on the
  session's gateways for you to run in a terminal on the daemon's machine, and
  the agent is told you were asked.

Each add a session runs, connected, failed or asked of you, is a line of the
journal under the session's incarnation, with the drive and the outcome
(`done`, `failed` or `requested`) and never a setting.

## Who sees what

The access is a matter of sessions. You, in your terminal, and a human of the
gateways, within what their [role](approvals.md#a-daemon-that-knows-who-is-calling)
lets them run, act on every drive.

`drive grant <drive> --agent <name> --access none|read|write|send` sets the access
of one agent, and `--agent '*'` the default. Only you grant it: a session is
never let run `drive grant`, not even with your approval, not even as a
steward, since it would grant itself rights. `drive list` shows each drive,
its kind, its folders and the access of each agent, never the settings of an
S3 or R2 drive. A session sees only the drives its agent can at least read,
with its own access and nothing about the others.

Every path is checked before rclone runs, and for a session before you are
asked anything. It is relative, slash separated, UTF-8, with no empty, `.` or
`..` segment, no backslash, no control character, and no invisible or format
character (bidirectional overrides, zero width characters, spaces other than
the plain one, variation selectors, private use characters), so two paths that
look the same are the same path. It must sit inside one of the exposed folders: `Neublox/a.md`
is inside `Neublox`, `NeubloxOther/a.md` is not. herrscher builds the rclone
location itself, `<drive>:<path>`, and passes it after `--`.

## The verbs

| Verb | What it does | A session |
|---|---|---|
| `drive list` | the drives and their access | runs it |
| `drive ls <drive> [path]` | one level of a folder, 1000 entries at most; the root of a drive with folders lists those folders | needs read |
| `drive read <drive> <path>` | the file as text, 1 MiB at most, refused when it is not UTF-8 or is a folder | needs read |
| `drive read <drive> <path> --to <file>` | copies the file, 64 MiB at most, into the session's worktree | needs read |
| `drive write <drive> <path> --from <file>` | sends a file of the session's worktree, 64 MiB at most | needs write, and asks you |
| `drive log [--drive d] [--agent a] [--session s] [--limit n]` | the journal, 50 entries by default | sees its own entries |
| `drive add <name> --kind <kind> ...` | connects a drive, or asks you to, see above | asks you |
| `drive grant <drive> --agent <name> --access <level>` | sets an access | never |
| `drive remove <drive>` | disconnects the drive and deletes its token or key | asks you |
| `drive usage` | the journal per session, per delegation tree and in all | never |
| `drive prune --session <name>` or `--gone` | removes the journal of a session, or of every session gone | never |

The self tools give `drive list`, `drive ls`, `drive read` and `drive log` a
tool each (`drive_list`, `drive_ls`, `drive_read`, `drive_log`). `drive write`
goes through `herrscher_run`.

The drive and the path are named once, either as words
(`drive write gdrive Neublox/a.md --from out.md`) or as `--drive` and `--path`.
Both forms together, or a word more, are refused before anything else.

A session's `--to` and `--from` are paths inside its worktree, and herrscher
opens them through an `os.Root` of the worktree:

- `..`, an absolute path and a path through a symbolic link are refused;
- a control, invisible or format character is refused in `--to` and `--from`
  as in a drive path, for you too, so the question never shows a disguised
  file name; a segment holding `~` followed by a digit, the shape of a Windows
  short name such as `GIT~1`, is refused for a session;
- a path under `.git`, at any depth, or under a file herrscher materializes for
  the agent (`.claude`, `.codex`, `.cursor`, `.grok`, `.herrscher`, `.mcp.json`,
  `AGENTS.md`) is refused, letter case aside, so a read cannot replace the
  approval hook or repoint the repository;
- `--from` must be a regular file, opened without following a link and without
  waiting, so a FIFO or a device is refused at once;
- `--to` streams into a staging file beside the target, readable by you alone
  (0600, folders 0700), renamed over the target once complete: no copy is held
  in the daemon's memory, and a failed copy leaves nothing behind. A staging
  file a stopped daemon left, `.herrscher-drive-*`, is removed by the next
  copy into that folder once it is an hour old.

From your terminal, `herrscher drive` turns a relative `--to` or `--from` into
an absolute path before it reaches the daemon. Any other caller, a human of the
gateways or a caller with no identity, cannot use `--to` or `--from` at all, so
no chat message writes a file on the daemon's machine.

## Each write is asked

A session that holds `write` on a drive still asks for each write. The question
reaches its gateways like any other verb a session may not run alone, with the
four answers of [Approvals](approvals.md): `allow`, `allow --session`,
`allow --always` and `deny`. It reads
`Herrscher(drive write gdrive Neublox/report.md --from out.md)`, whatever form
the agent used: herrscher asks about the drive, the path and the source it is
about to use, in that order, never about the arguments as typed.

- `allow --always` writes the rule for that exact call: the same file, from the
  same source, passes from then on. It approves the pair, not the content, so
  a later write of other bytes from the same source passes too.
- A wider rule is written by hand on that form, such as
  `herrscher approve rule --session s1 'allow Herrscher(drive write gdrive Neublox/*)'`,
  which covers every file under `Neublox` of `gdrive` and nothing else.
- The access, the path and the source are checked before the question. A
  session whose agent holds less than `write`, a path outside the folders, or a
  protected source is refused at once and you are not asked.
- A `steward` session is asked too: `drive add`, `drive write` and `drive remove` are among
  the verbs a steward still puts to you, and `drive grant` is never run for it. A `bypass`
  session asks as well, since the approval mode of a session does not decide its
  self tool calls.

## The journal

Every listing of the remote, read and write, done, refused or failed, is a
line of the journal: the time, the session and its agent, the drive, the path,
the operation, the bytes and the outcome, with the reason of a refusal or a
failure. Your own operations are journaled with no session. The root of a
drive with folders lists those folders without reading the remote, and is not
journaled.

Nothing runs unrecorded. An operation is journaled before its result is given:

- a read or a listing whose entry cannot be written returns an error instead
  of what it found;
- a copy is journaled before it takes the place of its target, so a copy whose
  entry cannot be written never reaches the target, which keeps what it held;
  a rename that then fails is journaled as a failure after the read, and if
  that second entry cannot be written either, the copy returns the journal
  error too. One window stays open: a daemon killed between the entry and the
  rename leaves a `done` entry for a copy that never landed, and its staging
  file, removed by the next copy into that folder;
- a write has already reached the drive when it is journaled, so one whose
  entry cannot be written returns an error saying so, and the daemon's log
  keeps the drive, the path and the session. A write counts as having reached
  the drive only once rclone has started; one that failed before, on a missing
  source, a cancelled call or a lock, is journaled as never having left the
  machine.

The journal lives in `drives/journal/`, with files of its own for each session
and for you. A session is known there by its incarnation, the identity the
daemon's state gives each session it creates, never by its name: a session
that takes the name of a closed one, by `session create` or
`session handoff --to`, starts a journal of its own, sees nothing of the
earlier one's through `drive log`, and joins none of its tree. Every entry
keeps the name the session had, for display. A session the state gives no
incarnation reaches no drive at all. Writes that reached the drive, done or failed, go to
`<session>.writes.jsonl`, and nothing else fills it. Listings, reads, refusals
and the writes that never left the machine go to `<session>.jsonl`. Each file
is rotated at 4 MiB and keeps eight previous files (`.1` to `.8`), so a
session's own pace only ever rotates that session's own oldest entries away.

No single delegation tree can delete the record of another session:

- the journal a delegation tree holds, its root session and every session it
  delegated, counts against 128 MiB; past it, the sessions of that tree are
  refused with an error that names the tree, and every other tree and you keep
  working; the sessions a closed session delegated stay one tree, named after
  it and shown by `drive usage` as no longer held, and a later session of the
  same name is a tree of its own; which session delegated which is recorded in
  `drives/journal/lineage.json` the first time a drive operation runs after the
  delegation, so a delegation, a close and a reuse of the name that all happen
  before any drive operation leave the delegated session under the new holder
  of the name; a parent cycle, which only a
  hand edited `state.json` holds, is one tree under the member whose name
  sorts first;
- the files of a session are removed by age only once the daemon no longer
  holds that session and none of its files has been written for 30 days; the
  check runs at most once an hour, by the daemon alone, which knows its
  sessions, so a clock that jumps forward never removes a session it still
  holds;
- past 512 MiB in all, the files of every session the daemon no longer holds
  are removed at once, without the 30 days, and the removal is written to your
  journal; if the journal is still past 512 MiB, every session operation is
  refused with an error that says it is full. This is the one case where
  sessions remove records they did not write: five trees or more, each within
  its quota, can together bring the journal to 512 MiB and so take away the
  journal of the sessions gone from the daemon before their 30 days. The
  journal of a session the daemon still holds, and yours, are never taken;
- your files are never removed; you are never refused.

The way out of a refusal is yours: `herrscher drive usage` lists the journal
each session holds, under the root of its tree, with `unknown (last named …)`
for a session the daemon no longer holds and `unknown` for a file no record
names, and the size of each tree and in all.
`herrscher drive prune --session <name>` removes the journal of the session
that holds the name now, never that of an earlier session of the same name,
and `herrscher drive prune --gone` that of every session the daemon no longer
holds; each prune is written to your journal, and your own files are never
pruned. Both verbs are yours alone: a session is never let run them, not even
with your approval. Measures of the journal's size are trusted for a minute
and kept up to date as entries are written.

Two caps keep a session from flooding it:

- the entries that carry no data, refusals and writes that never left the
  machine, are recorded at most 60 per minute and per session, and the next one
  recorded says how many were left out before it;
- a session runs at most 600 listings, reads and writes per minute; the next
  one is refused before it runs, with an error that says so, and that refusal
  is journaled. You are never capped.

Every listing and read that runs is recorded with its path, whatever the pace.

`drive log` reads the files from the most recently written, each newest first,
rotated files included even when the current one is missing,
until no file left can hold an entry newer than the ones it shows, so it never
drops an entry within its limit; a filter on a session reads that session's
files alone. A line it cannot read is counted and said under the listing.

## Limits

- A session on another host lists and reads inline, but cannot use `--to` or
  `--from`: its worktree is on another machine, and the daemon touches only
  files of its own.
- The journal records what went through herrscher. A shell command an agent
  was allowed to run can still start rclone on herrscher's configuration, since
  it runs with your rights; the [trust model of approvals](approvals.md#who-may-change-the-approvals)
  holds here too.
- A token that expires is refreshed by rclone, which rewrites
  `drives/rclone.conf` itself. A refresh refused by the provider makes the
  verbs fail with rclone's message: run `herrscher drive remove` and
  `herrscher drive add` again.
