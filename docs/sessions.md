# What a session gives you

## Durable sessions

Each session is a channel, an agent and an isolated git worktree, supervised and
restarted automatically. The conversation resumes from the backend's own resume
token, so a restart is not a new conversation. If the backend refuses that token
before it answers, the same turn runs on a fresh backend session instead of
failing: the conversation goes on, without the backend's earlier history.

A session can be created explicitly or adopt an existing one with `--channel_id`.
On Discord it opens the first time its owner pings the bot in a channel, and on
Telegram with the first message of a private chat, a group or a forum topic. A
new session lands in the daemon's home unless `--under` names another category
or forum, so work opened from one server does not surface in another.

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

Checkpoints (see [rewinding](terminal-ui.md#rewinding)) are git refs
`refs/herrscher/checkpoints/<incarnation>/<n>`, with the undo point at
`refs/herrscher/undo/<incarnation>`. The incarnation is the random identity the
state gives each session object: a rename keeps it, while closing a session and
creating another under the same name gives the new one a new incarnation. So a
renamed session lists and rewinds the checkpoints it took under its earlier
name, and a session that takes a name freed by a rename or a close sees none of
the checkpoints of the session that had it. The session id (`s_<name>`) is not
used: it is handed out again to a new session once the old one is closed. The
refs live in the repository of the worktree and are shared by all its
worktrees. Closing a session leaves its refs where they are, under an
incarnation no other session gets. Only local sessions take checkpoints: a
session on another [host](remote.md), or in a scratch directory, has none.


## The state file and its migration

`state.json` carries a `format` number. This build writes format 1. A file
without the field is format 0, written by a build from before the field existed.

`herrscher serve` migrates a format 0 file once, at boot, before it supervises
any session. It holds the state lock while it does, so no other daemon and no
session of this state runs during the migration. Before it moves anything, it
writes a copy of the old file, byte for byte as it was read, next to it as
`state.json.before-format-1.bak` (mode 0600, written to a temporary file and then
renamed). A copy left by an earlier migration is never overwritten: the next one
is `state.json.before-format-1.2.bak`, then `.3.bak`, and the start of the
migration names the exact file. If that copy cannot be written, the migration
refuses before it touches a worktree or a branch. A migration started again
after a stop reuses the copy the state names (`migration_backup`); if that copy
was deleted in between, it refuses instead of writing the file it now holds,
which already carries the chosen id, as the old one: put the copy back, or
remove `migration_backup` to carry on without one. Right after the copy, and
before any ref, folder or branch moves, it writes the instance id it chose and
the incarnation of each session into the old file, which keeps format 0: a
migration stopped after that point starts again with the same id and the same
keys, so it finds what it already moved. Then it moves what it has to, and
writes the new file atomically. Each change is announced on the output of
`serve` and in the daemon log, in the operator language:

- **Instance id.** A state without an instance id gets one. It comes from
  `serve -instance`, else `HERRSCHER_INSTANCE_ID`, else `"instance"` in
  `config.json`, else the owner id (`HERRSCHER_OWNER_ID`, else `"owner"` in
  `config.json`), else it is generated
  once (`h` and eight random characters) and written into the state, before
  anything moves. An id already stored must be a valid id (lowercase letters,
  digits and dashes, at most 16 characters, no leading dash): a state edited
  by hand to hold `../x` is refused, since paths built from it would leave
  `.herrscher-sessions`. Only `herrscher serve` generates an id (and
  `herrscher "<task>"` with no daemon, which holds the state lock and stands in
  for it): an operator command takes the stored id, or the configured one,
  which it writes with the first change it saves, so sessions it creates are
  never left under an id the state does not record. It never generates an id:
  with neither a stored nor a configured id, commands that only read (`models
  list`, `session list`, ...) still run and write nothing, and session
  commands that write refuse (other writes, such as `role`, `host`, `approve`
  or `schedule`, run and save a state that still records no id), so a command
  run before the first `serve` cannot freeze a generated id that `serve` with
  an owner would then refuse. When `HERRSCHER_COMMAND_SOCKET` names a daemon,
  as it does inside an agent, a session write goes to that daemon first and
  is refused only if no daemon answers. A `serve` that
  finds sessions in a state with no id refuses to pick one unless an instance
  setting (`-instance`, `HERRSCHER_INSTANCE_ID` or `"instance"` in
  `config.json`) names it; an owner id is not enough. `serve` reads `HERRSCHER_INSTANCE_ID`
  after loading its `--env-file`, so an id set in the service env file is the
  one the migration writes. Once written, the id never changes: a different
  `HERRSCHER_INSTANCE_ID`, or an owner filled in later whose derived id
  differs, refuses the start; the refusal names the stored id to ask for and
  the setting that asked for the other one. `serve` reads `HERRSCHER_STATE_DIR`
  from its `--env-file` too, so the state and `config.json` it uses are the
  ones of that folder, unless `-state` or `-config` names others. Operator
  commands and `herrscher "<task>"` load no `--env-file`: they read only
  `HERRSCHER_ENV_FILE` or `./.env`, so a shell that does not see the same
  `HERRSCHER_STATE_DIR` reads `~/.config/herrscher/state.json` instead, and
  `herrscher "<task>"` can then start a second daemon with a generated id
  against the same gateway home. Export the same `HERRSCHER_STATE_DIR` in that
  shell, or point `HERRSCHER_ENV_FILE` at the service env file. A `serve`
  refused because another daemon holds the instance lock writes no id. A daemon
  never runs without an id any more: the id-less layout, its bare branch names
  and its bare socket names are gone.
- **Sessions of the id-less layout.** A session whose worktree is
  `<repo>/.herrscher-sessions/<folder>` moves to
  `<repo>/.herrscher-sessions/<id>/<name>` with `git worktree move`, and its
  branch `session/<folder>` is renamed `session/<id>/<name>`. `<folder>` is the
  name the session had when its worktree was made, so a session renamed since
  then lands under its current name. A scratch directory
  `.herrscher-scratch/<folder>` moves to `.herrscher-scratch/<id>/<name>`. The
  session's stored worktree and directory follow. Uncommitted work moves with the
  directory, since the move is a rename. Only what actually moved is announced: a
  directory already at its new place, or found nowhere, is not. Sockets are not
  moved: their paths are derived from the id each time the daemon starts, so the
  new ones are simply used, and the bridges the daemon starts after the
  migration dial them.
- **Conversations.** A moved session that holds a resume token is announced as
  starting a new conversation on its next turn. A backend that files its
  conversations by working directory (Claude Code keeps them under
  `~/.claude/projects/<encoded folder>/`) does not find the old one from the new
  folder, refuses the token, and starts afresh, as it does for any resume token
  it refuses (see above). The old conversation file stays where it was.
- **Gateway binding.** Only `serve` binds sessions. A session with a channel
  and no gateway binding is bound to the channel gateways this daemon builds
  (every built gateway but the terminal), which is the binding it was already
  using implicitly. The binding is the one this `serve` can build: a gateway
  whose settings this process does not see (its token is not in the env file
  `serve` loads) is unconfigured, so it is not waited for and the session is
  bound without it. Each bound session is announced with the gateways it got
  and the command that changes them, `herrscher session gateways <name>
  <kind>...` (see
  [Changing a session's gateways](#changing-a-sessions-gateways)).
  When no channel gateway is built at all (a terminal-only install, or every
  channel gateway unconfigured), such a session is kept dormant instead of
  refused: it is written in format 1 with an empty binding, which means served
  by no gateway, never every gateway, and marked dormant. The daemon does not
  start a dormant session at all: no bridge, no agent, no scheduled or
  triggered turn and no loop runs for it (a schedule that fires for it is not
  taken), and the daemon logs one line naming it. It stays in `session list`
  and can be closed. Binding it with `session gateways` clears the mark, and
  the daemon starts it as soon as that command is applied. The migration
  announces each dormant session with the exact command that binds it, naming
  every channel gateway this build registers (`herrscher session gateways
  triage forum chat`, to trim to the gateways that serve its channel), and ends
  with one line listing every session it kept dormant. A build that registers no channel
  gateway at all names the command as `herrscher session gateways <name>
  <kind>...`.
- **Checkpoint refs.** The checkpoints and the undo point a local session
  filed under its current name (`refs/herrscher/checkpoints/<name>/`,
  `refs/herrscher/undo/<name>`) move under its incarnation, in one git
  transaction per session (`git update-ref --stdin`), before any worktree
  moves. A ref already at its new place with the same commit counts as moved,
  so a migration stopped after the move finishes it, and a second run moves
  nothing, and the announce says how many checkpoints moved, whether the undo
  point moved, and how many refs were already in place and only lost their old
  name. When a checkpoint index under the session name is already taken under
  the incarnation by another commit (an older build ran on the migrated state
  and filed new checkpoints under the name again, see
  [Rollback](#rollback)), every checkpoint still to move is filed after the
  last index the incarnation holds, in its order, so none is lost, and an undo
  point under the name replaces the one of the incarnation, as a later rewind
  would; the announce gives the count and the first new index. Refs a session
  filed under a name it had before a rename are left where they are, as are
  those of closed sessions. Format 0 filed checkpoints by name only, so the
  promise above that a session taking a freed name sees none of the
  checkpoints of the session that had it starts with the migration: every
  ref under the name at that point, the earlier holder's included, goes to the
  session that holds the name when the migration runs.
  Checkpoint refs belong to the repository, not to the worktree folder, so the
  refs of a session whose folder is gone move too, read from the repository the
  folder sat in (the folder above `.herrscher-sessions`), the same way and
  with the same refusals. A gone folder outside that layout names no
  repository, so its refs, if any, stay under the session name.
  Format 0 filed these refs by session name only, with no instance id, so two
  instances on the same repository that each have a session `alpha` share
  `refs/herrscher/checkpoints/alpha/` and `refs/herrscher/undo/alpha`. Nothing
  in the refs says which instance made which checkpoint, so the first instance
  to migrate files all of them under its own `alpha`, including when its
  `alpha` is gone and the other instance's `alpha` is still running. The other
  instance then finds none left under the name. Migrate such instances in the
  order whose sessions should keep the checkpoints, or copy the refs aside
  (`git for-each-ref refs/herrscher/`) before the first `serve`.
- **Folders in no git repository.** A local session whose folder belongs to no
  git repository (git finds no repository in the folder or any parent, and no
  `.git` entry sits on its path), or whose folder is gone with no repository
  left to read, holds no checkpoint ref and has no worktree git could move: the
  migration leaves it where it is, its stored worktree unchanged, and announces
  nothing for it. Closing such a session is refused while its folder exists,
  since it may hold work and lies outside the instance root: move or delete the
  folder yourself, then close the session with `force:true`.
- **Old `repo` field.** It becomes the workspace when neither the state nor
  `config.json` sets one, and is dropped otherwise, since a workspace already
  applied in its place.

The migration only touches local files and local git refs. It sends no message,
to a channel or to anyone, and renames no channel: an existing session is
addressed by its channel id, so its title, given at creation, stays as it is.
New sessions get the `<id>__<name>` title.

It refuses, writes nothing, and says what to do instead of guessing, when:

- another daemon on this machine holds the instance id: the migration takes
  the instance lock as soon as it has chosen the id, before the copy and
  before anything moves, and `serve` keeps it afterwards. Give this daemon its
  own id with `HERRSCHER_INSTANCE_ID`, or, when the state already records the
  id (a resumed migration), stop the other daemon or give it another id;
- a repository already holds, under `.herrscher-sessions/<id>/`, a worktree
  git lists, or a `session/<id>/` branch, that belongs to no session of this
  state: another daemon ran with this id there, and moving the sessions in
  would mix them with its own. Give this daemon its own id with
  `HERRSCHER_INSTANCE_ID`, or, when the state already records the id, remove
  or rename those worktrees and branches. Every refusal of a migration whose
  state already records its id gives a remedy that keeps that id, since
  another one would be refused;
- the target directory of a move already exists, or the target branch already
  exists;
- the parent of the target, `.herrscher-sessions/<id>` (or
  `.herrscher-scratch/<id>`), already exists as something else than a plain
  folder of sessions: a file or link, a folder with a `.git` entry, or a
  worktree git lists. Moving sessions inside such a worktree would put their
  work where removing that worktree deletes it. Move the folder out of the way,
  or choose another id with `HERRSCHER_INSTANCE_ID`;
- the worktree to move belongs to another repository than the one it sits in,
  as the worktrees of a repository copied with `cp -a` still point at the
  original. The refusal names both repositories and prints two `printf`
  commands that link this one folder to the entry the repository it sits in
  keeps for it: its `.git` file gets `gitdir: <repo>/.git/worktrees/<id>`, and
  the `gitdir` file of that entry gets `<folder>/.git`. The other worktrees of
  both repositories are left as they are, which `git worktree repair` would
  not do: it rewrites the links of every worktree of the repository. When the
  repository it sits in keeps no such entry, or keeps one that a live
  worktree of its own uses (its `gitdir` names an existing folder that is
  neither this one nor inside the original repository), the refusal says to
  move the folder out of that repository;
- a resumed migration finds the worktree at its new place, moved without git,
  and its `.git` link no longer reaches the repository (a relative link under
  `worktree.useRelativePaths`). The refusal carries git's error and, when the
  entry the link names still exists and no other worktree uses it, the same
  two `printf` commands that link the folder to that entry;
- a resumed migration finds the worktree at its new place but checked out on
  a branch that no longer exists, as a branch rename stopped halfway leaves
  it. The refusal prints `git -C <folder> symbolic-ref HEAD
  refs/heads/<renamed branch>`; run it if that branch holds the work of the
  session, then start `serve` again. When the renamed branch is gone too, no
  branch is known to hold the work, and the refusal prints no command: point
  the worktree at the branch that holds it, or move the folder out. A worktree
  found at its new place on any other branch is refused as a worktree on
  another branch;
- a branch `session/<id>` exists (an older session named like the instance id
  left it behind), or a branch below `session/<id>/<name>/`: git cannot create
  `session/<id>/<name>` while it does, since one branch name cannot also be a
  folder of branch names. The refusal names it and prints
  `git -C <repo> branch -m <branch> kept/<branch>`; run it, or choose another
  id with `HERRSCHER_INSTANCE_ID`, then start `serve` again. The check runs
  with the others, before the copy and before the id is written, so another id
  is still free to choose;
- the branch to rename tracks a remote branch, since renaming it would cut it off
  from its pull request (merge or close the pull request, run
  `git -C <repo> branch --unset-upstream session/<name>`, then start `serve`
  again);
- the branch to rename was pushed without tracking, so a remote-tracking ref
  `<remote>/session/<name>` exists, or the session records a pull request and
  `origin` still holds the branch: the pull request would stop receiving pushes.
  Once it is merged or closed, delete the branch on the remote (`git -C <repo>
  push <remote> --delete session/<name>`, or `git -C <repo> branch -dr
  <remote>/session/<name>` when it is already gone there) and start `serve`
  again;
- the session records a pull request and `origin` cannot be asked whether it
  still holds the branch, including when the forge token of the connection
  cannot be refreshed. Only `origin`, the remote pull requests push to, is
  asked, with that token. Git runs with its terminal prompt and askpass program
  turned off, and ssh in batch mode with a ten second connect timeout, unless
  `GIT_SSH_COMMAND`, `GIT_SSH` or `core.sshCommand` already choose the ssh
  command, which then decides whether it prompts. Getting the token and asking
  `origin` share one limit of a minute. The refusal names the session and
  prints the commands that move it by hand (`mkdir -p`, `git worktree move`,
  `git branch -m`), which need no network: run them once the pull request is
  merged or closed, or start `serve` again once `origin` answers;
- the worktree is checked out on another branch than `session/<name>`;
- a session, or the folder of its worktree, is named like the instance id: the
  instance layout would nest every other session inside it (set
  `HERRSCHER_INSTANCE_ID` to another id);
- a session has a channel and no binding, and the migration runs from
  `herrscher "<task>"` (the window or `--print`) rather than `serve`. That
  command loads no `--env-file`, so it may not see the settings of every
  gateway the daemon serves, and binding the session to what it can build
  would leave the others out. The refusal says to run `herrscher serve` once
  with the env file that holds the gateway settings (for example `herrscher
  serve --env-file <service env file>`), and lists the gateways that did not
  build in this process with their reasons. A state with no session to bind is
  migrated by `herrscher "<task>"` as before;
- a session has a channel and no binding, and a configured channel gateway did
  not build in `serve`, still down once its startup retries are over. The
  migration binds such a session to every configured channel gateway, so
  binding it while one is down would leave that gateway out: start again once
  it is reachable, or fix its settings (a revoked token, a rejected setting),
  or remove those settings if you no longer use that gateway. A gateway nobody
  configured is not waited for, and a state with no session to bind is
  migrated whatever gateway is down;
- git cannot read the checkpoint refs of a session's folder for another reason
  than the folder being in no repository: a worktree whose repository moved, a
  folder git calls of dubious ownership, a folder it may not read. The refusal
  names the session, the folder and git's error; make
  `git -C <folder> for-each-ref refs/herrscher/` work (fix the rights, add the
  folder to `safe.directory`, or point the `.git` file of the folder and the
  `gitdir` file of its entry under `<repo>/.git/worktrees` at each other),
  and start `serve` again.
- git finds no repository for a session's folder, yet a `.git` entry sits on
  its path: a home under dotfiles kept in `~/.git` with `GIT_CEILING_DIRECTORIES`
  set to `~`, a filesystem boundary git does not cross, or an empty or broken
  `.git`. The folder is the session's own, or, for a gone worktree of the
  id-less layout, the repository folder above `.herrscher-sessions`; both
  checks give the same refusal, which names the session, the folder and that
  entry. Start `serve` once without `GIT_CEILING_DIRECTORIES` (or with
  `GIT_DISCOVERY_ACROSS_FILESYSTEM=1` for a filesystem boundary): the migration
  then reads that repository and moves only what it files under the session's
  name, the refs under `refs/herrscher/` and its `session/` branch, never
  another branch or a tag. Set the variable back right after that start: while
  it is lifted, every checkpoint of a session in that repository runs
  `git add -A` over the repository's whole working tree: with dotfiles in
  `~/.git`, a checkpoint of a session in `~/notes` copies the whole home
  folder, untracked files such as ssh keys included, into `~/.git`. Repair or
  remove a `.git` that is empty or broken, or move the folder out of the path
  of a repository it does not belong to, then start `serve` again.
- two sessions of the same host record the same folder, of either layout,
  which an older build left behind when a session was renamed and a new
  session took the old name (folders compare as the same file on disk when
  both exist, and without case on macOS and Windows). One folder cannot move
  to two places. Neither session can be closed before the migration (commands
  refuse a format 0 file), and closing one would remove the folder the other
  still works in, so the refusal names both sessions, the folder each one
  records, and the state file: with herrscher stopped, copy the file aside,
  delete the entry of the session that should not keep the folder, and start
  `serve` again. The folder, its branch and its work stay with the session
  kept, and the channel of the other is left as it is;
- the worktree to move is locked (`git worktree lock`): git refuses to move it,
  and to drop the entry of a gone worktree whose branch is still to rename.
  The refusal prints `git -C <repo> worktree unlock <folder>`; run it if no
  other tool still needs the lock, then start `serve` again;
- the worktree to move holds submodules: `git worktree move` refuses such a
  worktree. The refusal prints the commands that move it by hand and that the
  next `serve` then finds in place: `mkdir -p`, `mv`,
  the two `printf` commands that link the new folder to its entry in the
  repository and leave every other worktree alone, `git -C <repo> branch -m`, and
  `git -C <new folder> submodule absorbgitdirs`, which points the `.git` file
  and `core.worktree` of each submodule, nested ones included, back at its git
  folder after the move. Nothing is deinitialized: files the submodules ignore
  (a `.env`, a build folder) stay, and the submodule settings of the
  repository, which every worktree shares, are left as they are.

A session that runs on another [host](remote.md) is not refused: the migration
cannot reach that machine, so it points the state at the new place and prints,
for that session, the commands to run on the host (`mkdir -p`, `git worktree
move`, `git branch -m`, or a plain `mv` for a scratch directory). Until they are
run, the session fails to start on the host and the daemon keeps retrying.

A move that fails halfway is put back, and the next start picks the migration up
where it stopped: a directory or branch already at its new place counts as done.
A worktree already at its new place that `git worktree list` does not show
there (the move stopped after the folder moved) gets the one link git keeps for
it, the `gitdir` file of its entry under `.git/worktrees`, pointed at the new
folder, in the same absolute or relative form as before. No other worktree of
the repository is touched, so `git worktree repair` is never run: it rewrites
the links of every worktree of the repository. When the folder of a session is
gone but its branch is still to rename, `git -C <repo> worktree remove <old
folder>` drops the entry of that one gone worktree first, so it does not keep
holding the renamed branch. It runs without `--force`, so a folder that came
back between the plan and the removal (a drive mounted again) is refused if it
holds untracked or modified work, never deleted. `git worktree prune` is never run either: it would
also drop the entry of every other worktree whose folder is missing, such as a
worktree on a drive that is not mounted. A session whose recorded folder changes is announced as
starting a new conversation, including when an earlier, stopped run already
moved the folder.
Run twice, the migration changes nothing the second time. A migration that stops
once it has moved something says so: the refusal gives the cause, lists every
ref move, folder move and branch rename already done and kept, names the copy of
the old file, and says that the next `serve`, once the cause is fixed, carries
on from there.

A file of a newer format than the build is refused at load, by `serve` and by
every command, with the file and both formats named. Commands run outside the
daemon refuse a format 0 file and ask to restart the daemon, since only the
daemon has the gateways and the lock the migration needs. `herrscher "<task>"`
with no daemon running (both the window and `--print`) takes the state lock
itself, so it migrates the file first, except a file holding a session that
needs a gateway binding: only `serve` binds, so that file is refused before
anything is written and left to `serve` (see above). Before touching the state
it runs every check `serve` runs before the state: the scheduler clock and
tick, the runtime directory, the issue webhook settings, the config file, the
context delta, the compaction stages, the key sources, the issue triggers and
the tailnet address. A setting `serve` would refuse leaves the old file
untouched. When this path writes an id, it guards it against a running daemon
of that id. A migration takes the instance lock and so needs the runtime
directory. A fresh state takes the instance lock when the runtime directory is
usable. Two failures are tolerated: a runtime directory of this account that is
open to its group or others, or missing and impossible to create, and a lock
file that cannot be opened for lack of permission or because the file system is
read only (a 0500 directory, a read-only mount). In those cases it checks the
command and event sockets of that id instead: a socket that is absent or
refuses the connection means no daemon, and the id is written; a socket that
answers refuses, and so does a socket that cannot be checked (a 0000 socket,
too many open files, a dial that times out). That refusal names the runtime
directory problem and says to pick another id with `HERRSCHER_INSTANCE_ID`.
Every other failure refuses without checking the sockets and writes nothing: a
runtime directory that is a symbolic link, belongs to another account or is not
a directory (with the text that names it and says how to fix it), and a lock
file that is a symbolic link, belongs to another account, or fails for any
other reason. A lock held by another daemon always refuses, also when the
runtime directory is open to its group or others and the lock file already
there is held. With an id already stored it writes nothing, takes no instance
lock, and runs even when the runtime directory cannot be used. No command, and
no load of the file, ever writes a format 0 file back: only the migration does,
so a command run while `serve` migrates cannot overwrite what the migration
wrote. A client that only reads the file (`health`, `usage`, the proxy paths,
an operator verb that only reads) never writes it either, not even to give a
session the incarnation it lacks. That backfill is saved by whatever writes the
state under its lock: `serve`, a prompt run while no daemon holds the state
lock, and an operator verb that writes, which saves it along with its own
change. Such a client also finds the stored instance id in a state directory it
cannot write to. That is also what an upgrade with the old daemon still running
looks like: the new client finds no daemon on the socket of the new instance
id, falls back to running the command itself, and meets the old file.
`herrscher serve` cannot start while the old daemon holds the lock, so stop the
old daemon first, then run `herrscher serve`.

Closing a session whose folder is also the recorded folder of another session
of the same host is refused, forced or not, since removing it would delete the
folder the other one works in. The refusal names both sessions, the folder
each one records, and the state file: with herrscher stopped, copy the file
aside, delete the entry of the session that should not keep the folder, and
start `serve` again.

### Changing a session's gateways

`herrscher session gateways <name> <kind>...` replaces the channel gateways a
session is served on, for example `herrscher session gateways triage forum
chat`. Kinds may also be given comma separated. Every kind must be a channel
gateway this build knows, configured or not; `terminal` is refused, and so is a
terminal-only session, which has no channel to bind. A session that is also
served on the terminal keeps it: the command replaces only the channel
gateways. The binding is a set, so naming the kinds it already has, in any
order, answers that the session is already bound and changes nothing.

With a daemon running the command is forwarded to it like the other session
writes, and a running session restarts on its new gateways, which interrupts a
turn in progress; the reply says so. A kind this build registers but the
running daemon did not build (its settings are missing or wrong) is accepted,
and the reply warns that the session is not reachable there until that gateway
builds.

With no daemon the command takes the state lock and writes the state file
itself. It does not migrate an old state: on a format 0 state it refuses and
points to `herrscher serve --env-file <file>`, since only `serve`, with the env
file that holds the gateway settings, binds sessions. While another process
holds the lock (a daemon starting or migrating, or another `herrscher`
command) and no daemon answers, it is refused with a message to retry in a
moment. Use it to bind a session the migration kept dormant, or to add a
gateway the migration could not see.

### Rollback

Going back to a build older than the migration is not supported, and the copy
of the old file must never be put back once the migration has run.

- The copy (`state.json.before-format-1.bak`) describes the old layout: it
  points sessions at folders that no longer exist, at branches that were
  renamed, and at checkpoint refs that now live under the incarnations. A
  build that loads it starts sessions in missing folders, and a later
  migration of it would find its targets taken.
- An older build that loads the migrated file runs in its per-instance mode,
  since the file holds an id. It drops the `format` field when it saves, so the
  file reads as format 0 again, and it files new checkpoints under the session
  name. The next start of this build migrates the file once more: nothing
  moves, and those checkpoints are filed after the last index of each
  incarnation, so none is lost.
- An older build started on a file whose migration stopped partway (format 0,
  with the id already written) also runs in its per-instance mode, while some
  sessions still record folders of the id-less layout: it starts them in
  those folders, closing one misses the folder it would remove, and a pull
  request opened from it targets a branch that may already be renamed. Finish
  a stopped migration with this build: fix the cause and run `herrscher serve`
  again.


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
crosses to the shared project scope only on a `herrscher skill approve`. Its body
comes from the journal, which carries chat messages and web pages, and promotion
is the one place where the blast radius goes from what this agent believes to
what every agent executes.

Off by default: `MEMORY_LEARNED_SKILLS`.


## Delegation across vendors

An agent ends a turn with a `⟢` trailer to delegate, fan out, route, merge or
hand off. Workers inherit their agent's vendor, so one run can mix Claude, Codex,
Cursor, Grok and Antigravity.

## Choosing a session's vendor

Without `--model`, a session's vendor is the first of these that is set:
`--vendor`, then the vendor whose CLI the `--cmd` binary is (`claude`, `codex`,
`cursor-agent`, `grok` or `agy`), then `HERRSCHER_BACKEND`. A `--cmd` left unset is the
host's default command, and a vendor whose CLI is not that command runs its own
default instead, so `--vendor grok` runs `grok` without a `--cmd`. With `--model`, the model names its
vendor: `--vendor` or `HERRSCHER_BACKEND`, when set, must agree with it, and
without either the model's vendor is used.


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
then. A command run from an attached session reaches the daemon and takes
effect at once. `agent show` prints the rule, the channels, and for each gateway
whether a bot token is set, never the token itself. A file holding a rule that
is not one of the three is an error: the directory logs it and the agent answers
nowhere, so a bad file cannot make an agent talk everywhere.

The bot token of an agent on a gateway is a daemon secret, not a file of the
agent's folder. Its name is the gateway kind and the agent name in capitals, with
dashes turned into underscores, followed by `_BOT_TOKEN_`: `DISCORD_BOT_TOKEN_RIN`,
`TELEGRAM_BOT_TOKEN_MY_AGENT`. Store it with `herrscher env set`, which keeps it
secret because its name contains `TOKEN`. Two agents whose names map to the same
key (`my-agent` and `my_agent`) get no token at all, and the daemon says so once.
The daemon reads these tokens when it starts, so restart it after setting one.


## Files a backend sends back

A backend that writes files during a turn, such as a chart or an image, declares
`FileProducer`. For each of its turns the bridge makes a private directory
(0700) under the daemon state directory, in `outbox/<session>/`, and hands its
path to the backend as `Prompt.Outbox`. After the reply, the bridge takes the
files the backend lists and vets them: each must be a regular file inside that
directory, and no larger than the limit. At most 10 files a turn are sent, and a
refused file is named in the reply with a notice, its content never logged.

The limit is 25 MB by default. `outboundFileMaxMB` in `config.json` sets another
size in megabytes, up to 1024. The daemon delivers the reply text first, as a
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

