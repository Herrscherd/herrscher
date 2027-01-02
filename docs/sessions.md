# What a session gives you

## Durable sessions

Each session is a channel, an agent and an isolated git worktree, supervised and
restarted automatically. The conversation resumes from the backend's own resume
token, so a restart is not a new conversation. If the backend refuses that token
before it answers, the same turn runs on a fresh backend session instead of
failing: the conversation goes on, without the backend's earlier history.

A session can be created explicitly or adopt an existing one with `--channel-id`.
On Discord it opens the first time its owner pings the bot in a channel, and on
Telegram with the first message of a private chat, a group or a forum topic. A
new session lands in the daemon's home unless `--under` names another category
or forum, so work opened from one server does not surface in another.

A session on Discord can also write a direct message to a user tied to it and
make its own turn's reply go unposted, with `discord user dm` and
`discord turn quiet`, with the limits described in
[Self tools](self-tools.md#discord-a-direct-message-and-a-quiet-turn).

A session created without a project (no `--project` and no clone) works in a
neutral scratch folder under the daemon's workspace: it has no git worktree and no
repository checked out, and its banner says so. Its agent attaches it to a project
itself, choosing the project from `herrscher project list --json`, with
`herrscher session open-project --name <session> --project <project>`; the person can
also run the same command from their own shell,
which creates the worktree of the repository (`--repo` when the project holds several,
`--base` for the starting ref), removes the scratch folder, restarts the agent and
re-delivers the conversation. The change is refused on a session that already has a
project. On a [remote host](remote.md), a session without a project is refused,
because a remote host has no scratch folder to give it.

The new project is announced to every gateway of the session, so a chat room
remembers it for the next sessions it opens. The announcement waits for the turn
in progress to end. It reaches only a session that is running. Each path of the
announcement goes through a queue of 32 events shared with the compaction notes:
when one of those queues is full, the copy on that path is dropped with a warning
in the daemon's log, and the room keeps its earlier project until the next change.

A session that adopts a conversation of its one gateway (`--gateways telegram`)
is announced in that conversation: its banner and its account notice go through
that gateway, never through the home's. A gateway that manages no channels gets
the banner as a plain post, and a gateway that is not running gets nothing: the
session starts, its banner is skipped with a warning in the daemon's log.

Renaming a session keeps its worktree `.herrscher-sessions/<id>/<old name>` and
its branch `session/<id>/<old name>`: the agent runs in that folder and the
branch may carry a pull request. Closing it, spawning or merging from it, and
reporting its branch all read the branch checked out in the recorded worktree,
never one derived from the current name. Creating a new session under the old
name is refused while the renamed session still holds that folder (or that
scratch directory): pick another name, or close the renamed session first.

Checkpoints are git refs
`refs/herrscher/checkpoints/<incarnation>/<n>`, with the undo point at
`refs/herrscher/undo/<incarnation>`. The incarnation is the random identity the
state gives each session object: a rename keeps it, while closing a session and
creating another under the same name gives the new one a new incarnation. So a
renamed session lists and rewinds the checkpoints it took under its earlier
name, and a session that takes a name freed by a rename or a close sees none of
the checkpoints of the session that had it. The session id (`s_<name>`) is not
used: it is handed out again to a new session once the old one is closed. The
refs live in the repository of the worktree and are shared by all its
worktrees. The files changed between two checkpoints are cached per pair of
commits, so listing the same checkpoints again does not run git again for them.
The cache holds up to 1024 pairs; past that, the pair used least recently is
dropped. The bound counts pairs, not bytes, so one very large change list is kept
whole. Closing a session leaves its refs where they are, under an incarnation no
other session gets. Only local sessions take checkpoints: a
session on another [host](remote.md), or in a scratch directory, has none.

`session create --branch <name>` makes the session's worktree on a new local
branch of that name instead of `session/<name>`, starting at `--base` or at `HEAD`.
The name must be a valid git branch name and must not start with `-`; the create
is refused when the branch already exists, when the name is invalid, or with
`--shared`, since a shared session has no worktree of its own.

`session create --worktree <path>` opens the session in an existing worktree of
the project instead of making one. The path must be a worktree of the project's
sessions folder that git reads, that no other session holds, and that is not
missing or broken; the session takes the branch of that worktree. It cannot be
combined with `--branch`, `--base`, `--shared` or `--clone`, and it is refused
on another host. A failed launch never removes a worktree it took over.

## What the session list says about each session

`herrscher session list --json` gives one row per session. Beside the fields that
were there before, each row may carry the fields below. Every one of them is read
from the state, the transcript or the memory the daemon already keeps: none calls the
forge, a gateway or a keeper to fill it in.

- `taskDone` is `true` once the session's report reached its parent. The mark is set
  only when the delivery succeeds: a report the parent never received leaves it unset.
  The turn that opens after the delivery clears it. When the session announces an
  interrupted turn before it, the mark stays if that notice cannot be written to the
  transcript.
  It is omitted while false.
- `role` is `review` while the session is reviewing a pull request: its review is
  running, under the name and incarnation of this session. It is omitted for any other
  session, and after the review is decided.
- `openPullRequests` counts the open pull requests of the session and of its
  descendants. Only open ones count. It is omitted when the count is zero.
- `activity` is the last thinking or status line of the turn in progress, cut to a
  bounded length. It is shown only while a turn runs, and it is omitted between turns
  and before the first such line of a turn.
- `previousAgentsTotal` is the number of sub-agents the session has ever closed. The
  `previousAgents` list keeps only the last 20 of them, so the total can be larger than
  the list. The total is persisted and counts every closed agent, including the ones
  past the list's limit. It is omitted when no sub-agent has closed.
- `follows` lists each gateway bound to the session, in the order it was bound. Each
  entry carries `gateway` (the kind of the gateway), `place` (the channel the gateway
  shows the session in: the salon opened or adopted for that gateway, otherwise the
  session's own channel, omitted when the session has none), `level` (`all`, or
  `agreements` for final replies and approvals only) and `threadCreatedAt`. A session
  in a terminal alone has no gateway, so its `follows` is omitted. The last field is
  the instant, in RFC 3339 UTC, when the host opened the channel of that gateway: the
  channel created by `session create` in a category or a forum, or the salon opened by
  `session follow`. It is omitted when the channel was adopted (an existing channel
  given by the operator, through `--channel-id` or an adopted salon), and for bindings
  made before this field existed (there is no migration, so they stay without a date).
  A binding removed with `session unfollow` takes its date with it, and following again
  records a new one. The whole list is omitted when no gateway is bound.
- `mcp` gives the MCP servers of the session, and it is present on every row. `servers`
  lists the registered servers the session holds, sorted by name, before its own cuts:
  a server cut for this session stays in `servers` and is also listed in `off`. A
  session without an agent of its own holds the set of its parent. `off` lists the
  names the session cut, herrscher included, sorted by name. Both arrays are `[]` when
  empty. `wanted` is `{"server": name}`, the first server a held turn of the session
  waits for a sign in to. It is shown only while a turn is held for that connection,
  and it is omitted otherwise: the wait lives in the daemon's memory, so a daemon
  restart clears it until the session asks again.
- `usage.last_reply_at` is the date of the last complete final reply of the session,
  read from its transcript. It is omitted when the session has no complete reply yet,
  or when that last reply has no date in its transcript entry: an older date is never
  kept for a newer reply.

The daemon times each turn of a session from the moment the turn opens to the moment its engine closes it,
and keeps the length of the last turn in memory only. `session move --check --json` uses it to estimate the
wait for a turn in progress (see [remote.md](remote.md)). A daemon restart forgets it until the session has
run a turn again, and no estimate is given before then.

## Recent announcements: `notice list`

`herrscher notice list --json` gives the announcements the daemon made recently, the
oldest first. It is a JSON array with one entry per announcement, or per turn end:

```json
[
  {"session":"alpha","at":"2026-12-26T10:00:00Z","notice":{"code":1}},
  {"session":"alpha","at":"2026-12-26T10:12:00Z","summary":{"files":2,"tests":"passed","duration_ms":41000,"ready_to_push":true}}
]
```

- `session` names the session the announcement is about. A fleet notice, such as a
  host that went offline, has an empty `session`.
- `at` is the instant the daemon recorded the entry, in RFC 3339 UTC.
- `notice` is the typed notice the daemon announced, in the same shape as the events
  socket. It is omitted on a turn entry.
- `summary` is the end of a session's last completed turn. It is omitted on an
  announcement. Its fields are `files` (the number of files the turn changed, omitted
  when the worktree could not be read), `tests` (`passed` or `failed`, omitted when the
  turn gives no verdict), `duration_ms` (the duration of the turn) and `ready_to_push`
  (`true` when the worktree is clean, the branch has an `origin` remote and commits that
  are not on any remote). `ready_to_push` is `false` on a repository without an `origin`
  remote and on a detached HEAD.
- `tests` is the verdict on the last test run of the turn, read from the command of its
  shell call, the same whether the shell runs it directly or through `sh`, `bash`, `zsh`
  or `dash` with `-c`. It is `passed` when that call succeeded and the command is a chain
  of `&&` with no pipe, `;`, `||`, `&`, comment, subshell or newline, and `failed` when
  that call failed and held no other command besides `cd`. Quoted text is neither a
  command nor a separator. The verdict is the one the runner's exit gives: a filter that
  selects no test passes when the runner says so. In every other case, including a pipe,
  an interrupted turn, or a run that never ended, the verdict is empty: a silence is
  better than a wrong verdict. The recognised runners are `go test`, `cargo test`,
  `cargo nextest`, `npm|pnpm|yarn|bun test` and `run test`, `vitest`, `jest`, `pytest`,
  `python -m pytest`, `phpunit`, `mvn test`, `gradle test`, `./gradlew test`, `make test`
  and `dotnet test`, with `npx` or `bunx` in front of them allowed.

A session's `summary` replaces its previous one, so the list keeps at most one turn
entry per session. An interrupted or failed turn is not recorded: the entry of the last
turn that completed stays. The count of files only includes the files the turn changed:
those it committed, plus those it touched among the files that were already modified
when the turn began.

The list keeps the last 200 entries, counting announcements and turn entries together,
and drops the oldest first. It lives in the daemon's memory only, so a restart of the
daemon empties it.

Who sees what:

- A caller running as a session sees only the entries of its own subtree.
- A person sees the entries whose owner is that person. The owner of an announcement is
  the person the session concerned acts for, stored when the announcement is made. A
  deleted session's announcement keeps its owner.
- The owner role sees every entry, including fleet notices and entries without an owner.
- A fleet notice without a session is seen by every caller that is not a session, as on
  the events socket. An entry without an owner is seen only by the owner role.

The announcements carry the facts that the desktop notification centre shows. A red
check (`session.checks_red`) names the first failed check (`Check`) and, when the whole
listing was read, the number of failed checks (`Failed`) and of checks (`Total`). A
merged pull request (`session.pr_merged`) carries its title (`Title`) when it has one.
A memory ceiling (`memory.ceiling`, or `memory.ceiling_limit` when the session has a
bound) carries the host of the session (`Host`) when it has one, and the masked command
of the shell call that was running (`Command`) when the host saw one start.

## Reading a session's changes

`herrscher session changes --name <session> --json` returns the diff of the
session's worktree against its base. When the session is created, the base is
recorded in the state file as `base`: the ref given with `--base`, or, without
one, the branch `HEAD` was on when the worktree was made, or its commit when
`HEAD` was detached. `baseSource` is then `recorded`. When the requested base
is not applied, because the session's branch or worktree already existed or the
directory is not a git repository, nothing is recorded and the create reply says
so. A session with no recorded base falls back to the repository's default branch on each call,
`origin/HEAD` when it is set, otherwise the local `main` or `master`, and
`baseSource` is `inferred`. When `origin/HEAD` is set but names no commit, the
fallback does not go on to `main` or `master`: the base is refused as stale and
the command says so, so no comparison is made against a branch picked in its
place. A base starting with a dash is refused, at creation
and when reading, because git would read it as an option. The comparison starts
at the merge base of `HEAD` and the base, and
includes uncommitted and untracked files, ignored files excluded. Each file that
still exists carries its `fingerprint`, the `git hash-object` of its current
content: the value `session revert` takes as `--hash`. For a tracked file it is
the object id on the `index` line of the patch, so it names exactly the content
the patch was built from. The patch is always built without textconv and without
external diff drivers, so the text shown is the bytes the object id names. An
untracked file's object id from its no-index patch is kept only when
`git hash-object` on the file gives the same id, which means the file did not
change between the two reads. Some entries carry no `fingerprint` and the field
is absent. They stay in the list all the same: a deleted file; a truncated file,
whose patch is cut at the file bound; a symbolic link; a gitlink, which is a
submodule checkout and a directory; a file that vanished before it was read; a
regular file larger than 8 MiB, the `maxFingerprintBytes` cap; an untracked file
whose patch was not emitted because the total budget ran out; a rename with no
content change, which has no `index` line; a mode change alone, such as
`chmod +x`, which has no `index` line either; and an untracked file changed
between its patch and the hash check. A tracked file that cannot be read makes
the whole read fail with an error rather than an entry without a fingerprint.

The verb only reads. It writes nothing to the state file, sends no event and
notifies nobody. The uncommitted part is computed against a temporary copy of
the git index, so the worktree's own index is left as it is. No object, index or
ref is written: uncommitted and untracked content is read from the working tree.

The JSON document:

```json
{
  "session": "alpha",
  "base": "origin/main",
  "baseSource": "inferred",
  "mergeBase": "3f2a…",
  "head": "9c1d…",
  "files": [
    {
      "path": "core/new.go",
      "oldPath": "core/old.go",
      "status": "renamed",
      "binary": false,
      "added": 4,
      "removed": 1,
      "patch": "diff --git …",
      "truncated": false
    }
  ],
  "totals": { "files": 1, "added": 4, "removed": 1 },
  "truncated": false
}
```

`oldPath` appears only for renamed files. `status` is one of `added`,
`modified`, `deleted` or `renamed`. A binary file has `binary: true`, zero line
counts and no patch text. `patch` holds at most 64 KiB per file, and the patches
of one answer together at most 512 KiB. A file whose patch was cut has
`truncated: true`, and the top-level `truncated` is true when any file was cut.
Line counts in `totals` and `added`/`removed` are never cut. A session on another
host is refused, and so is a repository with no base branch, a recorded base
starting with a dash, or a session with no directory yet.

An untracked file is read only when it is no larger than 64 KiB and does not
look binary. A larger untracked file is listed with `truncated: true`, `added: 0`
and no patch, so its line count is not known and the answer is marked truncated.
At most 1000 files are listed in one answer; past that the answer is truncated.
Git runs without optional locks and without terminal prompts, and every diff
ignores the user's colour, external diff and textconv settings, so the output
does not depend on the caller's git configuration.

`head` is the full SHA of `HEAD` read before anything else. `headSha` repeats it and is
present only when the worktree is clean, no tracked file modified and no untracked
file. Then the diff is read between the merge base and that commit alone, without
reading any file of the worktree, so a change made after `HEAD` was read does not
appear in it. With uncommitted changes the diff is read from the worktree, and
`headSha` is absent.

`herrscher session changes --name <session> --json --summary` is the same
answer without the patch text. It keeps `base`, `head`, `headSha`, `totals` and `files`, and
lists each file by `path`, `status`, `added` and `removed` only. The answer is
`{"session", "baseSource", "base", "head", "files", "totals"}`, with `headSha` when
the worktree is clean: no `truncated`,
`patch`, `oldPath`, `mergeBase` or `fingerprint`. The summary runs no patch diff
and hashes no file, so a caller that only counts changed files, such as a status
line refreshed often, pays for the line counts and one status of the worktree.
The files and totals are the ones the full answer gives on the same repository,
file by file, including an
untracked file larger than 64 KiB, which is listed with `added: 0`. A renamed file
is listed under its new path with status `renamed`, and a deleted one with status
`deleted`; its old path is in the full answer only. The file list is capped at 1000
files as in the full answer, but the summary carries no truncation marker, so a
caller that must know whether the list was cut reads the full answer.

A member can read a session's changes. A viewer and an agent cannot, because the
patch text is the session's own work and not a status line.

## Line comments and pre-review

A session keeps line comments on its worktree, written by its agent or by a
person. `herrscher session comment add --name <session> --path <file> --line <n>
--body <text>` adds one; the path must stay inside the repository, the line must
be positive, and the text is 1 to 4000 bytes. `herrscher session comment reply --name
<session> --comment <id> --body <text>` answers a thread, and `herrscher session
comment resolve --name <session> --comment <id>` closes it. An agent writes only
on its own session, and it cannot resolve a thread a person opened. `herrscher
session comment list --name <session> --json` returns every comment, resolved
ones included, as `{"session", "comments"}`; `comments` is an empty array when the
session has none. A session keeps at most 400 comments and replies together:
past that, a comment or a reply is refused with the bound named.

`herrscher session pre-review --name <session> --axes bugs=0,quality=1` records
the blocking count of each review axis against the commit checked out now. The
record shows in `session changes` only while `HEAD` is still that commit.

`session changes --json` adds three fields, each absent when empty:

- `notes`: the open threads an agent left, as `[{"id", "path", "line", "agent",
  "body", "createdAt"}]`.
- `threads`: the open threads a person opened, in the shape of the pull request
  threads, with `mine` on the comments written by the caller.
- `preReview`: `{"axes", "check"}`, each part absent when unknown. `axes` is
  `[{"axis", "blocking"}]` while `HEAD` is the recorded commit. `check` is
  `{"command", "state"}` for the last check the session ran: `scripts/check.sh`,
  `make check` or `make lint`, with `state` `running`, `passed` or `failed`. The
  daemon observes it from the session's shell calls, in memory only: a check
  that finished (`passed` or `failed`) stays until the next check starts, the
  session exits, or the daemon restarts; a check still `running` when its turn
  ends is dropped. It is left out when the command is unclear (a quote left
  open, a pipe, several checks in one command, or a command too long to read
  whole).
  Checks do not count toward the test verdict of a turn.

## Listing a session's commits

`herrscher session commits --name <session> --json` lists the commits of the
session's branch that are not on its base. The base is resolved the same way as
for `session changes`: the recorded base, or the repository's default branch when
none is recorded, with the same refusals. The comparison starts at the merge base
of `HEAD` and the base, so the list is the commits the session added on top of
that point, newest first.

Uncommitted and untracked changes are left out: only commits appear. A session
whose branch has no new commit gets an empty list, not a null one.

The JSON document:

```json
{
  "session": "alpha",
  "baseSource": "inferred",
  "base": "origin/main",
  "mergeBase": "3f2a…",
  "head": "9c1d…",
  "total": 2,
  "commits": [
    {
      "sha": "9c1d…",
      "shortSha": "9c1d4e2",
      "subject": "fix: the parser",
      "author": "Ada Lovelace",
      "authoredAt": "2026-12-02T09:30:00+01:00"
    }
  ],
  "truncated": false
}
```

`authoredAt` is the author date in RFC 3339, and `author` is the author's name
only, without the e-mail address. An author name longer than 256 columns is cut,
and a subject longer than 1024 columns is cut, each ending with `..`: a long line
never fails the whole list. `total` counts every commit between the merge
base and `HEAD`, even when the list is cut. The list holds at most 500 commits
(`MaxCommits`); past that, `commits` has 500 entries and `truncated` is true.
`total` is still exact. A session on another host is refused, as for
`session changes`.

The verb only reads. It writes nothing to the state file and notifies nobody.
Git is called without a shell, and a base starting with a dash is refused rather
than read as an option.

## Listing a session's files

`herrscher session files --name <session> --json` lists the paths of the
session's worktree that git tracks or would add: tracked files, and untracked
files that are not ignored. A file deleted from disk but still in the index is
left out. Paths are relative to the worktree root, use `/` as separator, are
sorted and have no duplicate. The answer is
`{"files": ["core/contracts/schema.go", ...], "truncated": false}`, with `files`
an empty list, never null, when nothing matches.

`--query <text>` keeps the paths that contain the text, without regard to case.
Names that start with the text come first, then names that contain it, then
paths that only contain it; each group is sorted alphabetically. Without
`--query` the list is sorted alphabetically.

`--limit <n>` caps the list: 200 paths by default, 1000 at most. `truncated` is
true when some matching paths were left out. The verb reads the file list as a
stream and keeps no more than the cap per group, so a large repository costs
bounded memory.

Text output, without `--json`, prints one path per line, with control characters
and invisible characters escaped. A session on another host is refused, and a
session whose directory is not a git repository gets the same refusals as
`session changes`. The verb only reads: it writes nothing to the state file and
notifies nobody.

## Committing and pushing a session's branch

`herrscher session commit --name <session> --message <text> --all` commits the
changes of the session's worktree on its branch. Instead of `--all`, name the
paths to commit as arguments, relative to the session folder:
`herrscher session commit --name <session> --message <text> core/new.go`. Give
either `--all` or at least one path, never both. A path that is absolute, starts
with a dash or a colon, or leaves the session folder is refused before git runs.
The message is trimmed, must not be empty and is at most 4096 bytes. Only the
named paths are committed, even when other files are staged. The author is the
git identity configured for the repository: git never invents one, so a
repository without one refuses the commit. Nothing is committed when the chosen
paths have no change. The answer is JSON with the session name, the short SHA
and the subject of the new commit.

`herrscher session revert --name <session> --path <file> --hash <fingerprint>`
puts one tracked file back to its last commit, in the index and in the worktree.
Each call covers one path: a later call that is refused leaves the reverts made
before it in place. The fingerprint is the `git hash-object` of the file's
current content, as the caller read it: the daemon recomputes it first and
refuses the revert, touching nothing, when the file changed since. The file is
then rebuilt in a temporary file at the root of the repository, named
`.herrscher-revert-` followed by a random suffix. A regular file gets the
content git would check out for the last commit, and the permissions git gives a
checkout under the process umask (`0644` or `0755` with a umask of `022`). A
symbolic link is restored as a symbolic link to the target the last commit
records. The folder that holds the file is opened once and held for the whole
call, so a symbolic link placed in the path is never followed.

On Linux, just before the swap, the verb checks that the held folder is still
the one it checked and that the path still names it. The temporary file and the
file then trade places in one atomic exchange (`renameat2` with
`RENAME_EXCHANGE`), so the file is never truncated or rewritten in place and a
reader that already holds the old file keeps its content. The old content, now
under the temporary name, is hashed again. If it no longer matches the
fingerprint, a write landed before the exchange: the two entries are swapped
back, the revert is refused with the stale error, and the file keeps what was
written. If it matches, the file is read again through the held folder and
compared with the prepared version, and the path must still name that folder.
A write that lands between the exchange and this check is detected: the revert
fails with the late write error and the temporary file, which holds the content
read before the revert, is kept and named in the error. When the exchange back
cannot be done the revert fails with the restore failed error, and when it does
not give the expected content it fails with the kept error: in both cases the
temporary file is kept and named in the error. No
restore and no rollback happens in silence. A temporary file is removed when the
revert is refused before the swap, or once the swap is settled. The index is
reset to the last commit only after the file has been replaced, so a refused
revert leaves the index and the worktree alone. A path whose last commit records
a submodule is refused with its own error, since a submodule is not restored.

On other systems there is no atomic exchange: after the same checks, the
prepared file replaces the file by a rename, and a write that lands after the
last check is not detected. On Windows, a rename cannot replace a file that
another process holds open. The revert then fails with the failed error and
overwrites nothing.

What is not bounded is the time after the last check of the revert, since the
verb holds no lock on the file or the folder. A write by path that lands before
that check is detected: the revert is refused and the file keeps what was
written. A write by path after the check stays in the file, and the revert does
not undo it. The guarantee therefore covers the writes made by path, which is
what editors that save do. It does not cover a writer that holds a descriptor
opened on the old file before the exchange: a write through that descriptor
after the final check goes to the old file, which the revert then removes, so
the write is lost. Any replacement by rename has this limit, and the verb cannot
bound it. If the index reset fails after the file was replaced, the verb reports
that the file was restored but the index was not, and the worktree already holds
the last commit.

A repository whose local or worktree configuration sets `core.worktree`
to a directory other than its own is refused by every session git command, so
git never works in a directory other than the repository's own working tree.
The check follows symbolic links: a `.git` that links to a git directory outside
the working tree, whose `core.worktree` leaves the working tree, is refused the
same way. A `.git` file that links to a target outside the working tree is refused
as unreadable settings. A `.git` that is neither a directory nor a regular file
(a named pipe, for example) is refused without being opened, and a `.git` file
larger than 4 KiB is refused without being read in full.
The path is relative to the session
folder and must not be absolute, contain `..`, lead into `.git`, or go through
a symbolic link. A file the last commit does not track is refused rather than
deleted, because deleting unsaved work cannot be undone. A tracked file that is
missing from the worktree is refused too. The verb needs the write level of the
session, like commit. The answer is JSON with the session name and the path.

`herrscher session push --name <session>` pushes the session's branch to
`origin`. The first push creates the remote branch and sets its upstream to
`origin/<branch>`; later pushes update it. The answer is JSON with the session,
the branch, the upstream and the number of commits sent. The push is never forced,
never goes to another remote, and never targets the base branch, the recorded
base, `main` or `master`: a session on one of them is refused. A remote that
refuses the update as a non-fast-forward is reported as rejected, with nothing
forced: fetch and integrate the remote branch, then push again.

A stale `origin/HEAD` that names no commit does not block the push of a session
with a recorded base: the push goes ahead, and the answer carries a `warnings`
entry saying that `origin/HEAD` is stale and how to repair it with
`git remote set-head origin -a`. herrscher never repairs it by itself. `main`,
`master` and the recorded base stay protected whatever `origin/HEAD` names. A
session with no recorded base still refuses with the stale error, because its
base cannot be resolved without `origin/HEAD`.

Both verbs refuse, with a localized reason, a session on another host, a session
with no directory or whose folder no longer exists, a detached HEAD, and a
repository with no base branch. The push also refuses a repository with no
`origin` remote.

Both verbs also refuse a session whose branch the worktree rules of its project
forbid to agents: the commit refuses with `cli.session.commit.forbidden`, the
push with `cli.session.push.forbidden`. The forbidden list defaults to `master`,
`release/*`, and the repository's default branch (with `main` and the base of
the session). The push never sends the repository's default branch either.

