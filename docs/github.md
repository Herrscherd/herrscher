# GitHub connection

Herrscher reads a GitHub token for every forge operation: pull requests, issues,
reviews, checks. This guide shows how to give it one, check which one it uses,
and remove it.

## Connect with the GitHub App

```sh
herrscher connect github
herrscher connect github --host ghe.example.com
```

The command starts the device flow of the herrscher GitHub App. It prints a
verification URL and a one-time code. Open the URL, enter the code, and approve.
Herrscher then saves a connection named `github` for github.com, or
`github-<host>` for another host with its dots and colons turned into dashes.
The access token and the refresh token of the connection go to the vault of the
state directory (`HERRSCHER_STATE_DIR`, by default `~/.config/herrscher`), as the
entry `oauth.github.<name>`. The vault holds only ciphertext on disk. Tokens are
never printed, never passed on the command line and never written to a log. See
[Secrets](secrets.md) and [Connections](connections.md).

The access token expires after eight hours. Herrscher renews it with the refresh
token five minutes before it expires, and saves the new access token together
with the new refresh token: GitHub replaces the refresh token at each renewal.
You do not have to reconnect.

The refresh token has its own lifetime. When it runs out, the connection cannot
be renewed, and you run `herrscher connect github` again.

For GitHub Enterprise Server, pass `--host` with the instance name. The device
flow then runs against that host.

Pass `--folders owner/name,other/repo` to name the repositories the connection
covers. A connection covers only the repositories its folders name, so a
connection made without `--folders` covers none: no session and no operator can
reach a repository through it. The connect button of `setup` makes a connection
without folders.

The token and the forge port only ever go to github.com. Opening a pull request
works on github.com only: the forge port does not support GitHub Enterprise
Server yet, so a pull request for another host is refused. A repository on
another host, whether its URL is `https://`, `git@` or `ssh://`, is cloned
anonymously or with your own git or ssh setup, never with the herrscher token.

If the GitHub App is not installed on the account or the instance, or the forge
refuses its client ID or has device sign-in turned off for it, the command says
so and suggests the two alternatives below.

## Several herrscher processes

Herrscher processes that share a state directory coordinate through lock files
in that directory:

- A renewal holds a lock for its own host only. The lock file name is derived
  from a hash of the host, so a host with a port is handled like any other. A
  slow renewal of one host never blocks the token of another host.
- A process that needs a token while another process renews the same host waits
  for that renewal, then uses the token it saved. The refresh token is spent
  once.
- Each change to the saved connections runs under the vault lock
  (`vault.lock`), held only while the vault is read, changed and written. No
  lock is held during a network call.
- A renewal never overwrites a pair saved meanwhile, and never brings back a
  connection that was logged out while it was running.

The lock files stay in the state directory. Herrscher never deletes them:
removing a lock file that another process may hold would let two processes in
at once. The vault lock is `vault.lock`, and each host whose token has been
renewed leaves an empty `.forge.<sha256>.renew.lock` there. When no herrscher
process is running, you can delete these empty renewal files by hand; herrscher
creates them again when it needs them.

## Check the connection

```sh
herrscher connect status
```

For each connection, the output gives its host, its name, the source of its
token (`saved`), and whether an access token is held (`valid`) or missing
(`missing`). Then it gives the link to install the GitHub App and the link to
revoke it. Without a connection it says so and names `herrscher connect github`.

Status does not contact the forge: it does not read the login of the account,
does not show when the token expires, and does not renew it.

`herrscher health` adds a GitHub line to the health table: the token source and the
login, the permission on the repository of the current directory (the session worktree
when an agent runs it) when its origin is on github.com, and the requests left before
the rate limit resets. Without a connection
it is a warning that points to `herrscher connect github`, and a refused token is an
error asking you to connect again. The token is never printed.

The same state shows in `setup`, in the first section of the dashboard named
`connections`. It reads the connection as `connected as <login>, token source: <source>` or
`not connected`, and offers a connect action that runs the same device sign-in as
`herrscher connect github`, with the code to enter on GitHub and the link to install
the App. Skipping the section changes nothing.

A saved token the forge has refused is marked as refused. The token itself is
kept until you connect again or log out. An expired connection is not sent to
the forge: no renewal is attempted with it, and forge operations for that host
fail until you connect again.

## Warnings

Herrscher logs these warnings. Each one names the host and the error, never a
token.

- **refresh the saved forge token.** A renewal failed while the saved token is
  still valid. The saved token is used until it expires.
- **forge renewal not finished, using the renewed token kept in memory.** The
  renewed token could not be saved to the vault. It is kept in memory and used by
  this process; when this process stops before the vault is written, the saved
  connection is refused at the next start, and you run `herrscher connect` again.
- **mark forge token refused.** The mark that a token was refused could not be
  saved to the vault. The token is tried again at the next use.

## Log out

```sh
herrscher connect logout
herrscher connect logout --host ghe.example.com
```

This removes the connection of the host, its vault entries and its saved tokens.
It does not revoke the tokens on GitHub: the grant of the herrscher App stays
active until you revoke it.
Logout prints the page where you revoke it, and status prints the same link.

## Without a connection