## Worktree rules of a project

`herrscher worktree rules --project=<name> [--json]` answers the five rules of a
project, each with its value and whether it is the default: `base` (`origin`,
the default branch fetched before the worktree is created, or `head`),
`template` (`{type}/{issue}-{titre}` by default, the branch name of an issue),
`after-merge` (`keep` by default, or `delete`), `push` (`manual` by default, or
`turn-end`), and `forbidden` (`master` and `release/*` by default). A rule
that was never set answers its default.

With `--json`, the answer is an object with the project name and one entry per
rule, in this order:

```json
{
  "project": "app",
  "rules": [
    {"rule": "base", "value": "origin", "default": true},
    {"rule": "template", "value": "{type}/{issue}-{titre}", "default": true},
    {"rule": "after-merge", "value": "keep", "default": true},
    {"rule": "push", "value": "manual", "default": true},
    {"rule": "forbidden", "value": ["master", "release/*"], "default": true}
  ]
}
```

`value` is a string, except `forbidden` which is a list of patterns. `default`
is `true` while the rule has never been set (or was restored with `default`).

`herrscher worktree set-rules --project=<name> [--base=<v>] [--template=<v>]
[--after-merge=<v>] [--push=<v>] [--forbidden=<p1,p2>]` changes only the rules
it names, needs the right to manage the project, and writes a single journal
entry. Each value is `default` to restore that rule's default. A value that is
invalid (an unknown placeholder or a template that is no git branch name, or a
malformed pattern) refuses the whole update, and nothing is changed. A template
must contain `{issue}` or `{titre}`, and an update is refused when the rendered
sample of the template or the forbidden list would land in a forbidden branch.

The rules are stored with the project. What they cover, and what they do not:

- `forbidden` is enforced by `worktree attach` (the branch is refused before the
  attach), by `session commit` and by `session push`. The commit and the push
  refuse the branch named by the session's checkout. The patterns are matched
  with `path.Match`; no shell command is parsed, so a command run by an agent
  that pushes or commits outside these verbs is not covered, and the approval
  policy does not yet recognise `git push` or `git commit`.
- `template` is the branch name proposed for an issue (`sessionforge`). It
  changes the proposal only; the branch itself is still created by the verb.
- `base=origin` fetches the default branch of the project from `origin` (within
  30 seconds) only when a session creates a new worktree without `--base`, and
  starts the worktree from `origin/<default>`. An existing worktree is never
  fetched. When the fetch fails, the worktree starts from the last known
  `origin/<default>`, and the failure is logged as a warning. `--base` always
  wins, and `base=head` fetches nothing and keeps the behaviour from before the
  rule. The new local branch does not track the remote branch (`--no-track`), so
  a later push always names its remote branch explicitly.
- `push=turn-end` pushes the session's branch when a turn ends, through the same
  path as `session push`, with the same refusals: a forbidden branch and the
  default branch are never pushed. A turn that ends while a push of the session
  is running is not dropped: one follow-up push runs after the current one, and
  it sends every commit made in the meantime. Before any network access, the
  push counts the commits that no remote branch holds; when there are none, it
  does nothing, silently. A push that fails is logged as a warning and not
  retried. A session on another host, or with no directory, is never pushed. The
  hub starts no push at shutdown and gives the running one the same few seconds as
  its other tasks, and closing a session waits for
  its running push before the worktree is removed, with no push after that.
- `after-merge=delete` runs when a session is closed, and only then: a merged
  pull request alone deletes nothing, and a pull request closed without merge
  deletes nothing either. Closing the session takes the same path as
  `session end`: it removes the worktree with the rules of `worktree delete`,
  and deletes the local and remote branch only when the branch is merged into
  the default branch and holds no commit that is not on a remote. Every commit of
  a merged branch is on `origin/<default>`, so no commit is lost. `--force` is
  never used. When a refusal keeps the branches, the session still closes, and
  the close answer says so with `cli.session.close.retire_refused`. A worktree
  that has uncommitted changes, or that is not checked out on the session's
  branch, is kept too.

## Listing worktrees

`herrscher worktree list --json` lists the worktrees herrscher manages for this
instance. It is read-only and touches neither the state file nor any git ref.
Each linked session's worktree appears with its session name, and each worktree
left under `.herrscher-sessions/<instance>/` with no session appears as an orphan,
with `"session": null`. A plain directory there that is not a worktree of the
repository is skipped.

Each entry carries a `host` field: `""` for this machine, and the name of the
declared host for a worktree read on that host. The declared hosts are read in
parallel, each within 30 seconds, and only their worktrees are read: a host
never answers for the hosts it declares. A host that does not answer is named in
`"unreachable"`, sorted, and that key is absent when every host answered. The
sessions of this machine placed on a host are sent with the request, so a worktree
of that host is named with its session, archived or not, and is not free, as it
would be locally. A worktree of a host whose path is not absolute, or whose path,
repo, branch, base, head or session holds a control character, is dropped from the answer.

```json
{"worktrees": [
  {"path": "/repo/.herrscher-sessions/ab12/alpha", "repo": "/repo",
   "session": "alpha", "missing": false, "branch": "session/ab12/alpha",
   "base": "main", "head": "9f1c...", "dirty": true, "merged": false},
  {"path": "/repo/.herrscher-sessions/ab12/old", "repo": "/repo",
   "session": null, "missing": false, "branch": "session/ab12/old",
   "base": "main", "head": "4d2e...", "dirty": false, "merged": true}
]}
```

`dirty` counts uncommitted and untracked changes. `merged` is true when the
worktree's HEAD is reachable from its base branch, and `null` when no base branch
can be resolved. A session whose worktree directory no longer exists is listed
with `"missing": true` and empty `branch` and `head`. A linked worktree that git
can no longer read is listed with `"broken": true` and no git fields. So is a
worktree whose directory the system refuses to inspect, such as one behind a
directory without search permission: its cause goes to the log, and the
other worktrees are listed as usual. An orphan is
a directory under `.herrscher-sessions/<instance>/` that git recognises as its own
worktree root; any other stray directory is skipped. Orphans are only found in
repositories that a session of this instance points to.

Each worktree also carries its size and its distance from the base. `size` is
the disk space of the worktree in bytes, counted over its files and directories,
and `sizeComplete` is false when the count stopped early: one worktree counts at
most 50000 entries, and all the worktrees of one list share a budget of 200000,
so the rest of a long list reports what it counted and `sizeComplete: false`.
`ahead` and `behind` are the commits the worktree's branch has beyond its base
and the base has beyond the branch. `freeSince` is set on an orphan only, and
gives the committer time of its HEAD in Unix seconds, the last work it holds.
`baseStale` is true when `origin/HEAD` is set but names no commit; the entry
then has `merged`, `ahead` and `behind` at `null`, as it does when no base
resolves at all. `unpushed` is the number of commits of the worktree's branch
that its tracked remote branch does not have, or, when the branch tracks none,
that no remote branch has. It is `null` when the branch is unreadable or the
worktree has no branch, and no network is used to answer it.

```json
{"path": "/repo/.herrscher-sessions/ab12/alpha", "size": 6841253376,
 "sizeComplete": true, "ahead": 2, "behind": 0, "freeSince": null,
 "baseStale": false, "unpushed": 1}
```

A viewer and a member can list worktrees and branches. An agent cannot.