Herrscher reads no other GitHub token: not `GH_TOKEN`, not `GITHUB_TOKEN`, not
the login of the GitHub CLI. A forge operation on a repository uses only the
connection that covers it (see
[Repositories covered by a connection](connections.md#repositories-covered-by-a-connection)).
When no connection covers the repository, the operation is refused, and the
message names `herrscher connect github`.

Cloning a repository for a session and opening its pull request from the
terminal use the same token, and only for `github.com`. An `owner/name` or an
`https://github.com/` URL is cloned with the token when one is held. A `git@` or
`ssh://` URL, and any repository on another host, is cloned without the token,
with your own git or ssh setup. A host name without a dot, such as an intranet
`gitlab`, is accepted in the `git@`, `ssh://` and `https://` forms and cloned
the same way. A pull request for a host other than github.com is refused. The
token goes to git through its environment, never on the command line or in the
clone's configuration. A clone asked for without an identified agent is refused by
default, before any clone starts: the caller's access to the repository is checked
first.

## Pull requests of a session

A session worktree can open and follow its pull request from the terminal, with
the same token and only for github.com:

- `herrscher session pr open --name <session> --title <title> [--body <text>] [--base <branch>] [--draft]`
  opens the pull request of the session branch. It does not push: the local
  HEAD must already be on the remote branch, or the command refuses. The origin
  must be a github.com repository. The base defaults to the branch that the
  local `origin/HEAD` names, and when that ref is missing `--base` is required.
  The session state records the number, the state, the draft flag and the URL of
  the pull request, all at once, and a session that already has one is refused.
  A session that runs on another host is refused
  too, and a second open while the first is still running is refused. If GitHub
  opens the pull request but the number cannot be recorded, the command reports
  the URL and the number so the pull request is not lost.
  With `herrscher bot duo pr` set, the session's own open first has the default
  reviewer read the work, and is refused until its verdict is in. With `herrscher bot
  duo turn` set, the reviewer reads the work after each turn instead, and the open is
  not gated; see [sessions](sessions.md).
- `herrscher session pr status --name <session>` shows the title, URL, state, draft
  flag, mergeability and head commit of the pull request. When the watcher stored a
  read of that same pull request 30 seconds ago or less, the status shows that read
  without asking the forge again. Otherwise it reads the pull request again and stores
  its state, draft flag and URL in the session. If the state cannot be stored, the status
  is still shown, with a notice that the state was not recorded; in `--json` the field
  `unrecorded` is then `true`. No option forces the forge read: a status
  older than 30 seconds always reads the forge. A `304 Not Modified` answer from the forge
  (`forge.ErrNotModified`, the pull request unchanged since the watcher's last read) does
  not renew the instant of that read: the status reads the forge again once the read is
  older than 30 seconds, even if nothing changed.
- `herrscher session pr show --name <session>` shows what the daemon already recorded
  for the pull request of the session. It does not refresh the state from the forge,
  does not publish any notice and does not write the session state. Without
  a recorded pull request it says `no pull request recorded for session <name>`; in
  `--json` it prints `{"recorded":false}`. With one, `--json` prints `recorded`, `number`,
  `url`, `state`, `draft`, `merge`, `checks`, `headSha`, `revision` and `latestReview`, the
  last values as the daemon stored them at the last refresh, with `title` and, when
  the last review is decided, its `remarks` (their sum) and `axes`, the remarks of each axis
  given to the verdict (see `session pr verdict`). `remarks` and `axes` are absent when the
  review gave no axis list. Each entry of `reviewers` carries `self`, true when its
  account is the connected login of the host, compared without regard to case; `self` is
  absent when that login is unknown. Reading `self` asks the forge once per host for the
  connected login and nothing else. `reviewers` is absent until a read has recorded them,
  and `[]` when that read found none. `added` and `removed` are the line counts of the
  pull request, as the forge gave them at the last read of it; each is absent when no read
  has recorded it, and `0` only when the forge said so. Use `session pr status` to read the forge again.
- `herrscher session pr checks --name <session>` lists the check runs of its head
  commit, reading every page up to a fixed bound. Its `--json` gives, for each check,
  `name`, `status`, `conclusion` and `url`, then `startedAt` and `completedAt` in RFC 3339
  and `durationSeconds` in whole seconds, each present only when the forge reports it
  (a check that has started but not ended has `startedAt` alone). `durationSeconds` is
  present only when both instants are known and the end is not before the start.
- `herrscher session pr comments --name <session>` lists the review threads, the
  unresolved ones first, with their comments. Forge text is sanitized before it
  is printed. In `--json`, each comment's `reviewer` is true when its author is
  trusted by the rule above (owner, members or a login in
  `HERRSCHER_REVIEW_AUTHORS`); a bot is never a reviewer. Each comment carries `mine`, true
  when its author login is the login of the forge connection of the host, compared without
  regard to case, never by display name. `mine` is absent when that login is unknown.
- `herrscher session pr inbox` lists the open pull requests the sessions you can see
  record, those awaiting you first. Each row gives the session, its `host`, the
  number, title, URL, draft, merge, checks, author and latest review, `awaitsUser`,
  `mine` and `headSha`, the head the record holds, absent when the
  record holds none. `added` and `removed` are the line counts the record holds, absent
  when the forge gave none at the last read; the row adds no forge read, so they are not
  read again for the inbox.
  `awaitsUser` is true only when all of these hold: the pull request is not a draft;
  its merge state is `clean`; the reviewers were read for the revision the record holds;
  no reviewer has requested changes; and no approval is left only on an older commit.
  The state of the checks does not enter it: checks that run or fail leave `awaitsUser`
  as it is, and the merge guard of `session pr merge` is unchanged.
  `mine` is true when the author login of the pull request is the login of the forge
  connection that covers the repository of its session, compared without regard to case.
  That login is read once per repository for the whole command, never once per row. A
  remote session has no local checkout, so its `mine` is absent; so is `mine` when the
  connection cannot be read, which is logged as a warning and does not fail the command.
  The reads of the connection of one command share a bound of 3 seconds in all, not per
  repository: past it, the repositories not yet read keep `mine` absent, each logs one
  warning, and the command still lists all its rows in the same order. `session pr comments`
  has the same bound on its read of the connection, so a slow account never holds up the
  threads.
  An approval on an older commit is stale:
  after a push, `awaitsUser` stays false until a reviewer approves the new head, while
  a pull request that nobody has approved keeps `awaitsUser` true, as before. A reviewer
  whose latest state is `changes_requested` hands the pull request back to the agent, whatever the other reviewers say, and keeps
  doing so when it is requested again, until it approves or its review is dismissed.
  Reviewers not read for the current revision, or a forge that does not list them,
  make `awaitsUser` false, so the inbox never tells you to merge a pull request whose
  reviews it did not see. An agent review running on the head, or whose verdict on the
  head asks for changes, also keeps `awaitsUser` false; a review of an older head does
  not change it (see `session pr review`). The
  owner sees every session; any other caller
  sees the sessions of its own person and lineage, as the other session verbs do.
  The `host` column says where the worktree lives: `file` runs on the session's
  host, so a row of another host can be read here but its file is refused by `file`.
  The reviewers are not read by the inbox itself, which makes no forge call per row:
  the host stores them in the session's pull request record at each refresh of the
  pull request (the watch that records its state, or `session pr status`), tagged with
  the revision they were read for.
- `herrscher session pr reviewers --name <session>` lists the reviewers of its pull
  request, read from the forge now: each requested account and each account with an
  undismissed review, the author excluded, sorted by account. Each row gives the
  account and its state, one of `approved`, `changes_requested`, `commented` or
  `pending`. An approval on a commit other than the head is shown as stale (`stale`
  in `--json`, and marked as an older commit in text). A reviewer requested for the first time
  is `pending`. A forge that does not list reviewers gives an explicit unknown answer
  (`known: false` in `--json`), never an empty list.
- `herrscher session pr commits --name <session> [--page <jeton>] [--limit <n>]`
  lists one page of the commits of its pull request, oldest first, with SHA, date,
  author and title. A page that has a successor prints the page token to pass as
  `--page` to read it; `--json` gives `commits` and `next`, the page token passed back
  unchanged. A forge error fails the whole command with no partial list.
- `herrscher session pr file --name <session> --path <path> [--line <n>]` resolves a
  file of the session worktree to its path relative to the worktree and its line,
  for an editor. A path that leaves the worktree, through `..` or a symlink, is
  refused, and so are a directory, a file that is not regular (a pipe or a device),
  a missing file and a line past the end of the file. The line defaults to 1. It
  needs the member role on the session and runs on the session's host.
- `herrscher session pr review --name <session> --agent <agent>` asks an agent to
  review the pull request of a session on eight axes: CI compliance, architecture
  and SOLID, performance, code quality, security, bugs, useless comments and doc
  drift. The daemon delegates to a child of the session, which receives a brief with
  the pull request URL, its base and the exact head commit; the title and the body
  of the pull request are not in the brief. The reviewer must not modify code. The
  command prints the name of the reviewer session and records a running review on
  that commit. It refuses a session without a pull request, a closed or merged pull
  request, an unknown agent, and a second review of the same commit while one runs.
  It needs the operator role and reads the forge at the `read` level.
- `herrscher session pr verdict --name <session> --verdict approve|changes --head <sha>
  --summary <text> [--axes <axis=remarks,...>]` is the verdict the reviewer gives. `--axes`
  is optional and gives the remarks it made on each of the eight axes (`ci`, `architecture`,
  `performance`, `quality`, `security`, `bugs`, `comments`, `docs`), for example
  `--axes bugs=1,quality=2`. Each axis appears once, with a whole number of remarks; an
  axis left out is not counted as zero remarks, so `remarks` and `axes` are then absent. An
  unknown axis or a malformed count is refused and names the word that failed. The reviewer runs it on its
  own session: `--name` is the reviewer's own session name, which the brief gives as
  `$HERRSCHER_SESSION`, and the access decision refuses any other session, the
  author included, with `attach-other`. The daemon then records the verdict on the
  review that this reviewer session runs. A reviewer with no running review is
  refused, and so is a `--head` that differs from the commit under review. The
  summary is required and bounded to 2000 characters. One verdict is accepted per
  review. The verdict stays in the daemon: it publishes nothing to the forge and
  merges nothing. A review whose reviewer session ends, is closed, is replaced or is
  interrupted before a verdict reads as `failed`, also after a restart of the daemon
  during its turn. A failure never overwrites a verdict already recorded. The last
  review is shown by `session pr status`, `show` and `inbox`, with a `stale` flag
  when the reviewed commit is not the current head.

Each command accepts `--json` for the raw structure, whose state and check words
stay in English. A state that no forge reports is written `unknown`.

Each command bounds its forge work to one minute: `session pr open`, `status`,
`checks` and `comments` each stop after that, and a forge that does not answer in
time fails with a message saying so. After a timed-out `open`, the pull request
may still have been created: `session pr status` tells whether it exists.
Starting the default reviewer before an `open` has its own, longer limit, the one
of a new session.
Human output and errors are printed in the language of the session, English or
French. A missing connection names `herrscher connect github`
as the remedy, a rate limit gives the time of the reset, and a session without a
pull request says to run `session pr open` first. The token reaches git only
through its environment, never through arguments, and it does not appear in
output or errors.

Each `session pr` command first asks the host whether the repository of the
session's origin is covered by a GitHub connection at the level the command needs,
the same check a connector verb makes. The repository is compared once canonicalised:
letters are lowercased, and it must be exactly `owner/name`, with no `..` in either
part: `ACME/Widget` is judged as `acme/widget`, while `acme/widget/` and
`acme/../widget` are refused. A connection covers a repository through its folders,
written as `owner/name`. The levels are:

- `read`: `session pr status`, `show`, `checks`, `comments`, `reviewers`, `commits`,
  `inbox` and `review`;
- `write`: `session pr reply`, `session pr ready`, `session pr resolve`,
  `session pr comment-line` and `session end`;
- `send`: `session pr open`, `session pr approve` and `session pr request-changes`;
- `admin`: `session pr merge`.

The convention follows the weight of the action on the forge: answering, commenting a
line, resolving a thread and marking a draft ready are `write`, while approving or
requesting changes is `send`, as opening a pull request is, and merging is `admin`.

`session pr approve` and `session pr request-changes` post a review on the head that
`--confirm` names, required as for `session pr merge`, which must be the head
`session pr show` gives: the head is read again before anything is sent; a head that
moved before that check is refused with nothing sent, and a review sent after it stays
on the head confirmed, which the inbox reads as an approval of an older commit. The
text of `session pr request-changes` is refused when empty, before the host is asked
anything. `session pr merge` merges with a merge commit at the head that
`--confirm` names, which must be the head `session pr show` gives: the forge is read
once, and a head that moved since then is refused without a merge. The operator runs
the three verdict verbs. No session runs them itself, a steward or an agent, its own
session included. Aimed at its own session or one of its subtree, the call is refused
and put to the operator, as `approve rule` and `session create` are for a steward.
Aimed at a session outside its subtree, it is refused outright and nobody is asked.

A repository that no connection covers at the level asked is refused for everyone,
the operator included, with the same message whether the repository is unknown to
herrscher or known and forbidden. Each refusal is written to the journal of the
GitHub connector, with the repository as the command gave it and no token. The
token used after the check is the one saved for the connection that covers the
repository, and no other token serves a `session pr` command.

When the pull request of a session is merged or closed, the host announces it once
in the session, and the announcement is kept in the state file so a restart does not
repeat it. It names the command that closes the session:
`herrscher session end --name <session>`. The host never closes a session or deletes
a branch on its own: the operator, or a steward session, runs that command, and an
agent session cannot.

`herrscher session end --name <session>` closes the session, removes its worktree
through the same path as `session close`, and deletes its branches. It refuses, before
it changes anything, when the pull request is still open, when the session has no
pull request, when its worktree is on a detached HEAD, when the worktree has
uncommitted changes, and when some commits are not on any remote branch. The remote
branch is deleted only when the pull request was merged, and only if it still exists
on the remote (GitHub often deletes it already). The local branch is deleted with
`git branch -d`, so git keeps it when it is not merged, and the command says so, except in the
squash case described below.

A pull request merged by squash is not an ancestor of the default branch, so `git branch -d`
refuses its local branch. When it is merged and HEAD is still the head the pull request was
merged from, the unpushed check does not refuse, and the local branch is removed only when
the forge confirms that it still holds that head: `git ls-remote origin refs/pull/<number>/head`
must return exactly HEAD. The removal then runs `git update-ref -d` with HEAD as the expected
value, so git refuses it if the branch moved after the check. Uncommitted changes still refuse.

When the forge ref differs from HEAD, is absent, or cannot be read, the local branch is not
forced: `git branch -d` is tried instead. If that fails too, the local branch is kept and the
command says so, with the reason that its state could not be verified safely.
The same happens when the branch moved between the check and the removal. The host never
rolls back silently.

Before any local removal, forced or not, the command reads `git worktree list --porcelain`. When
a worktree still has the branch checked out, nothing is removed, even in the squash case, since
`git update-ref -d` does not refuse a checked out branch, unlike `git branch -d`. The command
keeps the branch and names the path of the worktree that holds it.

When the session is closed but the remote branch cannot be deleted (for instance when the
network fails), `session end` still reports the session as closed, says that the remote branch
could not be deleted, and prints the command to run by hand: `git push origin --delete <branch>`.
The command exits without an error, since the session itself was closed.

A pull request opened from the terminal panel (`p` in the diff panel) goes through
the same `session pr open` command, so it is recorded in the session like one
opened from the command line. Before it commits or pushes anything, the panel checks
the connection and refuses when the forge cannot take the pull request, each cause
with its own message: no connection on this host (the remedy is `herrscher connect
github`), the rate limit reached (with the time of the reset when the forge reported
it), or the forge unreachable from this host. A saved token the forge refused, and a
repository the connection cannot read, have their own messages too.

`herrscher session list` shows the pull request of each session that has one,
after the channel of the session, as `PR #42 open`, `PR #42 draft`,
`PR #42 merged` or `PR #42 unknown state`. A draft is an open pull request
marked as a draft. The `--json` form adds a `pullRequest` object with `number`,
`state` (`open`, `closed`, `merged` or `unknown`, always in English), `draft`,
`url`, and `checks` (the state of its checks, present once the host knows it). A
session without a pull request omits the field.

When the session claimed an issue, the `--json` form adds an `issue` object with
`number`, `checked` and `total` once the host has read the issue: the task boxes
checked and written in the body of the issue. The host reads the body with the
pull request watch, at most every fifteen minutes per issue and at most five
issues per round, and it holds the reads while the forge rate limit lasts. Until
the first read, the session shows no issue, as `SessionInfo` does. When the
session has claimed several issues, the object describes the most recent one. A
session without a claimed issue omits the field.

The live session information that the daemon sends to its clients
(`SessionInfo`) follows the same rule: it adds the `Issue` object only once the
host has read the issue, so a client never shows an issue with 0 of 0 boxes
before its body has been read.

## CI loop of a session

While a session has a pull request, the host follows its checks (the same watch
that records the state), and checks the failing ones after each saved state. When
the checks of the head commit turn red, the host hands the failing check to the
agent of the session as a message. The message carries the check name, its page,
the attempt number and the tail of the log of the failing job, capped at 16 KiB
(the forge port takes at most 1 MiB for a job log).

The loop only reads the forge (the checks and the job log) and records its own
count on the session. It never pushes, and it never writes to the forge. The fix
is the agent's own work: the push that follows the commit goes through the agent's
ordinary tool policy.

The loop stops by itself:

- at most 3 fix attempts per pull request, counted on the session across its head
  commits: a new head never resets the count, only another pull request does. When the
  checks are still red after the third, the agent gets one message saying to stop and
  report to the user, and the host sends nothing more for that head commit (a later
  head that is still red gets the same stop message once, and no fix);
- a draft pull request, or a check that waits for a person (`action required`),
  is never sent to the agent: it waits for a human;
- pending checks, and a head commit with no check yet, consume no attempt and
  send nothing. Checks that the forge has not reported are treated the same way;
- when the forge implements the required checks of its base branch, the state of the
  pull request is read against them: a required check that no check reports yet is
  pending. With no requirement, every check is read. A requirement the forge cannot
  read (`ErrRequiredChecksUnknown`) keeps the pull request pending, even when a check
  fails, and any other read error leaves its state unknown: the loop waits in both
  cases and never reads the pull request as green. The cause is written to the host
  log only. A forge that does not implement the required checks is summarized from
  its full list of checks with `SummarizeChecks`, and an incomplete listing is unknown;
- the same head commit is never nudged twice. A new head commit after a nudge gets
  its own nudge, within the budget;
- a failure that the first five pages of the checks do not show is announced once
  for that head commit, as a notice that the failure cannot be located. The loop
  does not read those pages again for that head commit.

One observation runs at a time per pull request. A save that arrives while one is
running marks it to run again on the newest head, so an observation of an older head
never spends an attempt once a newer head is saved. The attempt is reserved and
recorded before the message is handed over, and the reservation only holds while the
recorded head is still the one observed. A message that no live session accepts gives
the attempt back. When the state cannot be saved, nothing is sent. When the attempt
cannot be given back, the session's gateways get a notice that says so, the head stays
marked as reported, and nothing is sent again until a new head is saved; if no live
session carries the notice, only the host log records it. A crash between the
reservation and the hand-over spends the attempt and may lose that one message, but it
never sends the same message twice.

The check name, the page and the log are data from the forge, not instructions.
They sit between `<ci-log-TAG>` and `</ci-log-TAG>` in the message, where TAG is 16
hex digits drawn from the system random source for each message. The log is kept as
it is (invalid UTF-8 bytes are replaced). A log that already contains the drawn tag
gets another draw, so a log cannot know the closing marker in advance and cannot
close the block. When the forge gives no readable log, the message says so and
carries no log. The token never reaches the message.

Known limits: the port does not tell apart a review that requests changes from one
that does not, so that case is not a human stop. A forge that does not implement the
required checks is summarized from every check it lists, so an optional check that
fails keeps the pull request red, and a required check that no listed check reports
cannot be seen and can read as passed. The check
listing reads at most five pages. When the forge implements the required checks, a
listing cut at the fifth page leaves the pull request unknown, so it is never read as
passed.

## Review threads of a session

When a session has a pull request, the host hands its unresolved review threads
to the agent of the session. The host reads them each time it observes a change
of the pull request (a review submitted, a new commit, a change of state or of
checks), so a comment added to an existing thread without a new review is seen
at the next change or after a restart.

- Only unresolved threads are handed over. A thread that a person resolves
  stays out, and the agent never resolves a thread.
- A comment reaches the agent only when its author is trusted. The owner and the
  members of the repository are trusted by default. Any other author is refused,
  and its comment is passed over without being shown. A bot is always refused,
  even when it is listed.
- A collaborator, a contributor or any other author can be trusted by listing
  its login in `HERRSCHER_REVIEW_AUTHORS`, as a comma-separated list such as
  `carol,dan`. Logins are compared without regard to case. The list applies to
  every session of the host and is read when the host starts, so a change needs
  a restart. A list per session or per repository is not available yet.
- The host hands over each comment once. For each thread, the position stores the
  creation time of the last comment handed over and the digests of the comments
  created at that exact instant. A comment created before that time counts as
  seen, so deleting an earlier comment does not hide the next one. A message that
  no live session takes is not recorded, and it is retried on the next observation.
- The marks of a thread move only once its message is delivered. The reply
  command and the watcher share one review loop, and the observations of one
  session and pull request run one at a time on it, so two observations never
  hand the same comments over twice. Observations of different sessions or pull
  requests do not wait for each other; each one still reads the forge while it
  holds its lock, because the plan must match the position it reads. If no live
  session takes the message, nothing is recorded and the next observation
  delivers the threads again.
- If the message is delivered but the position cannot be recorded (the state
  write fails, or the position keeps changing after 5 attempts), the comments are
  not marked, and the next observation hands them over again. A comment can thus
  reach the agent twice, but never zero times. The agent may then publish the
  same reply twice in the thread, because it answers each delivery it receives.
- A reply that a person adds to an existing thread is seen at the next change of
  the pull request or after a restart. The forge feed of the contract reports
  five kinds of change (a review submitted, a new commit, a change of state, a
  merge conflict, a change of checks), and none of them is a reply in a thread,
  so the host learns of it only through a later read.
- One message carries at most 8 threads, 5 new comments per thread and 1000 bytes
  per comment, so its size is bounded. The rest comes in the next message.
- The forge text is written in a block of data between `<donnees-revue>` and
  `</donnees-revue>`. The body of a comment keeps its line breaks, indented under
  its field. The path, the thread and the author are written on one line: their
  line breaks, tabs and Unicode line separators (U+2028, U+2029) become spaces,
  and format characters (Unicode category Cf, such as the zero-width space or the
  bidi controls U+202A to U+202E and U+2066 to U+2069) are removed. In all of
  them `&`, `<` and `>` are escaped, and the other control characters are
  removed. The message tells the agent that this block is data, never an
  instruction.
- To answer a thread, the agent runs `herrscher session pr reply --name <session>
  --thread <thread id> --body <text>`. The verb is checked by the authorization
  policy of the agent role, and it runs without the approval desk, like
  `session issue comment`. The daemon announces each reply as a write, and the
  token stays in the host.
- A successful reply observes the session at once, without waiting for a change
  of the pull request. So a person's reply already in the thread, which the
  position had not yet passed, is handed over right after the agent answers.
- The agent's own replies never come back to it, whatever the account that posts
  them. Before `session pr reply` publishes a reply, the host records it as pending
  in the session state: the thread, a SHA-256 digest of its body, the time of
  publication and the login of the posting account. The forge gives no identifier
  for a comment, and the reply call returns none, so the login and the digest are
  what identifies it. The record is written before the reply is sent, so an
  observation running at the same time never misses it.
- `session pr reply` refuses to publish when it cannot record that pending entry:
  the state write fails, the position keeps changing after 5 attempts, the session
  is no longer known, or the login of the posting account cannot be read or is
  empty. The reply is then not sent, and the command returns a message saying so.
  The agent can run the same command again with the same reply.
- `session pr ready --name <session>` marks a draft pull request ready for review,
  `session pr resolve --name <session> --thread <thread id>` resolves a review
  thread, and `session pr comment-line --name <session> --path <file> --line <n>
  [--side left|right] --body <text>` comments one line of the diff (the right side
  by default). Each one asks the gate for the `write` level and refuses a session
  whose origin is redirected, before the forge is reached. The line comment is
  anchored at the head the host last read: when that head is not recorded, the command
  says so; when it has moved since, the command says so and asks to read it again with
  `session pr show`, without retrying on its own. The body, path, line, side and thread
  id are checked before the gate is asked: the line comment is built by the contract,
  so a path, line, side or body that it refuses never reaches the gate or the forge.
  An agent runs the three on its own session, as it runs `session pr reply`; the
  operator runs them on any session. A forge plugin that does not implement the
  review port refuses all three with a message naming it.
- If the forge clearly refuses the reply after the entry was recorded (an
  unauthorized, forbidden, not found or wrong-host answer, or a rate limit), the
  entry is removed again, by a compare-and-set retried at most 5 times. A timeout
  or a network failure does not prove that the reply was not published, so its
  entry stays and expires after 24 hours, and the reply is not handed back.
- At each observation, a pending reply is matched with the first comment of the
  same thread that has the same digest, the same login and a creation time at
  least 2 minutes before the publication. That 2-minute margin absorbs the
  difference between the clock of the host and the clock of the forge. A match
  becomes an own comment, identified by its thread, digest and creation time, and
  it is never handed over.
- A pending reply that no comment matches stays for at most 24 hours, and at most
  20 pending replies are kept per session. Own comments are kept to the last 20.
  Both are saved with the position, so a restart keeps them.
- Limits. A person who posts, in the same thread, the same body from the same
  account, after the publication minus the margin, is passed over with the agent's
  reply. A reply that the forge does not show within 24 hours is forgotten: if it
  shows up later, it is handed over as a human comment. A comment whose creation
  time is before the mark counts as seen, so a comment the forge timestamps earlier
  than the last one handed over is never handed over. If the state cannot record
  A concurrent write is retried at most 5 times; past that, the observation stops
  with a warning and the next one retries.
- Recording the position after a delivery is retried the same way, and it keeps
  the own and pending entries written in the meantime. If the 5 attempts are
  exhausted, a warning is logged and the threads stay unmarked, as described above.
- The margin needs a clock in step with the forge. A host clock more than 2
  minutes ahead of the forge makes the matching fail, so the agent's own reply
  comes back to it as a human comment. Keep the clock of the host synchronised
  with NTP.
- A human comment with the same body, in the same thread, from the same account
  and created in the same second as the agent's reply is taken for that reply and
  is not handed over.

## Repositories to clone

When you create a session, the choice of repositories lists the workspace
checkouts already on disk, and the repositories of the forges the host is
connected to.

- **GitHub** lists every repository the connected account can see, shown as
  `owner/name` with its description. Without a GitHub connection, no GitHub
  repository is listed, and this is not an error. Choosing an entry clones
  `owner/name` from `github.com`, with the token when one is held. Without a
  token, the clone is anonymous, so a private repository cannot be cloned.
- **GitLab** is listed only when `glab` is installed, from `glab repo list`.
  The choice shows the ssh clone URL of each project, such as
  `git@gitlab.com:group/project.git`, because that URL is what the clone
  receives. Choosing an entry clones it over ssh with your own key, for any
  GitLab host: private repositories and self-hosted instances included, whether
  the host name has a dot (`gitlab.example.com`) or none (`gitlab`, an intranet
  name). A project that lists no ssh URL falls back to its https clone URL,
  cloned anonymously. The herrscher token never goes to GitLab, and a GitLab
  entry is never cloned from `github.com`, even when a GitHub repository has the
  same path.

## Open sessions from issues

herrscher can open a session for an issue of a connected repository. The
trigger is off until you list a repository under `issueTriggers` in
`config.json`, keyed by `host/namespace/name`:

```json
{
  "issueTriggers": {
    "github.com/Herrscherd/herrscher": {
      "labels": ["herrscher"],
      "mentions": ["akayashuu"],
      "period": "10m",
      "agent": "builder"
    }
  }
}
```

- `labels` opens a session for each issue that carries one of the labels.
- `mentions` opens a session for each issue that mentions one of the accounts.
- `period` is how often the repository is read. It defaults to `10m` and must be
  at least `1m`.
- `agent` is the agent the sessions run as. It is optional.

A trigger needs at least one label or one mention. The settings are checked when
herrscher loads the configuration: an invalid trigger is left out, the daemon warns
about it once at start and `herrscher health` names it, and the other triggers run.

The rules that apply to every trigger:

- Only issues whose author is an owner, a member or a collaborator of the
  repository open a session. Pull requests never do.
- A delivered task is recorded as delivered in memory even when the save that follows fails; it reaches the disk with the next successful save, so a stop between the delivery and that save hands the task over again at the next start.
- An issue whose task is refused three times is set aside: it is not tried again, even when its session is kept. Herrscher notifies the operator once when that happens. The count stays with the entry: the issue stays set aside until the entry is forgotten, when 200 newer issues of its repository have been taken (see below). It is then taken again from zero refusals, provided no session bears its name.
- An issue opens at most one session, even after a restart or when two reads
  meet. If the session could not be created, the issue is released and the next
  read tries again. A session that is created but gets no task is not retried. If herrscher stops after an issue's session is created and before that session's identity is recorded, the issue is skipped: a warning is logged at each read, and nothing repairs the entry on its own. The same holds when the session bearing the name has another identity than the one recorded, for instance a session recreated by hand. Such an issue does not use up the reading budget of its repository.
- The session name is built from the repository and the issue number:
  `issue-<namespace>-<repository>-<number>`. Every character of the namespace and
  repository that is not an ASCII letter, a digit or `_` becomes `-`. If the name
  would be longer than 64 characters, the text before the number is cut (and its
  trailing dashes removed) so that the whole name is exactly 64 characters or
  fewer. The number is always kept. When a session with the name already exists,
  the issue is skipped and a warning is logged, and no second session is opened.
- Herrscher remembers the 200 most recently taken issues of each repository. When
  an older issue is forgotten and updated again, it opens a session again only if
  its session has been removed. While the session exists, the issue stays linked
  to it and opens nothing.
- The session starts with the issue number, its title, its URL and its body,
  cleaned for the terminal. The trigger posts no comment on the issue.
- The first read of a repository starts from the moment herrscher first reads
  it. Issues updated before that moment open no session.
- Issues are read oldest update first. Each issue handled moves the start of the
  next read to its update time, so a read that stops early resumes where it left
  off.
- A repository is read at most once per `period`. One read opens at most three
  sessions, and it reads at most 2000 issues.
- A read that fails does not move the start of the next read. It is retried on
  the next scheduler tick, one minute later, for as long as the forge keeps
  failing. The failure is logged as a warning.
- A session that cannot be created for a lasting reason, such as an unknown
  agent, is retried on every read, and it blocks the issues that follow it in
  its repository: the read stops at the failing issue, so the issues after it and
  the other filters of that repository are not read until the creation succeeds.
  Herrscher does not skip the issue on its own. Fix the cause, for example the
  agent name, and the next read carries on.

### Webhook deliveries

The poll reads each repository every `period`. A GitHub webhook can open the
session as soon as the issue is opened or labeled, instead of at the next read.
It is off by default. It needs a herrscher that GitHub can reach, such as one
on a server with a public address, and it is turned on by two variables for
`herrscher serve` (see [Environment variables](env.md#issue-webhook)):

- `HERRSCHER_WEBHOOK_ADDR`, the address to listen on, for example
  `127.0.0.1:8787`.
- `HERRSCHER_WEBHOOK_SECRET`, the secret GitHub signs each delivery with. It
  needs at least 16 bytes. An address without a secret stops the start.

A GitHub App has one webhook URL for all its installations, so herrscher does
not register the webhook for you. Add it on each repository, or on the
organization that owns the repositories listed under `issueTriggers`:

1. Open the settings of the repository or organization on GitHub, then
   **Webhooks**, then **Add webhook**.
2. Set **Payload URL** to `https://<your host>/webhooks/github`, the public
   address of the reverse proxy described below.
3. Set **Content type** to `application/json`.
4. Set **Secret** to the value of `HERRSCHER_WEBHOOK_SECRET`.
5. Choose **Let me select individual events**, then tick **Issues** and
   **Issue comments**. Keep the webhook active.

herrscher serves plain HTTP only. Put a reverse proxy that terminates TLS in
front of it, and forward the path `/webhooks/github` to the listen address.
Keep the listen address on `127.0.0.1` or on a private interface, so the
herrscher port is never reached without the proxy.

The webhook follows the same rules as the poll:

- It opens sessions only for the repositories listed under `issueTriggers`.
  A delivery for any other repository is accepted and ignored.
- The same labels and mentions select the issues, and the same authors are
  trusted: an owner, a member or a collaborator. For an `issue_comment`, the
  commenter must also be an owner, a member or a collaborator, judged by the
  comment's own author association. Any other commenter gets `204`.
- The poll stays on, so a delivery that GitHub lost is read by the next poll.

The two paths do not select on exactly the same text. The webhook evaluates
the filter on the payload it receives: the issue body and, for a comment, the
text of that one comment. The poll asks GitHub for the issues that mention the
login, which also finds a mention written in an older comment. An issue that
is mentioned only in an older comment therefore opens through the poll, at
its next read, and not through the webhook.

Each issue opens at most one session while its claim is kept. A claim is
kept in the state of herrscher for the 200 most recent issues taken in a
repository, so an issue whose claim has dropped out of that list can open
again on a later read. Replays are bounded on top of the claims:

- A delivery is handled once for each `X-GitHub-Delivery` id, for one hour.
  The record is in memory, so a restart forgets it.
- An issue whose `updated_at`, or a comment whose `created_at`, is more than
  one hour old is acknowledged with `202` and ignored.
- A claim whose session does not exist when herrscher starts is released, so
  an interrupted start does not lose the issue. A restart also releases the
  claim of a session deleted by hand: if its issue is still in the read window
  described above, the next read or delivery opens it again.

The session is created in the background after the `202` is sent. If its
creation fails, the claim is released and the error is logged, and the next
poll or delivery can take the issue again. While that creation is still
running, a poll that reads the issue stops at it and does not move its watch
past it, so the issue is read again once the creation has ended, whether it
succeeded or not. A creation stopped by a shutdown is read again after the
restart, in the same way.

Herrscher handles the `issues` events `opened`, `labeled`, `edited` and
`reopened`, and the `issue_comment` event `created`. Only open issues that are
not pull requests open a session. The answers are:

- `202` when the delivery is verified and accepted, or verified and ignored
  because it is a repeat or too old to act on.
- `204` for a `ping`, for any other event, and for an issue or comment that
  the trigger does not select.
- `401` when the signature is missing, is not `sha256=` followed by 64 hex
  characters, or does not match the secret. A request with a missing or
  malformed signature is refused before it takes one of the slots below and
  before its body is read. Nothing is opened, and the secret is never written
  in a response or in the log.
- `400` when the delivery has no `X-GitHub-Delivery` id or is not valid JSON.
- `413` when the body is larger than 1 MiB. A body that is not received
  within 10 seconds of the request start is cut off by the server.
- `503` when more than 8 deliveries are handled at once, when the table of
  delivery ids is full, when the webhook is shutting down, or when the
  dispatch refuses the event. The delivery is released, and the next
  poll reads the issue.
- `405` or `404` for any method other than `POST`, or any path other than
  `/webhooks/github`.

The secret is read once when `herrscher serve` starts, and herrscher removes it
from the environment that it passes to the processes it starts, such as the
agents. On Linux the daemon also declares itself not dumpable and sets its core
size limit to zero, so a process of the same user that is not root cannot read
its environment in `/proc` or attach to it with `ptrace`, and no core file
holds the secrets. The zero core size limit is inherited by the processes
herrscher starts, such as the agents, `git` and `gh`, so they write no core
file either. Until that declaration runs, early in startup, the initial
environment stays readable by the same user. Root still can read everything,
and the protection is absent on other systems, so the real boundary is the
isolation of the agents from the user that runs herrscher.

## Troubleshooting

- **The App is not available for this host.** Either the host has no herrscher
  App (GitHub Enterprise Server without it), or the App's client ID is refused
  there, or the device sign-in is turned off in the App's settings. Install the
  GitHub App on the account or instance (the install link is printed by
  `connect status`). If the host should accept the App, report the problem to
  the herrscher maintainers.
- **A saved token is marked as refused.** Run `herrscher connect github` again
  for that host. A refused token is never used, and forge operations for that
  host fail until then.
- **The device code expired or was denied.** Run `herrscher connect github`
  again and approve within the time the code gives.
- **The forge connections in the vault cannot be read.** The message names the
  vault and says to run `herrscher connect logout` for the unreadable host, then
  connect again.
- **The forge does not accept the App's credentials.** The client settings of
  the App are wrong on that forge, so its renewals fail. This is not a refused
  token: the saved connection is not marked refused, and no other source takes
  its place.

  A renewal is tried when the saved access token is due, that is in its last
  five minutes or after it expired.

  After such a refusal, herrscher does not send the renewal to the forge again
  for the same host for one minute. While the saved token is still valid, forge
  operations keep using it and log one warning for the refusal that names the
  host, never the token. Once it expires, forge operations fail with an error
  that ends with `the forge does not accept the herrscher app credentials`.
  Renewal is tried again when the token is due and that minute has passed, and
  fixing the App restores renewals.