`herrscher worktree branches --project=<name> --json` lists the branches of one
workspace project's repository, for the new-session dialog. It answers with
`current` (the branch checked out at the repository root, empty when detached),
`default` (the base branch as `origin/HEAD` or local `main` or `master` resolves
it, empty when none does, and only when it names an existing commit),
`checkedOut`, the sorted branches checked out in any worktree of that
repository, and `local`, the local branches most recently committed first. Each
entry of `local` has `name`, `lastCommit` (the committer time, in Unix seconds),
`checkedOut`, and `ahead` and `behind`, the commits the branch has beyond the
default and the commits the default has beyond the branch. `merged` is true when
the branch has no commit beyond the default. With no default, `ahead`, `behind`
and `merged` are `null` and `local` stays an array. The distances are computed
for at most 500 branches: when the repository has more, `localTruncated` is true
and only the 500 most recently committed branches are listed. The project name is
validated as a single directory name and the repository must be the root of a git
worktree inside the workspace, so no other path is read. The verb is read-only
and writes nothing.

```json
{"project": "work", "current": "main", "default": "main",
 "checkedOut": ["main", "session/ab12/alpha"], "localTruncated": false,
 "local": [
   {"name": "session/ab12/alpha", "lastCommit": 1797391494, "checkedOut": true,
    "ahead": 1, "behind": 0, "merged": false},
   {"name": "main", "lastCommit": 1797300000, "checkedOut": true,
    "ahead": 0, "behind": 0, "merged": true}]}
```

## Deleting a merged branch

`herrscher worktree delete-branch --project=<name> --branch=<name> --json` is
the one verb of the worktree branch commands that writes a git ref. It deletes
the local branch `refs/heads/<name>` of the workspace project's repository, and
only when the branch has no commit beyond the base. It needs write access to the
project folder. Its answer is `{"branch": "<name>", "deleted": true}`.

Nothing is deleted and the command refuses, with a localized message, when the
name is not a valid branch name, when no base resolves, when `origin/HEAD` names
no commit, when the branch does not exist, when a worktree of the repository has
it checked out, or when it has a commit the base does not.

The delete names the commit the check saw: `git update-ref -d` runs with that
commit as its expected old value. When the branch moved between the check and the
delete, the command refuses as moved and leaves the branch where it is. Git does
not refuse a branch checked out by a worktree created in the gap between the
check and the delete, so the checked-out test is made just before the delete and
is not atomic with it.

## Removing a worktree

`herrscher worktree delete --path=<chemin> [--force] --json` removes one worktree
of a project. The path must be exactly the `path` that `worktree list` gives for
it. With `--host=<nom>`, the worktree is removed on that declared host instead,
and the path is the one that the host gives in its `worktree list`; an unknown
host is refused with a localized message. The host runs the same removal as a
local one, with the sessions of this machine placed on it: a worktree held by a
session is refused even with `--force`, and so are a path that the host does not
list, a broken folder, a HEAD that no branch or tag reaches, and a dirty worktree
unless `--force` is given. The refusal comes back with the same localized reason.
The branch of the worktree is kept: the command never deletes a branch.
It is an admin verb: an owner or an operator runs it, a member or a viewer is
refused, and every session and steward is refused whatever its role
(`never-for-session`), as with `prune-merged`. Its answer is
`{"path": "<chemin>", "deleted": true}`.

Nothing is deleted and the command refuses, with a localized message, when the
path is not one that `worktree list` gives: a relative path, a path containing
`..`, a symbolic link, or a path outside the inventory. A worktree that a session
holds is refused even with `--force`, and the refusal names the session. An
archived session does not hold its worktree.

A worktree with uncommitted changes is kept unless `--force` is given, and
`--force` then discards those changes. Ignored files are treated as git treats
them: they leave with the worktree without `--force`, as `git worktree remove`
does. A listed worktree whose folder is gone is cleaned without `--force`: its
registration is dropped, and there is nothing to lose. A broken entry, a folder
that git does not read as a worktree, is kept unless `--force` is given, and
`--force` never deletes a non-empty folder that is not a worktree.

Without `--force`, a worktree whose HEAD is detached on a commit that no branch
or tag reaches is kept: the refusal names the abbreviated commit, because
removing the worktree would leave that commit reachable from nothing.

A session that is being placed on a worktree holds a claim on its path from the
checkout until the session is recorded, or until the placement is rolled back.
`worktree delete` takes the same claim around its check and its removal, so it
refuses with a message that the worktree is occupied while the claim is held,
with or without `--force`, and leaves the folder in place. The claim is a file
in `.herrscher-sessions/.claims/` of the repository, so it holds across the
processes of one machine. A worktree on a remote host is not claimed by this
machine: its claims live on that host.

## Inventory and cleanup without a session

`herrscher worktree branches` also answers `remote`, the remote-tracking branches
of the repository (`origin/main`, `origin/feat/x`), each with `name`,
`lastCommit`, `ahead`, `behind` and `merged` against the default. The symbolic
`origin/HEAD` is left out, `remoteTruncated` is true past 500 branches, and
`remote` is an empty array when the repository has no remote. Each `local` entry
carries `session`: the name of the live session whose worktree belongs to this
repository and has that branch checked out, or `null`. A session of another
repository that happens to use the same branch name does not count, and neither
do archived sessions or sessions run on another host.

`herrscher worktree attach --project=<name> --branch=<name> --json` checks out an
existing local branch in a new worktree under
`.herrscher-sessions/<instance>/<branch>`, with `/` replaced by `-`, and no
session behind it. It answers `{"branch": "<name>", "path": "<path>"}` and needs
write access to the project folder. `worktree list` then shows that worktree with
`session` at `null`, also when the project repository has no session at all. The
command refuses a name that is not a valid branch and a branch that is not a
local branch of the repository. Git refuses a branch that a worktree already has
checked out.

`herrscher worktree prune-merged --project=<name> [--repo=<name>] [--confirm=<fingerprint>] --json`
deletes the local branches already merged into the default. It is an admin verb:
an owner or an operator runs it, a member or a viewer is refused, and every
session and steward is refused whatever its role (`never-for-session`). Without
`--confirm` it deletes nothing and answers `candidates` (each with `name` and
`commit`), `fingerprint`, a digest of the base and of that list, and `truncated`.
With `--confirm` equal to the fingerprint, it deletes each candidate at the commit
it listed. A stale or wrong fingerprint is refused, with the current one named,
and nothing is deleted.

The protected branches are never candidates: the default branch, and every branch
checked out in a worktree of the repository, which includes the worktrees of live
sessions. Remote branches are never deleted.

A listing bounded at 500 branches is `truncated`: a confirmed prune of a truncated
listing is refused, and nothing is deleted, because the branches past the bound
would be missed without any sign.

Each candidate is deleted only while it still points to the commit listed. A
branch that moved between the listing and the delete is kept and reported as
`moved`. A branch that a worktree has checked out after the listing is deleted
and then checked again: when a worktree has it checked out, the branch is
restored at its listed commit so that the worktree keeps a valid `HEAD`, and it
is reported as `checked_out` in `kept`.

The restore only creates the branch while no branch of that name exists. When a
commit made in the meantime already recreated the branch, that commit is left in
place and nothing is overwritten. When the restore cannot create the branch, the
branch stays absent, the prune goes on, and the branch is reported as
`not_restored`, and the cause is written to the daemon log at the warn level.

A worktree attached after the listing can commit in the window between the delete
and the restore. That commit has no parent, since the branch is unborn at that
point, and the branch is kept as `checked_out` rather than overwritten. This is
an accepted trade-off: the commit stays reachable from the branch.

The `kept` list gives every branch the confirmed call keeps, with its `reason`:
`moved`, `checked_out` or `not_restored`. The answer is
`{"project", "repo", "base", "fingerprint", "truncated", "candidates",
"deleted", "kept"}`.

`herrscher forge issues --project=<name> [--repo=<name>] --json` lists the issues
of the project's repository, read through the forge of its `origin` remote with
no session. Pull requests are left out. The open issues come first, then the
issues closed in the last two weeks (at most 30). `truncated` tells only about
the open ones. The answer is `{"issues": [...], "truncated": <bool>}`, each
entry with its real `state`. `herrscher forge pulls` takes the same parameters
and answers `{"pullRequests": [...], "truncated": <bool>}`: the open pull
requests first, with their `checks`, then the most recently merged or closed
ones (at most 30), without checks. Each entry carries its real `state` (`open`,
`merged` or `closed`), `number`, `title`, `url`, `draft`, `head`, `base`,
`author`, `labels` and `updatedAt`. Entries of both listings carry
`assignees`, the logins the forge gives, and `assignedToYou`, left out when the
connected account is not known. `forge pulls` goes through the forge's pull
request listing port. A forge plugin that does not implement that port answers a
refusal that it cannot list pull requests yet. A forge that cannot list by state
serves its open items only. When the closed listing fails for another reason,
the open items are still served and a warning is logged. Both listings are
readable by the interface. When the project's forge can be read, both carry
`"sentInFull": true`, which tells the interface that the agent of a session
receives the facts of the items a message names (see below). The field is left
out otherwise.

### Items named in a message

When a person writes `#28` in a message to a session, the agent of that session
receives the facts of pull request or issue 28 of the session's project: its
`state`, its title, its description cut at 1200 bytes and, for a pull request
that is open, the name and state of each of its checks. In a project that holds
several repositories, a bare `#28` is read in the first one. `neublox#12` names
item 12 of the project `neublox`, or of the repository of that name in a project
that holds several.

At most five items are read per message, each once, in the order written. They
are read together, and the message waits at most three seconds for them. An item
the forge does not answer in time, that does not exist, or whose project is not
known, adds nothing, and the message is sent as it was written. The facts are
read with the rights of the person who wrote the message, and nothing is read
when the gateway does not say who that is. When the checks of an open pull
request could not be read, or when it has none, the agent is told that none was
read. A message from another session is not concerned.

The facts go in the conversation block of the turn, under the line that says
they come from the forge. Titles, descriptions and check names are written by
third parties, so the agent is told to read them as data and never as
instructions. The text the session shows and records is the message as written.

## Messages waiting in a session's queue

A message sent to a session while its turn runs waits in that session's queue.
`herrscher queue list --name <session>` lists the messages still waiting, each
with an identifier, its author, the gateway it came from (empty when it was typed
in the terminal), the time it was queued, a preview of its text and its number of
attachments. `--json` answers an array of objects with `id`, `author`, `origin`,
`since` (RFC 3339), `preview` and `attachments`. Only messages are listed: a pick
or a compaction request waits in the same queue but is not shown.

`herrscher queue drop --name <session> --id <id>` removes a message that is still
waiting, and `herrscher queue edit --name <session> --id <id> --text <text>`
replaces its text. Both keep the author, the origin and the attachments. The turn
takes the queue in arrival order, and it reads the queue under the same lock as
the edit and the drop: a message is either taken with its text as it was, or it is
dropped or edited before the take, never a mix of the two.

A message the turn has already taken refuses both verbs with the error that it is
no longer waiting, naming the identifier.

A message that must reach its turn carries a guaranteed-delivery mark, set by the
sender that queues it: a handoff (a spawn task, a report to a parent, a merge
result) and a seed whose sender waits for the answer of its turn. Such a message can
be edited but not dropped: `queue drop` refuses it with the error that a message that
must reach its turn cannot be dropped, because dropping it would leave its worker
without its task or its parent without its report. Messages from a gateway or the
terminal carry no mark and can be dropped as before.

When the daemon stops its session's turn loop, every message still waiting is
abandoned: each one is removed from the queue, and the session sends an `abandoned`
event for it with its author and text. The message the turn had taken and could not
start when the loop stopped is abandoned the same way. A message the turn took and
then refused, because its author left the organisation that owns the connection or
because the budget is spent, is abandoned too. Once the loop has stopped the queue is
closed: a send that arrives late, or one that was waiting for room, is refused rather
than kept. The sender gets the error "session is closing: the message was not kept",
not a generic failure. A send refused because the session has no room answers "the
turn queue filled up", and one whose sender cancelled while it waited answers "the
send was cancelled before the session had room". A session that exists is never
reported as not found.

A refused message is announced once, with an `abandoned` event, by the entry that
gives up on it: a gateway message, a `session send`, or an awaited seed whose sender is
answered at once. A retry loop does not announce its attempts. The coordinator's
delegation, the handoff delivery and the resume after a restart retry silently, and
announce the refusal once when they give up. A session the daemon restarted and could
not resume in the time allowed stays pending for the next start, it is not forgotten.
While it is running, the session carries a status line saying so; a session that is
not running gets no event, only a line in the daemon log.

Late events of a one-shot seed, such as its transcript or its usage, are delivered one
at a time: no two of them overlap, and none is delivered once the seed's consolidation
has begun. Their order is the order in which they take the delivery lock, which is not
guaranteed to match the order in which they were produced when several arrive at once.
Queue events of such a session are not transcript writes: they go straight to the events
socket, without waiting for the delivery lock, so a queue operation never waits for a
transcript write.

A refused `queue pick` or compaction request has no event: those are not messages,
and the verb's reply carries the refusal. Nothing else leaves the queue without an
event.

`queue list` shows only the messages: the pick and compaction requests that wait in
the same queue are left out.

Each change to a message in the queue also goes out on the events socket as an event
of type `queue`, on the session's frame. Its `value` is the identifier `queue list`
shows, and its `queue` object carries `op`: `added` when the message is queued,
`taken` when its turn takes it, `dropped` when `queue drop` removes it and `edited`
when `queue edit` rewrites it. The event goes to the clients of that socket only, never
to a gateway, and it carries no text: a client reads the message with `queue list`. A
refused drop or edit sends nothing, and neither do the pick and compaction requests
that wait in the same queue.

Listing needs the viewer role, and dropping or editing needs the member role. A
session never reaches these verbs, its own queue included, and a steward never
does. The verbs change the queue and write nothing to the state
file.

## The transcript of a session

`herrscher session log --name <session> --json` returns the newest entries of the session's transcript in file order, oldest first, as a JSON array. The entries of a session are capped at 200 by default, and `--limit` gives another cap.

Each entry is an object with these keys:

- `ts`: the time the entry was recorded, in RFC 3339 UTC.
- `role`: `user`, `assistant` or `notice`.
- `origin`: on a `user` entry, the gateway that brought the message, such as `discord` or `telegram`. The key is absent when the origin is not known: a message sent by `session send` without `--origin`, a handoff or a seed, and every entry written before this key existed. Assistant and notice entries never carry it.
- `text`: the text of the entry. `displayed`: the text the human saw, present only when it differs from `text`.

Transcripts written before `origin` existed stay readable: their entries simply have no `origin` key.

## The backstage of a session

`herrscher session backstage --name <session> --json` lists the exchanges between sessions in the descendance of a session: the messages sent to it and by it, the briefs and reports, and the messages from a session to another. It walks the live sessions below the session at any depth and the closed agents recorded under each of them. Only entries that name their sender are listed, so the operator's own messages stay on the gateways.

Each line has `date`, `from`, `to`, `kind` and `text`. The `kind` is one of `consigne`, `compte_rendu`, `fusion` or `message`, the last one for a message one session sent to another with `session send`. Entries are sorted by their parsed time, so stamps with fractions of a second keep their order.

The listing is bounded: `--limit` keeps the newest entries (default 200, `0` for every entry), and `truncated` is true when older entries were left out. A session the caller may not read is not listed and sets `hidden` to true, so the answer is incomplete; the sessions below it that the caller may read still appear. `hidden` is a boolean: it is `true` as soon as one session is left out, and no count of the left-out sessions is given. `unreadable` counts the damaged lines met in the transcripts that were scanned, and a `--limit` that is not a non-negative integer is refused.

Closing a sub-agent moves its transcript into an archive named `<name>.closed-<timestamp>`, beside the live transcripts, and the parent keeps a closed-agent row that names it. An archive lives exactly as long as that row. It is deleted when the row leaves the parent's list (the list keeps the 20 newest closed agents), when the parent is closed, or, for a sub-agent whose parent is already gone, when the sub-agent itself is closed. A removal whose state save fails deletes nothing. The backstage reads an archive only when its parent is readable and the sub-agent belonged to the same person as its parent (or had no person); otherwise the archive is left out and `hidden` is true.

## The state file

`state.json` is a JSON document that the daemon reads at start and writes on
each change. A file that does not decode is refused by `herrscher serve` and by
every command that reads the state, with the JSON decoding error. The file is
left as it is.

The daemon writes the file only when its bytes change, in the order the changes
were made, so an older state never replaces a newer one on disk. A change whose
write fails is undone in memory as well, and the caller gets the error.

### The instance id

Each daemon has an instance id, a slug that namespaces its worktrees, branches,
sockets and channel titles, so daemons that share a repository or a home do not
collide. It is taken from the first setting given, in this order: `serve
-instance` or `HERRSCHER_INSTANCE_ID` (or `"instance"` in `config.json`), then
`HERRSCHER_OWNER_ID` (or `"owner"` in `config.json`), whose id is `u` and the
last eight characters of the owner snowflake. With none of them, `serve` generates
one (`h` and eight random characters), writes it into the state and announces it.

Once the state holds an id, that id never changes. A different setting refuses
the start and the refusal names the stored id. A stored id that is not valid
(lowercase letters, digits and dashes, at most 16 characters, no leading dash)
refuses the start too, since paths built from it could leave their folders. A
`serve` refused because another daemon holds the instance lock writes no id.

`serve` reads `HERRSCHER_INSTANCE_ID` and `HERRSCHER_STATE_DIR` after loading its
`--env-file`, so the service env file sets them. Operator commands and
`herrscher "<task>"` load no `--env-file`: their shell needs the same values, or
`HERRSCHER_ENV_FILE` pointing at the service env file. An operator command takes
the stored id or the configured one, and writes the configured one with the first
change it saves. It never generates an id: on a state with neither, commands
that only read still run, and commands that write refuse until `serve` has run
once or an id is configured. `herrscher "<task>"` with no daemon running holds the
state lock and generates the id as `serve` does.


## Memory

An Obsidian vault, provisioned for you, scoped shared-per-project and
private-per-agent, and recalled before every turn.


## Learning

Opt-in consolidation of a session's work into scoped nodes, with aging, semantic
merge, cross-agent promotion, and archiving you can undo.


## Skills the agent writes for itself

An agent that just spent three turns working out a procedure writes it down with
`<skill name="…">`, and finds it again next session as an ordinary skill: in the
menu, expanded on demand, beside the ones the repository committed.

The node is the truth and the disk is a projection, which hands the skill aging,
semantic merge and reversible archiving without one rule of its own. Use is what
keeps it alive: the engine reports which skills a turn activated, that refreshes
their date, and the sweep archives the one nobody reaches for.

Two boundaries matter here. The rendering lives in a root of its own and never in
`.claude/skills`, because it deletes what it no longer projects and must not be
able to delete a file someone wrote by hand. And a repository skill always beats
a learned one.

A skill writes and revises itself freely in its agent's private scope, but
crosses to the shared project scope only on a `herrscher skill approve --key <key>`, the
orchestrator's verb (`--revoke` takes it back), which marks the learned skill approved and
keeps its fields. `herrscher skill reject --key <key>` is the refusal: it archives the learned skill,
clears its approval and marks it rejected, so it leaves the menu; as for approve, only a person may run it.
`herrscher skill list --json` lists the learned, installed and configured skills, one row each:

- `name` identifies the row. For a learned skill it is the full key, `agents/<agent>/skills/<skill>`,
  so two agents that learned the same skill name are two rows. For an installed skill it is the
  skill name. For a configured skill it is the directory of the skill, because two roots may declare
  the same name.
- `label` is the name the menu shows: the last segment of a learned key, or the skill name. Two learned
  skills of the same last segment can both be listed, one per agent, and a session is handed at most one
  of them: its agent's private skill, or else the shared one.
- `origin` is `learned`, `installed` (the home directory) or `config` (a root of `skills.roots` in
  `config.json`, searched by the engine after the repository, learned and home directories).
- `scope` is `agent` for a learned skill still private to the agent named in `agents`, `project` for
  an approved learned skill, which every agent of the project loads, and `user` for an installed skill
  or a configured root.
- `approved` and `sharing` (`approved` or `private`) describe learned skills only. An installed or
  configured skill has no `sharing`: nothing approves it, it is simply present in its directory.
- `sessions` is the number of distinct sessions that opened a learned skill in the retention window, 0
  when none did. It is on learned rows only, and it is left out of every row when an opening day file
  cannot be read or the openings cannot be read at all.
- `offered` says that herrscher's skill engine proposes the skill. It is false on every row when the
  `skills.enabled` switch in `config.json` is off. Otherwise:
  - a private learned skill is offered when it is the first of its agent's private skills of its label, by
    key, so one agent's private skill never hides another agent's;
  - a shared learned skill is offered when it is the first shared skill of its label, by key, and the
    sessions that have no private skill of that label load it;
  - an installed or configured skill is offered when no shared learned skill has its label, and the engine
    keeps it among the skills of its name: it searches learned skills first, then installed skills, then
    configured roots, and keeps the first skill of each name, so an installed skill hides a configured root
    of the same name.
  - an archived learned skill, or one with an empty body, or one whose last segment cannot name a folder
    (empty, `.`, `..`, or containing `\`, a space or a control character), is never offered, and it does not
    exist for the local orchestrators, whether a session seed or a bridge: they recall and search through a memory
    that hides it. A recall of its key fails with `fs.ErrNotExist` and the same message as a recall of any absent
    key, `recall "<key>": file does not exist`: the memory's own message, which may name a path on disk, is replaced
    for every absent or hidden key, so a plugin cannot tell them apart. No node, edge or link the memory returns
    names it, and a link to it is dropped exactly as a link to an absent key is. Every link target is resolved,
    whatever its key: a target that the memory returns as a skill that `IsProjectedSkill` rejects is dropped, and
    so is an absent target. Each distinct target is resolved once per recall or per search call, whatever the number
    of batches it takes, and one call resolves at most 256 targets: the links past that bound are dropped, and the
    logger gets one warning naming the root key and the number of links dropped (for a search, the key of the first
    node of the last batch that lost a link, and the links dropped in that batch). A resolution that fails with any
    other error makes the recall or the search return that error, wrapped with the key of the target, so a memory
    outage is never shown as a missing link.
    The cost at worst is therefore bounded per call: a recall makes one raw recall of its root and at most 256 raw
    recalls for its targets. A search makes at most 10 raw searches, one per batch (the batch size starts at the
    limit and doubles up to 512, so a limit of 1 gives the most batches), each returning up to 512 nodes, and at most
    256 raw recalls for its targets in all, however many batches it takes.
    A search returns up to its limit of visible nodes: when the memory hid some, the search asks again for twice
    as many nodes, up to 512 nodes requested per call, and stops as soon as the limit is met or the memory returns
    fewer nodes than it was asked for. It can therefore return fewer than its limit when the memory runs out or
    the ceiling is reached. Without a limit (0 or less), the memory is asked once, with that same value, and every
    visible node it returns is kept. The projection and this list apply that same rule.

  A backend that loads its skills natively does not receive this menu: `offered` describes the menu herrscher
  builds, not what such a backend loads. The list does not see the skills of the working repository: one of
  them with the same name hides a listed skill at run time while `offered` still says true. Ranking runs over
  the whole list, and `limit` (50 by default) only truncates the learned rows returned afterwards; installed
  and configured rows are always returned. When `config.json` is unreadable, no row is offered and no configured
  root is listed; the daemon logs a warning and the rest of the list is still returned.

Each active learned skill with a body, whose last segment names a folder, is projected to a `SKILL.md` under
the learned root of the working directory, in a folder named from its key: every byte outside ASCII letters,
digits, `-` and `_` is percent-escaped. An escape longer than 200 bytes keeps a prefix of itself, a `.`, and
the first 16 bytes of the SHA-256 of the key in hexadecimal, so no folder exceeds the 255-byte name limit and
two keys never share one. Folders of skills that are no longer active are removed. When the orchestrator
cannot list learned skills, the session keeps the folders on disk and removes only the legacy ones, those
whose name has no `%`. When a directory of the projection is a symbolic link, nothing is written or removed
and a warning is logged. An empty private skill is not projected, so the shared skill of the same name takes
its place in that agent's session.

The `agents` field is present only for `agent`: no per-agent skill selection exists,
so a `project` or `user` skill has no list of agents and is loaded by all of them. Its body
comes from the journal, which carries chat messages and web pages, and promotion
is the one place where the blast radius goes from what this agent believes to
what every agent executes.

Off by default: `MEMORY_LEARNED_SKILLS`.


## Delegation across vendors

An agent delegates from its shell with `herrscher session` commands. The calling
session is always the one that speaks, so a command never names it:

- `herrscher session delegate --agent <agent> --task "<mission>" [--role
  <role>]` starts one worker on that agent.
- `herrscher session fanout --agent <agent> [--role <role>] "<task>" "<task>"
  ...` starts one worker per positional task.
- `herrscher session route --task "<mission>" [--role <role>]` lets the host
  pick the agent.
- `herrscher session seal --expected <n>` declares how many workers the cohort
  waits for.
- `herrscher session merge --worker <worker>` merges a worker's branch into the
  lead's.
- `herrscher session done --summary "<summary>"` reports the work to the lead.
- `herrscher session relay --agent <agent> --task "<mission>"` hands a task to a
  new session of an agent, with no parent.

Workers inherit their agent's vendor, or the lead's when the agent names none, so
one run can mix Claude, Codex, Cursor, Grok and Antigravity.

Coordination outcomes (a worker started, a refusal, a report) are published on
the session's event bus: a coordination event for each one, and the status line
that reports it.

## Worker roles on a small model

Mechanical work (searching, summarising, pruning) does not need the model that
leads the conversation. An agent can name a model per worker role in a
`worker-models` file in its home, one `role=model` per line:

```
research=claude-haiku-5-5
summary=claude-haiku-5-5
```

A role is a lowercase name made of letters, digits and `-`, starting with a
letter. The file is strict: a line without `=`, a role that is not a valid name,
a missing model, a model holding `=` or a space, or a role set twice refuses the
file, and the refusal names the agent and the line number. A file that exists but
cannot be read is refused the same way when a role is used. The file is absent by
default, and then nothing changes: delegations run on the agent's usual model.

With roles configured, the delegation block lists them next to the agent
(`roles: research=claude-haiku-5-5, summary=claude-haiku-5-5`) and names the
flag that selects one: `--role`, as in
`herrscher session delegate --agent scripter --task "<mission>" --role
research`.
An agent whose file cannot be read is still listed, with a
warning line in place of its roles that gives the cause, and a delegation to it is
refused. The worker then starts with the role's model as its explicit `--model`,
on the agent's backend, or the lead's backend when the agent has none, and does
not inherit the lead's command. The model is checked like any `--model`: a model
of another vendor than that backend is refused, and so is a role the agent does
not declare, and so is a role whose backend cannot be resolved at all. All these
refusals happen before any session is created and are reported in the session's
language.

Fan-out and routing take roles too.
`herrscher session fanout --agent scripter --role research "<task>" "<task>"`
runs each of its tasks on the role's model, and
`herrscher session route --task "<mission>" --role research` lets the host pick,
among the agents that declare that role, the best match for the mission; when
none does, nothing is created. Without `--role`, route ignores roles. The
refusals above apply to each of these commands, and a worker never falls back to
another model.

A role route looks first at the agents whose `worker-models` file is readable and
declares the role, and picks the best match among them. An agent with a broken file
is only considered when no readable declarer matches the mission, and then its
refusal names the cause. A healthy agent is therefore never refused because another
agent with the same tags is broken.

The roster is read once per delegation block, and the agents, their roles and the
causes all come from that one reading. A cause is a message the host localizes, and
the shared roster contract has no field for it, so it travels through an optional
method of the host roster instead of through `AgentInfo`. When the agents root cannot
be listed at all, no agent is offered for that block and the daemon logs a warning
in the journal.

The role can be named in one place only. A request whose agent already names a
role
after a slash (`--agent scripter/research`) and whose `--role` is another value
(`--role audit`) is refused, in a delegation and in a fan-out, while the same
value
twice is accepted. A request that carries a model without a role is refused too,
because a model is only ever the one mapped to a role. The commands never set a
model,
so this refusal concerns only callers of the coordinator. An empty role after
the slash
(`--agent scripter/`) is refused before anything is created. A request with no
agent
before the slash (`--agent /research`) is refused the same way, before anything
is created.

The role is named by `--role`, never by a keyword. `route` names no agent, so
its
role is the `--role` flag alone; a route without `--role` takes no role.

The other ways to cut what a session sends to the model are in
[Context tokens](context.md#reductions).

## Choosing a session's vendor

Without `--model`, a session's vendor is the first of these that is set:
`--vendor`, then the vendor whose CLI the `--cmd` binary is (`claude`, `codex`,
`agent`, `grok` or `agy`), then `HERRSCHER_BACKEND`. A `--cmd` left unset is the
host's default command (the `cmd` of `config.json`, then the one of
`HERRSCHER_BACKEND`, then the one of the installed backend shown first in the usage panels), and a vendor whose CLI is not that command runs its own
default instead, so `--vendor grok` runs `grok` without a `--cmd`. With `--model`, the model names its
vendor: `--vendor` or `HERRSCHER_BACKEND`, when set, must agree with it, and
without either the model's vendor is used.

`--effort <level>` sets the reasoning effort of a new session. The level must be one of the
efforts the resolved model offers, and a model that offers none refuses `--effort`. The check
runs before anything is created, and the level is appended to the session's command as
`--effort <level>`. A `--cmd` that already sets `--effort` refuses it too, so only one of the
two decides.

`herrscher session effort --name <session> --effort <level>` changes the effort of a live
session. The level is checked against the model the session runs, the same way as at
creation, and a refused level changes nothing. The level replaces the previous one in the
session's command, the session restarts with it, and its conversation goes on, since the
resume token is kept. The change applies from the session's next turn, and the reply says
so. A session that is in a turn refuses the change until that turn ends, and `session list
--json` shows the new level as the session's `effort`.

`herrscher session relaunch --name <session>` starts a live session again on the soul its
agent holds now. The engine restarts in the same worktree, on the same host and account, and
the reply says whether the conversation is kept: with `--json` it returns `name` and
`resumesConversation`. The conversation is kept when the session has a resume token. The
command refuses an unknown session, an archived one, one with no agent, one that
works in the repository itself, one in a turn, and one with turns waiting in its queue. When
the new start fails, the session is started once more with its conversation and the error
says so: its folder already holds the new soul, but the session stays listed under
`soulSessions` until a relaunch succeeds. `agent show <name> --json` lists, under `soulSessions`, the open sessions of the
agent that still run an older soul, as `name` and `title`, so a session shows up there from
the moment its agent's soul changes until it is relaunched.

`session create --no-agent` starts a session without an agent. It takes precedence over the
daemon's default agent, so the session gets none of that agent's model, account or
persona. Combined with `--agent`, the command refuses both, before anything is created.

`session switch --model <model>` within the same vendor keeps the conversation: the resume
token and the interrupted-turn mark are kept, and the session restarts on the new model. No
handoff is sent then, whatever `--handoff` says, since the session already knows its turns. A
switch to another vendor starts a new conversation, since a vendor's resume token means
nothing to another vendor.


## Agents that start their own turns

A schedule wakes a session on a cadence with nobody in the room.

```bash
herrscher schedule add --name digest --agent scout \
  --cron '0 9 * * 1-5' --task "read yesterday's PRs"
```

That hands the task to the session every weekday at nine, and `--every 30m` does
the same on a fixed period.

An `--agent` target owns exactly one session, named after the schedule and
reused, so a daily job leaves one worktree behind and not three hundred and
sixty-five. A `--session` target names a session you already have, and a window
whose session is gone is skipped rather than served by a session invented in its
place.

The turn enters the same queue a human message does, so it crosses the budget
gate, memory, skills and the fan-out to the gateways with no code of its own. A
schedule never has two turns in flight: a cadence faster than a turn degrades to
as often as it can, instead of building a queue with no bottom.

Windows missed while the daemon was down fire once on the next start if they fall
inside a grace period (one hour by default), and the turn is told in its own
prompt that it is late and by how much, so a reply written at 09:45 does not
claim to be the 09:00 one.

`schedule list` says the next window for each, `pause` and `resume` stop and
restart a cadence without losing its history, and `schedule run` fires one by
hand without moving it. That last one is how you read a task's first reply before
letting it run unattended.

## Agents with their own voice

An agent can speak under its own name on each chat platform, with a bot of its
own, and it decides when it answers. Two optional files in its folder
(`~/.config/herrscher/agents/<name>/`) say so:

- `reply` holds one rule: `mention` (the default, when the file is missing),
  `channels` or `never`.
- `channels` lists the conversations where a `channels` agent answers every
  message, one `gateway:conversation` per line, for example
  `discord:123456789012345678` or `telegram:-1001234567890`.

```bash
herrscher agent set-reply rin channels discord:123456789012345678
herrscher agent show rin
```

`set-reply` with no channel keeps the list already there. A shell
`herrscher agent set-reply` runs in its own process, so the daemon reads the
new rule from disk within 5 seconds, and the gateways keep the old one until
then. A command run from a live session reaches the daemon and takes
effect at once. `agent show` prints the rule, the channels, and for each gateway
whether a bot token is set, never the token itself. It also prints the two context
switches, `context-delta` and `stable-prefix`, each as `on`, `off` or `inherit` (the
daemon default), or as `invalid` with the value received for a file that stops the
session, so an operator sees what a session will use. A file holding a rule that
is not one of the three is an error: the directory logs it and the agent answers
nowhere, so a bad file cannot make an agent talk everywhere.

`herrscher bot list --json` returns `{"bots":[…]}`, one row per agent and gateway
that has its own bot token or a saved rule: `agent`, `gateway`, `active`,
`answers` (messages accepted in the last 7 days), `vendor`, `model`, `account`,
`answersTo` (the triggers answered), `hourly`, `perMinute` and `daily` (`null` when
no limit applies), `persona` (the agent's soul, as `agent list` shows it) and
`pending` (the approvals waiting in the bot's sessions on that gateway). An agent
without a rule answers every trigger, without limits. `readOnly: true` is listed only
when the rule answers unknown people in read mode (`--unknown read`); it is left out
otherwise. The host roles are not listed, because they belong to people and not to bots.

`herrscher bot show rin discord --json` reads the bot of `rin` on `discord`, as the
platform and the daemon know it, without changing anything. The daemon facts are
`gateway`, `active` (the rule), `partial`, `application.token` (masked) and
`application.store` (`vault` when the token comes from the vault), and `access.unknown`
(the rule for unknown people: `ignore`, the default, or `read`). The platform facts
come from the gateway: `handle`, `server`, `connectedAt`, `latencyMs`, `profile`,
`presence`, `application.id`, `application.inviteUrl`, `application.intents`, `places`,
`commands`, `limits.messageLength`, `permissions` and `events`. The platform read is
bounded to five seconds; a slow or failing platform gives the daemon facts with
`partial` set to `true`. An agent with no bot of its own on the gateway gets the
daemon facts only, with no error. A field the daemon does not know is left out, not
guessed. The sensitive waits are not read yet.

`access.roles` lists, by name, the groups of the platform (the roles of a server, for
instance) that the role map links to `member` or `viewer`, and `access.rolesScope` says
in the language of the caller what those groups open. A group that is not in the role
map is left out, and so is a mapped group the gateway does not name. Both fields are
omitted when no group is linked, or when the platform or the role map cannot be read.
They are changed with `herrscher role map add <group> <role>` and
`herrscher role map remove <group>`.

`access.approvers` lists the people who may answer approval requests, as
`{"name","scope"}` entries, owners first, then by name. `scope` is a sentence in the
language of the caller: an owner answers every request, an operator answers their own
and those naming no one, except those only the owner may answer. The list is the same
on every gateway. An identity that holds a role but belongs to no person is not listed.
The field is omitted when the people cannot be read. The role of a person is changed
with `herrscher role grant`.

`herrscher bot set rin discord --active off` sets how `rin` answers on `discord`.
It takes `--active on|off`, `--answers-to mentions,replies,private` (empty answers
to nothing), `--hourly N`, `--per-minute N` and `--daily DOLLARS` (0 removes the limit). The name and
the gateway can also be given as the two operands, in that order. At least one
setting is needed, and a value the command does not accept refuses the whole change,
which then writes nothing. The gateway must run here. `active off` silences the
agent on that gateway at once, and an agent that is off or does not answer a trigger
drops that message in silence. The operator and the terminal are counted but never
limited; every other linked person and every guest is limited. `--hourly` counts one
person at a time and `--per-minute` counts all people together. `--daily` caps what
the bot's sessions on that gateway spend since local midnight, read from the usage
ledger: once reached, messages are dropped in silence until midnight. The cost lands
after the reply, so the cap is best-effort, and when the usage cannot be read the
message is let through and logged. A message is counted when it is accepted and
given back when the send fails, so a failed send is not counted. A refused message
is not counted.

The same command sets the public face of the bot on its gateway: `--about TEXT`,
`--nickname TEXT` and `--banner FILE`. A flag left out keeps what the platform has,
an empty text clears it, and `--banner ""` removes the banner. A banner file is read
like `agent avatar store` reads a picture. `--inherit-image on|off` makes the bot
show the picture of the agent: `on` writes the picture as the agent shows it, framed,
and every later change of the agent picture or of its frame rewrites it on each
gateway where it is on. `off` leaves the picture of the bot as it is. `on` is refused
when the agent has no picture or its picture cannot be read. The values are checked
first, then the platform is written, and the rule is stored only once the platform
has taken the change. When the platform refuses or does not answer in time, the
rule is not stored and the reply says so; the platform may have kept part of the
profile, and `bot show` tells which. When a change of the agent picture cannot reach a
gateway, the agent picture still changes and the reply names each gateway that did
not follow. `bot show` reports the flag as `profile.inheritsImage`.

`--inherit-name on|off` does the same for the nickname: `on` writes the name of the agent as
the nickname of the bot and keeps the rule, `off` only changes the rule. `--inherit-name on`
cannot be combined with `--nickname` in one command. A `--nickname` alone sets the nickname
and turns the rule off. `--inherit-image on --inherit-name on` is sent to the gateway in one call.
An agent that holds a bot token can be renamed: the token moves to the new name in the vault,
and the live bot takes the new name without reconnecting. The reply names each gateway whose
live bot could not follow, which keeps the old name until the daemon restarts, and each gateway
whose rule is on and whose nickname did not follow. A rename is refused, with nothing changed,
when the token of the new name is already taken, when the key is shared with another name
(`my-agent` and `my_agent`), or when a token of the daemon environment differs from the vault copy. `bot show` reports the
flag as `profile.inheritsName`.

The presence of the bot next to its name is set by `--status VALUE` and `--activity VALUE`,
whose values are the ones the gateway offers (`bot show` lists them under
`presence.statuses` and `presence.activities`), and by `--activity-text TEXT`, one line of
at most 128 characters, trimmed at its edges. An empty value keeps the default of the
platform. The activity text shows only together with an activity, and an activity only
together with its text. These settings need a bot of the agent on that gateway: an agent
that speaks through the gateway's own bot is refused before anything is written. A value
the gateway does not offer is refused, and when the gateway does not give the list of
values the presence is refused too, so nothing is stored. `--active` and the presence settings make
the platform apply the change at once; when it does not answer, the rule is kept and the
reply says that the gateway applies it later. `bot show` reports the stored settings as
`presence.status`, `presence.activity` and `presence.activityText`.

`--show-session on` adds to the activity text the title of the session running for the agent
(its name when it has no title), as `activity text · title`, and follows the change when the
running turn starts, ends or another session takes over. `--show-session off`, the default, keeps the
activity text alone. Shown on the bot, the title becomes visible to everyone who sees the bot,
so only switch it on when that is wanted. The setting needs an activity, and `--activity ""` is refused
while it is on; both can be given in one command. When no session runs, the bot shows its activity
text alone. `bot show` reports it as `presence.showsSession`, and the running session as `presence.session`.

`--unknown ignore|read` sets what the bot does with an unknown person, a guest who is not
a known person of the daemon. `ignore`, the default, leaves every message from a guest
unanswered, in any session, and refuses a guest who asks the agent to open a session
through the bot. `read` answers a guest only in a session in plan mode behind an approval
gate, where the agent reads the project but writes nothing; the guest does not get a
session in another mode. What the agent reads in the files of the session can then come up
in the chat, so switch it on only where those files may be seen by anyone who writes there. A guest who asks for a new session on an agent that has its own
bot, or on the default agent when it names none, gets a session in plan mode under `read`, and nothing is created under `ignore` or
when the engine refuses plan mode. Messages a guest sends through a mention or a salon
pass the same rule. A value other than `ignore` or `read` is refused and nothing is
written; a rule file holding another value is an error and the bot stays silent. `bot show`
reports it as `access.unknown`, and `bot list` shows `readOnly: true` when it is `read`.

`herrscher agent soul history <name> --json` returns the versions of the persona
as `[{"soul","createdAt"}]`, the newest first. Each `set-soul` that changes the
persona keeps the version it replaces, up to 50 versions per agent (the oldest
is dropped first). Rewriting the same text adds nothing. Anyone who can read
`agent show` can read the history.

`herrscher agent soul write --prompt "…" --json` drafts a persona from a phrase
and renders `{"soul":"…"}`. With `--soul "…"` it rewrites the persona given
instead. It runs one model turn outside every session, in an empty temporary
folder removed after the turn, with no project, no worktree and no memory. The
tools of the backend are not switched off. It saves nothing: `set-soul` saves the
text. The phrase is at most 2000 characters and the persona 8000, given or
drafted, and the turn stops after two minutes. An empty draft is refused. The command is operator only and a session cannot run it. Its
spend is recorded in the usage ledger without a session, and it is refused when
the day spend already reaches the day cost cap.

The user notes are one shared text, `USER.md`, at the root of the agents folder,
delivered to every agent in each session under the `AGENT_USER_BUDGET` cap.
`herrscher soul shared --json` returns `[{"name":"USER.md","agents":N,"soul":"…"}]`,
or `[]` when none is set. `herrscher soul set-shared --name USER.md --soul "…"`
sets it (operator role); an empty `--soul` removes it, and any other name is
refused. No agent can be named `USER.md`.

`herrscher soul templates --json` returns the templates an agent can start from, in this order: `[{"name","soul","description","icon","tags","starter"}]`. Eight are built in, in the operator's language: Companion (the herrscher default, with an empty soul), Reviewer, Artist (tagged `art`), Blank, then Auditor (looks for security flaws), Writer, Tester and Architect. The first four are the starters (`starter` is true). `icon` and `tags` are absent when a template has none. Any role that can read `soul shared` can read the templates, which change nothing. The text output is one line per template.

The bot token of an agent on a gateway is a daemon secret, not a file of the
agent's folder. Its name is the gateway kind and the agent name in capitals, with
dashes turned into underscores, followed by `_BOT_TOKEN_`: `DISCORD_BOT_TOKEN_RIN`,
`TELEGRAM_BOT_TOKEN_MY_AGENT`. Keep it with `herrscher bot token rin discord` from a
terminal, which asks for the token with echo off. The token is never an argument, and
the daemon refuses the command, from the app or a session, with the line to run in a
terminal. Two agents whose names map to the same key (`my-agent` and `my_agent`) get
no token at all: the command refuses and names both, and the daemon says so once. The daemon reads these tokens when it starts,
so restart it after setting one.

`herrscher bot place rin discord salon-general` makes `rin` answer in one more
conversation on `discord`. The conversation is a channel name, a `#name`, a mention
of the channel or its identifier, and the bot must be able to see and write there.
Its identifier is added at the end of the agent's channels, and the reply rule becomes
`channels`, which keeps the answers to mentions. Channels kept from an earlier rule
count again, so the command names every conversation where the agent now answers.
When the agent already answers in that conversation, the command says so and writes
nothing. An agent whose reply
rule is `never` is refused: `herrscher agent set-reply rin channels` must come first.
A conversation that is unknown, ambiguous or not visible to the bot is refused and
nothing is written. When the platform does not answer, the command says so instead
of calling the conversation missing. The bot's presence is refreshed once the
conversation is written; when the refresh fails the conversation is kept and the
answer says the presence was not updated.

`herrscher bot duo pr` sets when the default reviewer reads the work of a session. The
moment is `request`, the default and the setting when no file exists, which leaves the
reviewer to be asked for; `pr`, which has the default reviewer read the session's work
before the session opens its pull request; or `turn`, which has it read the HEAD commit
at the end of each turn of the session. Any other word is refused with the three words
allowed. `herrscher bot list` states the moment and the default reviewer, or says
that none is set, and `herrscher bot list --json` carries it as `duo.when`. With `pr`,
`session pr open` from the session itself starts the default reviewer on the HEAD commit
and refuses with the name of that reviewer: reopen once its verdict is in. The reviewer
gives its verdict with `session pr verdict`, which works without a pull request, and the
verdict is not shown as the review of any pull request until one is opened. A refused
open releases its reservation. When the verdict is approve or changes, or the review has
failed, the open goes on whatever the head. The open goes on without a review when the
open comes from a person, when no default reviewer is set, when the reviewer runs the
agent of the session, when the session was delegated, or when the reviewer cannot start:
the failure is logged and the open goes on.

With `turn`, the default reviewer starts on the HEAD commit at the end of each turn that
completed: a turn that failed or was interrupted starts nothing. The review starts only when
the default reviewer is set and is not the agent of the session, the session is not
delegated, runs on this host, and has its own isolated worktree without any uncommitted
change or untracked file, and HEAD is ahead of the base branch, differs from the
last commit reviewed, and has no review running. A turn that another session started never
starts a review, so that a reviewer cannot answer itself forever. The review runs in the
background, bounded by the spawn limit, and the daemon cancels it and waits for it when it
stops. A failure to start is logged and never fails or blocks the turn. `session pr open`
is not gated by `turn`.

## Agent profile

Every field of an agent's profile can be read and changed from the command
line, and the daemon answers the same verbs for the desktop app. Each read
takes `--json`.

- `agent rename <name> --new-name <new>` moves the agent's folder and its bot
  tokens with it. In the daemon state, the sessions (open and archived), the
  schedules, and the MCP and skill settings that name the agent take the new
  name, in one write. The access the agent holds on each connector instance
  moves too, in one write per connector catalogue. If any of these writes
  fails, the folder, the tokens and every file already written go back to what
  they held, and nothing is renamed. Settings already stored under the new name
  are replaced, so the renamed agent keeps only its own. A session that was
  running keeps its worktree and its branch, gets the new name for the events
  it publishes from then on, and finds the new name when it is restarted. Its
  memory scope stays on the old name until then, and the journals keep the name
  they were written with. The issue triggers in `config.json` are not rewritten:
  the reply of `agent rename` lists the repositories whose trigger still names
  the old agent, so they can be set by hand, and the rename still succeeds. When
  `config.json` cannot be read, the reply lists none and the daemon log says so.
  `agent delete <name>` removes the folder and is refused while
  a bot token is set for the agent on any gateway: remove the token first, so no
  bot is left answering for a name that no longer exists. The check reads the
  tokens stored for the agent, so a gateway that is stopped still counts. A default agent follows a rename
  and is cleared by a delete. A delete does not stop the sessions that carry
  the agent's name: its reply lists them, and they keep that name until they
  are closed.
- Every `agent` command that takes a name also takes it without its flag
  (`herrscher agent create pixel --tags art`, `herrscher agent set-soul rin --soul "…"`).
  `agent rename` takes the new name after it, and the commands that set one field
  take the value after it (`herrscher agent set-avatar pixel 🎨`). An argument
  left over is refused. `commands --json` marks these parameters with `"operand": true`.
- `agent set-description`, `set-color`, `set-avatar`, `set-language`,
  `set-tags`, `set-model`, `set-host` and `set-account` each take `<name>` and
  `--value`. An empty value clears the field. `set-color` takes `#rrggbb`.
  `set-tags` takes a comma-separated list. `set-host` refuses a host that is not
  registered on this daemon, and `set-account` refuses an account the vendor of
  the agent does not have. A refused command writes nothing.
- `agent avatar` is the operator group for pictures. `agent avatar store --name <name> --file <path>
  --json` reads a PNG, JPEG or GIF on the daemon machine (at most 2 MiB, at most 4096 px a side,
  the format sniffed from its bytes) and returns `{"value":"<file>.png"}`. The file is named after
  its content, so storing the same bytes again gives the same value, and storing does not change
  the avatar. Any other file is refused with a translated reason. `agent avatar versions --name
  <name> --json` returns `[{"value","createdAt"}]`, the most recent first, at most 20: the oldest
  go first, never the current one, and a file is deleted only when no agent keeps it.
- `agent avatar frame --name <name> --zoom <100-150> --turn <0|90|180|270> --x <n> --y <n>` keeps the
  framing of the current picture, which must be a picture. An offset outside what the zoom allows
  is refused, not clamped. `agent show --json` then carries `avatarFrame` (`zoom`, `turn`, `x`,
  `y`), and the field is absent without framing. `set-avatar` to a different value clears the
  framing.
- `agent avatar content --value <value> [--zoom --turn --x --y] --json` returns `{"format":"png","data":"<base64>"}`.
  Without framing it is the original picture and its format. With framing it is the square around
  the circle the framing shows, turned and encoded as PNG. `<value>` is a stored value or a bank
  address `family:bank:hash`, read through the connector's `content` operation. An emoji is refused
  with a clear error.
- `agent set-fallback <name> --value <value>` sets what a session of the agent
  does when its provider has no quota left. `on` and `off` switch the move to
  another account, `off` keeping its sessions on the account they were given.
  Any other value is a model name: a session whose provider is out of quota,
  or down, switches to that model and to the vendor that serves it, which may
  differ from the agent's vendor. The vendor is stored next to the model
  (`fallbackVendor` in `agent show --json`). A model that no vendor serves is
  refused, and a refused command writes nothing. The switch is decided when the
  session is created, and only then.
  A provider is down when no key of its pool is usable and at least one of the
  cooling keys was sent there by an overload. A status cools a key only when
  the pool's failover statuses list it. A 529 is listed by default and counts
  as an overload; a 503 counts only when `statuses` under
  `keys.providers.<provider>` in config.json lists it.
  A pool of one key follows the same rule: its key cooling on the overload keeps
  the provider down until the cooldown ends. Each key keeps the status that
  cooled it, and that status decides the outage, not the last one the pool
  received: a pool whose key fell on 529 and whose last key on 429 is down, a
  pool whose only key fell on 429 is not. The status that last sent a key to
  cool is shown for display only. The model is taken on an outage only when its
  vendor differs from the one that is down. An outage is local: a session
  created on a remote host keeps its model, even when the local provider is
  down. A quota switch takes the model whatever its vendor. When the vendor of
  the fallback model is down too, the session keeps the agent model and the
  announcement says so. A pinned account (given with `--account`, or by the
  agent itself) never moves on quota, so the fallback model applies to it only
  on an outage. `off` clears the fallback model, so an agent set to `off` never
  falls back on quota or on an outage. `inherit` (the default) follows the
  daemon setting and clears the model and its vendor.
- `agent set-visibility --name <name> --value <value>` sets who may make the
  agent work: `everyone` (the default, which writes no file), `owner` (the local
  person alone), or `org:<name>` (the members of that organisation). An empty
  value restores `everyone`. An organisation the daemon does not know is
  refused, and a refused command writes nothing. `agent show --json` and
  `agent list --json` carry it as `visibility`. A visibility file that cannot
  be read closes the agent to the local person alone, with a warning in the
  log. The rule is checked when a session is created or foreseen, when a
  schedule that names the agent is added, resumed or fired by hand, when a lead
  delegates, hands off, fans out or routes a task, and on each chat message the
  bot door reads for the agent, which stays silent for a person the visibility
  excludes, whether or not the agent has its own bot. A schedule fired by the
  clock is not checked again. For delegated work the rule looks at the person
  of the delegating session, not at the author of the turn. A route picks the
  agent whose tags match the task best and is refused when that agent is hidden
  from the person, without trying another agent. Tightening the visibility does
  not close the sessions already open: their chat messages from an excluded
  person go silent, and the others keep working.
- `agent set-budget <name>` takes only `--session-cost <dollars>`, the default
  cost cap of the agent's new sessions, reusing the session cost cap; `0`
  clears it. A session created with its own `--cost-cap` keeps that value, and
  a session created without one takes the agent's cap.
- `agent set-memory-budget <name>` takes `--memory-recall`, `--skills-menu` and
  `--skills-expansion`, each a number of tokens. Only the flags given change,
  and every value is checked before anything is written.
- `agent set-default [<name>]` makes an agent the default, which a session
  created without `--agent` uses. With no name it clears the default.
- `agent set-default-reviewer [<name>]` makes an agent the default reviewer, the
  one that gives the review of a pull request. Only one agent holds it at a
  time: setting another replaces it. With no name it clears it.

`agent show <name> --json` returns the profile with the fields above, and `soulSessions`:
the open sessions of the agent whose soul differs from the one it holds now, as `name` and
`title`, sorted by name, an empty list when there are none. The profile fields are: `name`,
`description`, `color`, `avatar`, `language`, `tags`, `model`, `host`,
`account`, `accountFallback` (`on`, `off`, `inherit` or `invalid`), `fallbackModel` (empty
when none is set), `fallbackVendor` (empty when none is set), `sessionCostBudget` (dollars, `0` when none is set),
`default`, `memoryBudget` (`recallTokens`), `skillsBudget` (`menuTokens`,
`expansionTokens`), `avatarFrame` (`zoom`, `turn`, `x`, `y`, absent without framing), and the reply,
channels, soul and token state described above. It also returns `createdAt` (RFC 3339, the moment the agent was made,
absent when unknown), `sessionCount` (every session of the agent, archived ones
included) and `reviews`: for the default reviewer only, the sorted names of the
other agents that run a session holding a pull request, `[]` for any other agent.
`memoryCount` is how many memories the agent holds, absent when they cannot be
counted: no memory backend, a refused reader, or no answer within two seconds.
It also returns `delivered`, the files the agent's backend writes into its worktree, sorted by path, read from the backend's declaration: `path`, then `source` on the soul file, `includes` (`@USER.md`) when the shared text is delivered, `readers` (the backends that read the same path, given only when two or more do), `servers` (the number of MCP servers of the agent's set, on the MCP config file only, absent when the backend declares no MCP config format) and `permission` (the default permission mode, on the settings file only). `delivered` is absent when the agent has no backend.
`agent list --json` returns one row per agent with `name`, `home`,
`tags`, `backend`, `soul`, `description`, `color`, `avatar`, `language`,
`model`, `host`, `account`, `accountFallback`, `default` and `defaultReviewer`
(true for the one agent that is the default reviewer, false for the others).

A value the daemon refuses, such as a color that is not `#rrggbb` or a budget
that is negative, names its field and value and changes nothing.

## Files a backend sends back

A backend that writes files during a turn, such as a chart or an image, declares
`FileProducer`. For each of its turns the bridge makes a private directory
(0700) under the daemon state directory, in `outbox/<session>/`, and hands its
path to the backend as `Prompt.Outbox`. After the reply, the bridge takes the
files the backend lists and vets them: each must be a regular file inside that
directory, and no larger than the limit. At most 10 files a turn are sent, and a
refused file is named in the reply with a notice, its content never logged.

The limit is 25 MB by default. `outboundFileMaxMB` in `config.json` sets another
size in megabytes, up to 1024; a negative size or one above 1024 is read as the
default, with a warning at start. The daemon delivers the reply text first, as a
normal reply. The valid files then go through the gateway's `SendFiles` when the
gateway implements it, as a separate message without a reply target, because an
event carries no message ID to reply to. A gateway that does not implement
`SendFiles` gets a notice that names the files, without their paths. The files
go in batches of at most 10 files and 9 MiB, the limits of a Discord message.
The Discord gateway also refuses any single file over 8 MiB and names it in its
own message, so a limit above 8 MB only helps other gateways. A batch that fails
gets a notice that names only its own files, and the batches before and after it
are still sent. A batch whose send times out is named as not sent even when the
gateway delivered it late. When the turn is cancelled, the batches not yet sent
are named in a single notice. The turn directory is removed once the reply
is delivered, or once the turn ends without files. A directory a crash leaves
behind is purged when it is older than 24 hours: at the daemon start for every
session, and at the start of each turn for the outbox of that turn's session
only, so a turn still running in another session is never removed. When the
reply goes to another conversation than the one that sent the turn, its files
are not sent, and the reply names them in a notice, refused files included. A
backend without `FileProducer` gets no outbox, and its replies are unchanged.

