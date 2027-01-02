# Cross-backend skills

A **skill** is an Anthropic-format `SKILL.md`: a `---` fenced frontmatter block carrying
`name` and `description`, then a markdown body of instructions. Herrscher makes any such
skill usable on **every** backend, including codex, cursor and antigravity, which have no native skill
loader, by replicating Claude's progressive disclosure at the bridge seam.

The engine lives in the dependency-free `core/skills` package (`Discover` + `Engine`);
the bridge wires it in `core/bridge/skills.go`.

## Where skills are discovered

The search path is ordered, and **de-duplication is by `name` with earlier roots winning**:
so a repo skill overrides a global one of the same name.

| Order | Root | Why |
|-------|------|-----|
| 1 | `<workspace>/.claude/skills/<name>/SKILL.md` | The session's repo: the hub runs with `cwd = workspace`, and a one-shot run reads the session's worktree. |
| 2 | `<workspace>/.herrscher/.claude/skills/<name>/SKILL.md` | The skills this agent wrote for itself, projected from memory at session start. |
| 3 | `~/.claude/skills/<name>/SKILL.md` | User-global skills. |
| 4 | `skills.roots` from `config.json` | Extra roots, appended after the three defaults. |

The order is the policy. A repository's own skill beats one the agent taught itself, so a
self-authored procedure can never shadow one the project committed; a learned skill beats
a machine-wide playbook, because this agent's experience on this project is more specific
than an instruction to the machine. Root 2 exists only when self-authored skills are on,
and it belongs to the projection: it is rewritten and pruned at session start, so nothing
hand-written should live there. The projection runs in both places a session starts: the
hub of a long-running session and the one-shot run of `--print` or a seed, which projects
into the session's worktree before its backend starts and builds its host-side engine on
that worktree, not on the working directory of its process. Nothing is projected,
removed or handed to the vendor when `.herrscher`, `.herrscher/.claude` or one of the two
skill roots is a symbolic link, since a repository could commit one that points outside
the worktree. A skill whose directory is a symbolic link is skipped, and each `SKILL.md`
is written to a temporary file and renamed into place, which replaces a linked `SKILL.md`
without writing its target.

`Discover` only scans **immediate** `<root>/<name>/SKILL.md` entries. A missing root, an
unreadable entry, or a `SKILL.md` that does not open with a `---` fence or has no `name`
is skipped, never fatal.

## Who writes into `~/.claude/skills`

Root 2 is not only the operator's. On every `serve` the daemon asks each compiled-in plugin for its playbooks through `Plugin.Skills` and installs them there. The binary carries no playbook of its own. A plugin's playbook therefore exists on a machine
only if that plugin is in the build, and only if its factory, having looked at
the machine, agrees to hand it over. Every plugin that declined is named on
stderr with its reason, so a missing playbook is never silent. Two plugins
claiming one skill name is reported too, and the first claim keeps it.

Your copies stay yours. A skill you edited is reported as **diverged** and left
alone: a playbook is a file precisely so it can be edited where the agent runs.
One still byte-identical to what herrscher last wrote is ours, and gets
replaced, so a rewritten playbook actually reaches the agent instead of freezing
at first install. The fingerprints live beside the skills in
`.herrscher-shipped.json`, a file and not a directory, so `Discover` never
mistakes it for a skill.

A playbook no build ships any more is retired on the same run. An unedited copy is removed and named on stderr. An edited copy is kept and named as diverged, with the path to delete by hand. A symbolic link at that path is never adopted, never removed and never followed: it is reported as a symbolic link and left as it is, with the path to delete to remove the link. Nothing is retired while a plugin failed to load this run, since its playbooks are still shipped, only unread.

See the plugin model for the contract side of this.

## Progressive disclosure, in two turns

Each turn the hub (`core/bridge/turn.go:runOneTurn`) appends the skill context to the
memory context before calling the backend:

1. **The menu, every turn.** `Engine.Menu()` renders a `<skills data-only="true">` block:
   one activation instruction, then one `- name: description` line per discovered skill.
   It is cheap by construction: descriptions only, no bodies. With no skills discovered
   the menu is empty and nothing is injected.
2. **The marker.** When the model decides it needs a skill it emits
   `<use-skill>NAME</use-skill>` in its reply. `Engine.Detect` activates every *known*
   name it finds (unknown names are ignored), and `Engine.Strip` removes the markers from
   the reply **before it is delivered**. The marker is an internal model→engine signal
   and never reaches the human-visible message.
3. **The expansion, next turn.** `Engine.Expansions()` emits the full body of every active
   skill, each fenced as `<skill name="…" dir="…">` with its **absolute directory**, so the
   model can `Read` bundled resource files by path. A body that fails to load is skipped.

The two-turn round trip mirrors Claude's native tool-call → tool-result.

> The marker match is tolerant: case-insensitive, and whitespace around the tags and the
> name is allowed.

## Hot reload

The roots are re-scanned at the start of every turn (`Engine.Refresh`), so a `SKILL.md`
you add or edit mid-session is picked up **without restarting it**. Skills the model has
already activated stay active; a skill that disappears from the roots drops out of the
active set.

## Backends that load skills natively

A backend that discovers and loads skills itself opts out via the `SkillNative` capability
in contracts:

```go
type SkillNative interface {
	NativeSkills() bool
}
```

The **claude** backend returns `true` (the `claude` CLI reads `.claude/skills` and
`~/.claude/skills` on its own), so `skillSession.resolve` returns a **nil** engine and the hub
injects nothing, so no double loading.

Backends that do not implement the capability, such as codex, cursor and antigravity, get the host-side
engine.

The CLI does not read root 2 on its own, so the host hands the backend the directory that
holds it, `<workspace>/.herrscher`, as the `skill-root` setting. The claude backend passes
it as `--add-dir` in its stream strategy, and the CLI loads the skills under
`<workspace>/.herrscher/.claude/skills` as native skills. Without it, a skill the agent
learned reached a claude session through no path: the recall leaves skill nodes out, since
they are meant to come from the projection, and the engine that would list them is off for
a native backend. Codex, cursor and antigravity ignore the setting.

The engine is also nil when the feature is switched off in config. A nil engine means the
memory context passes through `withSkills` unchanged.

An unreadable `config.json` also turns the skills off for the turn, and the reply says so in the
session language before the answer. The parse error itself goes to the host log only, so the
channel never sees the path of the config file. The notice goes away on the first turn after
the file is fixed.


## Config

In `~/.config/herrscher/config.json`, all optional:

```jsonc
"skills": {
  "enabled": true,                 // omit or true = on; false disables injection
  "roots": ["/opt/team-skills"]    // extra roots, appended after the three defaults
}
```

A missing `skills` object, or a missing `enabled`, means the feature is **on**.

`skills.roots` is read once, when the session first builds its skill engine, so a change to it takes effect after the session restarts. `skills.enabled` is read on every input turn. A `skills` object of the wrong JSON type turns injection off.

The budget is not in this file. It is set per agent, in the agent's home (see
[Budgets](#budgets)), so two agents on the same daemon can carry different budgets.

## Budgets

The budget of an agent lives in its home directory, in a file named `skills-budget`, read
on every input turn, so an edit applies from the next turn on without restarting the session:

```json
{
  "menuTokens": 600,
  "expansionTokens": 4000
}
```

- `menuTokens` caps the menu, `expansionTokens` caps the active skill bodies, both in
  estimated tokens.
- A missing file means **no budget**: the menu lists every skill and every body is injected
  in full. A symbolic link whose target is missing is not a
  missing file: it is refused like any file that cannot be read.
- The agents directory, `<agents>`, is checked first, with the same rules. A directory that does
  not exist at all means **no budget**. A directory that is a symbolic link to a missing target
  is refused. Only `<agents>` itself and each agent directory are checked for dangling links: the
  directories above `<agents>` belong to the install and are not checked.
- The agent's directory, `<agents>/<name>`, is read next, with the same rules. A directory that
  does not exist at all means **no budget**, as for a missing file. A directory that is a symbolic
  link to a missing target is refused: the reply names the agent, never its path, and the file is
  never read.
- A zero field leaves that block unbounded.
- A file that cannot be read, has an unknown field, trailing data, a negative cap or a wrong
  type is **refused**: the turn gets a localized reply that names the agent and the file to
  fix, and the session keeps running. The next turn reads the file again. A broken budget
  file is never silently ignored. The one case read as **no budget** without a reply is a
  dangling link in a directory above `<agents>`, which is not checked, as said above. The reply never carries the absolute path of the file: for a file
  that cannot be read, it gives only the system cause (for example `permission denied`), and
  the full error stays in the host log.

Both caps are estimated with the same four-bytes-per-token estimate the context window
uses (`contextwindow.EstimateTokens`). They are estimates, not vendor counts.

**The floor.** The menu always costs at least its header and its notice, even when no skill
is listed. A `menuTokens` below that floor cannot be honored, so the turn is refused with a
localized reply that gives the floor. The floor is the one of the skill engine the session
already built, and it is checked in both languages, so the answer does not depend on the
language of a session. Because the budget is read on every turn, a value edited below the
floor refuses the next turn only, and raising it again lets the following turn through.

**The menu.** When the full menu is over `menuTokens`, the engine chooses which skills to
list, and no skill is dropped without a notice:

- A skill that is **active** (its body is expanded this session) is always listed, even
  when that alone is over the cap. This is the one exception to the cap, and it is documented
  here rather than hidden: an active skill is never removed from the menu.
- The other skills are ranked by a deterministic lexical score against the current message:
  each word of the message that occurs in the skill's name counts twice, and each word that
  occurs in its description counts once. Words are compared lowercase and with accents
  folded (`réseau` matches `reseau`), a plural `s` or `x` is stripped (`rapports` matches
  `rapport`), and words shorter than three letters and the common French and English stop
  words (`les`, `pour`, `the`, `and`…) are ignored. Ties break by name, so the same message
  and the same skills always give the same menu.
- Skills are then added greedily in that order: each one is kept if the menu still fits the
  cap with it, and skipped otherwise, so a smaller and less relevant skill can be added after
  a larger and more relevant one was skipped. A skill that does not fit is not retried later
  in the turn.
- The menu ends with a localized notice that counts the hidden skills and names the
  directories that hold every skill, such as `~/.claude/skills`. The model can read those
  directories itself, so the notice works outside the terminal, in every gateway, and the
  user can list them with `/skills` in the terminal.

With no message, or a message that shares no word with any skill, the ranking falls back to
name order.

**The expansions.** The active bodies share one cap, taken in discovery order: the roots in
the order of the table above, and the skills of each root in name order. A body that fits is
injected whole. A body that does not fit is cut at the last whole line that fits the
remaining budget, and a localized line follows it naming the skill and the absolute path of
its `SKILL.md`, which the model can `Read` in full. When even the first line does not fit,
the body is empty: the localized line follows the opening tag after a blank line. A skill
that comes after the budget is spent is still listed, with an empty body and the same line,
so nothing is silently hidden. The tags and these notices are outside the cap; the bodies
are inside it.

The cut is a fallback, not a filter: the engine never removes a skill from the active set
because of the budget, and the full text is always reachable by reading the file.
The menu and the expansions are part of each turn's context. The switch that turns them off, and the other switches that touch the context, are in [Context tokens](context.md#other-switches-that-touch-the-context).

## Shared skill library: what is stored and where

The skill library is kept in `skill-library/` beside `state.json`, one directory per skill:

```
skill-library/
  <name>/
    skill.json        the record: owner, source and the history of versions
    versions/
      <n>/            the content of version n, read-only once written
        SKILL.md
        ...
```

`skill.json` is the only authority on which versions exist. A `versions/<n>/` directory that
no record lists is an interrupted write: it is ignored and replaced by the next write of that
version. A record that cannot be read is reported and never overwritten.

Directories are created `0700`. A file keeps mode `0700` when its owner can execute it and
`0600` otherwise. Content is bounded to 256 files (`skills.MaxSkillFiles`), 1 MiB per file
(`skills.MaxSkillFileBytes`) and 4 MiB in total (`skills.MaxSkillBytes`), counted on the bytes
actually read, never on the size a file announces. Symbolic links and non-regular files are
refused, and `SKILL.md` must sit at the root of the content. Each version carries its author,
its creation time, the digest of its content, an optional note, and, for a revert, the version
it restores (`origin`). Versions are never changed: a revert adds a new version, and a revert
whose stored content no longer matches the digest of its record is refused.

The digest covers the names and bytes of the files, not their modes: the execute bit is not part
of it, so a change of the execute bit alone makes no version. Read-only is a rule of the code: the library refuses to write a
plugin skill, but the directories themselves are not protected from another process. Empty
directories are not kept.

## Activating library skills

A skill of the library loads in a session only when the set of that session activates it. The
sets live in the state, next to the MCP sets:

- one set per agent, changed with `skill activate <name> --agent <agent>`;
- one default set, used by every session without an agent and without a parent session, changed
  with `skill activate <name> --default`.

`skill activate` takes exactly one scope, `--agent` or `--default`. `--off` removes the skill
from that set instead of adding it. `--when <path>` makes the activation conditional (see below)
and cannot be combined with `--off`. `--off` on a skill that is already in the set removes it without
reading the library, so it works even when the skill has since been deleted or cannot be read.
`skill activate` can only add a skill the caller sees in the library, the same skills `skill show`
returns. A skill that is private to another person or held by an organisation the caller does not
belong to gets the same reply as a skill that does not exist, for the local operator too. A skill
whose record cannot be read gets that reply as well, except for the local operator, who gets the
cause. A malformed name gets its own refusal.
When `--off` leaves the set of an agent empty, the reply says that the agent now has its own empty
set and no longer inherits from its parent session. The empty set stays declared: the command does
not remove it, so the agent keeps ignoring its parent until a skill is added to it again.
Only the owner of the installation can run it, and it never runs inside a session.

The set in force for a session follows these rules:

- an agent that declares a set uses that set;
- an agent that declares no set inherits the active set of its parent session, as MCP servers do;
- a session without an agent follows its parent session when the state holds that session, as an
  agent without a set does; a session with no parent, or with a parent the state does not know,
  uses the default set;
- when none of these gives a set, no library skill is active in the session.

The sets apply to the backends that the host serves through its own engine: every backend
without a native loader, such as codex, cursor and antigravity. On those, a library skill that
is not active for a session is hidden from it when some set cites its name, even when a copy
with the same name sits in one of the skill roots. A name that no set cites masks nothing: a
learned or installed copy with that name keeps loading. Once the last set that cites a name drops
it with `--off`, the local copy comes back. A backend that loads skills natively (claude) receives
the active skills through the projection described in "Projection into each session"; it also reads
its own skill directories, where the sets mask nothing.
A skill that does not come from the library is not affected by the sets.

The condition of an activation is a relative path inside the session directory, cleaned before
it is kept, with the wildcards of `path.Match` allowed (`docs/*.md`). The skill is active only
while something matches the condition in the session directory. A condition that is absolute,
leaves the directory, contains a NUL byte or is not a valid pattern is refused when it is set.
It is evaluated on every turn through a root confined to the session directory, so a link
pointing outside never matches. When nothing matches and the session directory, or a directory the
condition goes through, cannot be opened or read for any cause except its absence, the condition is
unknown rather than unmet: the skill keeps the state it has in the session, and the daemon log names
the skill and the cause. A path that is missing, or that the file system cannot hold, is an unmet
condition.

The sets and the library are read on every turn, so a change applies from the next turn on.
When the state or the library directory cannot be read, the set in force stays and a warning is
logged; when no set has been read yet in the session, the warning says that no activation is in
force and nothing is hidden. When one record of the library cannot be read, that skill is
reported, its name is hidden only if a set cites it, and the other skills keep working.

The agent and the parent of a session are read from the state for each turn, by the session's
name. A session that is not in the state gets the default set. Deleting or renaming an agent
does not touch its set; this is the same as for MCP servers.

## Checks on write

`skills.Check` reads one skill as a file tree with `SKILL.md` at its root and returns a
report. It is a pure function over an `fs.FS`: it runs no command and writes nothing, so the
caller decides what to do with the result. The report blocks the write when it holds a
refusal; an advisory finding never does.

Refusals, each by a closed genre with its file and line:

- `SKILL.md` missing, without a frontmatter block, or with an unclosed one.
- `SKILL.md` holding a NUL byte anywhere: it must be text.
- `name` missing or empty, not lowercase letters, digits and single hyphens (at most 64
  characters), or different from the name the caller expects.
- `description` missing, or empty once its words are joined with single spaces.
- A credential in any file of the skill, text or binary. In a text file the check looks for
  the token forms `redact` masks everywhere, the credentials of a URL (`user:password@`), and
  the value of a `password`, `token`, `key` or `api_key` assignment, of the same field in YAML
  or JSON, or of an `Authorization` or `x-api-key` header, when the value looks like a secret:
  at least 16 characters, letters and digits alternating three times or more, no code syntax,
  and not a run of plain words such as `user_record_lookup_v2` or `/run/secrets/token2`.
  UTF-16 text, and text whose only control byte is a stray NUL, are read as text. In a binary
  file only the token forms block.
  The value is never reported: only the genre, the file and the line.
- A file that is not a regular file (a symbolic link is never followed), a file that cannot be
  read, or content over the bounds of the library (see above), text and binary files alike.

A value that is a substitution marker gives no finding at all: `$NAME`, `${NAME}`, `{{ ... }}`,
`$(...)` and `<placeholder>`, quoted or not, so a skill can show `TOKEN=<your-token>`,
`password="$DB_PASS"` or `Authorization: Bearer $KEY`. A `$(...)` or `{{ ... }}` marker with a
value that looks like a secret inside the command or right after the marker gives the advisory
`possible-secret`: it may be a literal, or only an identifier the command needs.

Advisory, never blocking:

- A `password`, `token`, `key` or `api_key` assignment whose value is not a marker and does
  not look like a secret, such as `key=len` in a Python call or `password=changeme`. The
  finding reads `possible-secret` with its file and line. A keyed value that looks like a
  secret in a binary file gets the same finding.
- Every `http://` or `https://` link in a text file, with its file, line and host.

## Verbs of the library: rights, visibility and `--from`

The library is reached through the `skill` family: `skill show`, `skill versions`,
`skill create`, `skill edit`, `skill revert`, `skill share`, `skill import` and `skill promote`.
`skill list` also shows the library rows the caller may see, beside the skills agents wrote for
themselves. `skill read --key <key>` prints the body of a learned skill by its memory key, active or
archived; with `--json` it is the object `{"body": ...}`. A key with no memory under it is refused, and
so is a memory that is not a skill.

Owners are a person, a project or an organisation. `--owner` takes `me` (the caller, the
default on create), `project:<name>` or `org:<name>`. A skill owned by a person is visible to
that person only; a project skill is visible to the project's readers, an organisation skill
to its members. A project with no members is open to any linked person, for reading and for
writing. A session acts for the person it belongs to and sees what that person sees; a session
with no person sees no library skill.

In `skill list`, a library row carries its scope: `user` for a person, `project` for a project
and `org` for an organisation. `--limit` caps only the skills agents wrote for themselves: the
library rows are always listed in full.

In `skill list --json`, a library row also gives:

- `owner`: `me` when the owner is the caller, for every view of a skill (`show`, `create`, `edit`,
  `revert` and `list`), otherwise the owner as stored.
- `provenance`: where the skill comes from, as `{"kind", "name", "ref"}`. A `repo` skill gives the
  kind `repo`, the origin of the followed repository with any credential in its URL removed, and the
  ref it follows. A learned skill of a project memory (key `<project>/skills/<name>`) gives the kind `memory`
  and the project's name, with no ref. A skill an agent wrote for itself (key `agents/...`) and a key
  of another shape give no provenance, and the field is absent.
- `everShared`: true once the skill has had a project or an organisation owner, even after it went
  back to a person. The flag is never cleared.
- `copies[].host`: the host name of the daemon that holds the copy, when it is known. Only the local
  operator sees copies, so this is the only host the field can name.

Rights, checked under the library lock on the record as it is at the moment of the write:

- Read (`show`, `versions`, `list`): the owner, any project reader, any organisation member.
- Write (`create`, `edit`, `revert`, `import`, `promote`): the owner, any project member with the
  write role, any organisation admin. `import` and `promote` create a new skill, so they need the
  write right on the owner they name.
- Share (`share`): the write right on the current owner and on the target owner. A share
  into an organisation needs an admin there; a share out of it needs the same admin right.
- A plugin skill is read-only for everyone. A session never writes into the library.
- A skill the caller may not see is reported as unknown, with the same text as a skill that
  does not exist, so a name leaks nothing. The same holds for a `project:<name>` owner the caller
  cannot see, and for a skill whose record cannot be read: a linked caller gets the unknown
  answer, while the local operator gets the cause.
- A write refused for rights says so and changes nothing: no version, no scratch directory,
  no change to the record.

The body of a skill is passed to `--body` or read from a local folder with `--from`. A value
that starts with `---` (any `SKILL.md` does) must be given in the inline form
`--body=<value>`, because a separate argument starting with `--` is read as a flag. `--from`
reads the daemon's disk, so only the local principal may use it: a linked person sending
`--from` is refused. The folder is opened as a root, and a symbolic link that leaves it is
refused rather than copied. `--expect <n>` on `edit` refuses the write when the current
version is not `n`. Without `--expect`, `edit` and `revert` both read the current version just before their write and are refused if another write lands in between, so a concurrent write is never overwritten silently. `revert` takes no `--expect`. `share` reads no version: it only checks the rights and the owner, at the moment of the write.

## Proposals: propose, read, accept, refuse

A proposal is a complete content offered beside a skill. It changes nothing while it is open:
the skill keeps its current version, and `skill show` and `skill versions` do not move. It is
decided once, by accepting it or refusing it.

- `skill propose <name>` takes the same content as `edit` (`--body` or `--from`) and an optional
  `--note`. It needs the write level on the skill, so a viewer who sees a skill cannot propose on
  it. A session can propose for the person it belongs to; its proposal is recorded with the
  origin `agent`. A person's proposal is recorded with the origin `person`.
- `skill proposals <name>` lists the open and decided proposals of a skill. `skill proposal <name> <id>`
  shows one: its base version, its author, its note, its status, the person who decided it with
  the decision time, the reason of a refusal, and the diff of each file against the current version
  (added, removed or modified, with the executable bit when it changed). Binary files show their
  sizes only. Long files are cut to the changed lines with three lines of context, and a cut is
  marked with `~`.
- In `--json`, a proposal sent by a session carries `session` and `agent`, the session's name and
  the agent it runs, and both are absent for a person's proposal. The detail gives `checks`, the
  names of the checks the proposed content passes: `frontmatter`, `secrets` and `links`. A check
  that did not run on the whole content is not listed: when the content is read only in part,
  `secrets` and `links` are never listed. Each `files[]` entry of the detail gives `section`, the
  Markdown heading the first changed line sits under, for a text `.md` file. Fenced code and the
  frontmatter are not headings, and a file without a heading has no `section`.
- `skill proposal <name> <id> --file <path>` prints one file of the proposed content, whole. The
  path is relative to the proposal and must stay inside it.
- `skill accept <name> <id>` makes a version from the proposed content. The version keeps the
  author of the proposal, and the accepter is recorded beside it. The digest of the stored
  content is checked before the version is written. If the skill has moved since the proposal
  was made, the accept is refused and names both versions; `--expect <n>` names the version the
  accepter has read and accepts only if it is still current.
- If the version is written but the proposal cannot be closed, `skill accept` says so: the new
  version is active, the proposal stays open, and `skill refuse <name> <id>` closes it. The cause
  goes to the daemon's log, not to the person.
- `skill refuse <name> <id> [--reason <text>]` closes the proposal without touching the skill.
- Only a member can accept or refuse. A session and a steward never can: the decision is a
  human one. A decided proposal cannot be decided again.
- A proposal is refused on a plugin skill, since plugin skills are read-only. A proposal that would
  repeat the current content is refused too.
- A skill holds at most 20 open proposals, and an author at most 5 open proposals on it.
- A skill keeps the 20 proposals decided last. Deciding a proposal removes the ones decided earlier
  beyond that count, in the order the decisions were made. The proposal with the highest number is
  kept as well, even when it was decided long ago. A proposal number is never reused, so a removed
  number reads as unknown (`no proposal <id> on <name>`), exactly like a number never given.
- A note or a reason holds at most 2 KiB. A longer one is refused by every write that takes a note:
  `create`, `edit`, `revert`, `propose` and `refuse`.
- The text the CLI prints, such as a note, a reason, a description, a body or a proposed file, is
  shown with its control characters escaped. Line feeds and tabs of multi-line text are kept; the
  JSON output carries the text unchanged.
- A skill the caller may not see answers as unknown on every proposal verb, as it does for the
  other verbs. An unreadable proposal is reported in the `unreadable` field of the JSON listing,
  and it does not hide the readable ones. The local operator sees the unreadable entries of the
  skills it cannot read itself; other callers see only the readable proposals.
- `--from` on `propose` reads the daemon's disk, so a session cannot use it: give the content
  with `--body`.
- Nothing is sent to anyone when a proposal is made, accepted or refused.

## Importing and promoting: `skill import` and `skill promote`

`skill import` brings a skill that already sits on this machine into the library, with the source
`imported`. The local roots are the user's installed skill folders and the `skills.roots` of the
config. `--from <folder>` adds one more folder, whose sub-folders are candidates. `import` is
reserved to the owner of the installation: the operator role and linked people are refused, and
so is a session. `promote` is open to linked people, as the memory verbs are, and is refused to a
session.

Without a name, `skill import` lists the candidates and writes nothing. Each row gives the name,
the root and a state:

- `absent from the library`: no library skill has this name, so an import would create one.
- `identical to the current version`: the folder matches the current version of the library skill.
- `identical to an older version`: the folder matches an older version of it.
- `diverged from the library`: the folder matches no version. It is never written over.
- `name already taken`: the library has a skill with this name that the caller cannot see, or whose
  record is damaged. Nothing about its owner, versions or content is disclosed.
- `unreadable`, with the reason: a symbolic link, a special file, an oversize folder, a missing
  `SKILL.md`, or content the checks refuse. The row stays listed and does not block the others.

Without a name, the listing also searches the skill folders of the local projects: for each project
that runs on this machine and has a folder under the workspace, the skill folders that its agent
engines read inside that folder are listed with their candidates. Each such row carries `project`, and the
text line names the project. A root that is absent is left out, and a root shared by two projects or
already configured is listed once. A project on another host is not searched. Only the listing does
this: `skill import <name>` still looks in the configured roots and `--from` alone.

A skill delivered by a plugin is marked `delivered by a plugin`, found through the `.herrscher-shipped.json`
manifest of its root. A plugin skill is read-only, but importing it copies it: the library copy is
then a skill of its own, owned by the person who imported it.

With a name, `skill import <name>` imports that folder through the same write as `create`, so the
checks run and their findings are shown. A name found in several roots is refused as ambiguous,
and `--from` chooses the folder. A name already taken is refused: an import never adds a version.
The source folder is opened read-only and is never modified, moved or deleted, and the answer says
so.

`skill promote <key>` copies a learned memory skill into the library, with the source `learned`.
The memory key is read with the memory verbs' rule: a linked person may read it, and a key that
cannot be read is reported as unknown. The skill is rendered as its `SKILL.md` by the same
function as the projection of learned skills. The name is the last part of the key, or the value
of `--as`; `--as` is the only way to name the copy differently, since `create` takes its name as an
argument. A skill is refused, with its reason, when it is not a skill, when it is archived or not
active, when its body is empty, or when its name cannot be a folder. The memory is not modified.
`--owner` and `--note` work as on `create`.

Promoting does not remove the learned skill, and neither copy changes the other. A promoted copy
is active in a session only once `skill activate` adds it to that session's set (see
"Activating library skills"), so right after a promotion the learned skill is still the only one
that loads.

## Where a skill is used and where its copies are

`skill show <name>` and `skill list` tell the operator of this machine where a library skill is
used and where copies of it sit outside the library. Both are reserved to the local operator: a
linked person and a session get neither the roots nor the paths, and the fields are absent from
`--json` rather than empty.

- Uses: each agent that activates the skill, with its condition (`always`, or `when <file>
  exists in the session folder`), and the sessions without agent when the default set holds it.
  Activations are shown only to the local operator, who sees every agent: no agent is hidden from
  them, and none is left out of the count.
- Copies: each folder of an installed or configured root that holds a skill of the same name,
  with the same states as `skill import` (identical, older, diverged, unreadable). The roots are
  read only for the local operator, after that check: a command from anyone else never opens them.
  A root that cannot be read is reported with its reason without failing the command. Nothing is
  written to a root: the copies are only described. In `--json`, each copy gives `host`, the name of
  the machine the daemon runs on.

### Agent engines: `skill projections`

`skill projections` lists the agent engines compiled into this daemon, one row each, so that an
operator sees how each one gets its skills. The rows name no person. An engine without a declaration,
such as an image generator, is not listed.

- `provider`: the engine's kind. `name`: its display name, omitted when it has none.
- `mode`: `native` when the engine declares a folder of its own for skills, so it loads them from
  there; `relayed` otherwise, when the host passes the menu and the body of each skill to it.
- `--json` gives an array, empty when no engine is compiled in. The text writes one line per engine,
  `<name> (<provider>) · <mode>`, where the mode is spelled out in words (for example
  `native, loads its skills from its folder`), and says that no engine is compiled in when the list is empty.

The rows carry no initials and no colour: the engine declarations give neither, so none is invented.

### Reasons in a session: `--session <name>`

`skill show <name> --session <name>` and `skill list --session <name>` add what the skills say in
one session: the reason each library skill has there, and the copies of that session's projection
that a person changed by hand.

- Reason: `active`, `not_activated` (the skill is not activated for the session), `condition_unmet`,
  `unreadable` (its record cannot be read), `not_visible` (the session's person does not see the
  skill), or `condition_unknown` (the session folder cannot be checked). An unknown condition is
  never reported as unmet: its cause is given beside it. A skill whose condition cannot be checked
  or whose record cannot be read is a reason of its own, and the other skills are still reported.
  In `--json` the stable name is `reason` and the cause is `cause`; the text gives the translated
  phrase. `skill show` has no content to give for a skill whose record cannot be read: it fails with
  that cause, with or without `--session`.
- Edits: a copy of the session's projection that a person changed by hand is reported with its
  path, and herrscher no longer updates it. The copies kept aside for the session, under
  `.kept/<session>`, appear only in `skill list --session`, with their path; `skill show` does not
  list them.
- A projection whose manifest or copies cannot be read does not hide the reasons: `skill list
  --session` shows its root with the fault in a row that has a `path` and no `name`, and `skill
  show --session` names the same fault.
- The reading only reads. It takes no lock, creates no directory and writes no manifest, so the
  projection stays byte for byte as it was. A session without projection has no edit.
- Only the local operator can ask. For anyone else the command is refused with the same message
  whether the session exists or not. For the operator, an unknown session is an error.

## Weight and openings: `skill usage` and the weights of `skill show`

A skill has two weights, both in tokens. The menu weight is what its name and description cost in
the menu of every session that has it, `skills.MenuTokens`. The opening weight is what the body
costs once the session opens it, `skills.BodyTokens`, the same count the engine uses for its
expansions. `skill show <name>` gives both.

The menu weight of an agent is the sum of the menu weights of the skills in its set, that is every
skill the set activates, whether its condition holds in the session or not. It is capped by the
agent's menu budget when that budget is set. The weight without agent is the default set, summed
without a cap. The sets are read the way the state gives them to a session (`State.SkillActivationsFor`):
a sub-session without an agent of its own takes the set of its parent. The weights are shown only in
the full list, `skill usage` without a name; `skill usage <name>` shows the row of one skill.

An opening is a skill of the library that a session opened in a turn. Two sources count, once per
turn and per skill:

- the marker a reply carries, when the engine detects it in the reply;
- a native tool call naming the skill, counted only when that call reaches its success.

Only a skill the session was offered counts. A library skill counts in the version it was provided, and a
copy that a person changed by hand does not count. A learned skill counts under its memory key, such as
`agents/<agent>/skills/<name>`, at version 0; a learned skill whose name a repository skill already holds
is not offered and does not count. The version is the one of the copy checked in place before the
turn, not one recomputed from the standings: an unchanged copy whose condition cannot be checked stays
in place and keeps counting, so one unknown condition never stops the other skills from counting. When
the state itself cannot be read before a turn, no copy is checked and the openings of that turn are not
counted. A name that is unknown or not provided is ignored without a message.

A turn taken up again after a pause, the same day or the next one, counts its openings once.

The openings of a learned skill are written under its key, and `skill usage` keeps listing the library
rows only. `skill list --json` gives each learned row its `sessions` count, the distinct sessions that opened
it in the retention window.

Openings are written to daily files next to the usage ledger, in the `openings` directory, and kept
for the same retention. The write happens after the reply has been emitted, so a slow registry never
delays the reply. A failure to write is logged and never stops the turn.

`skill usage [<name>] [--days N]` reads them. The period is the last 7 days by default, and `--days`
takes a value from 1 to 120; any other value is refused. For each skill it gives the menu weight,
the opening weight, the openings in the period and the last opening. A skill never opened in the
period shows zero, not an absence. An invisible name gets the same answer as an unknown one.

- A skill whose record or whose `SKILL.md` body cannot be read is shown as unreadable, without token
  numbers, instead of two silent zeros.
- A day file that cannot be read is not counted. Its date, without any path, is listed in the report
  for every reader: as `unreadableDays` in JSON, and as a line of the text. The total is never low
  without saying so.
- The local operator sees the breakdown by agent (or no agent), by session and by project, with
  every key listed and no remainder hidden. The weight of each agent is its own set, capped by its
  menu budget. A budget that cannot be read flags the line of its agent only; the other lines still
  show. A set that cites a skill unreadable or missing from the library flags its total as incomplete.
  An agent deleted whose set still exists keeps its line, uncapped, since it has no budget.
- A linked person sees only the totals of the skills they can read. Agents, sessions and projects
  are never named for them, and no weight is shown to them.

Untrusted text in the names, descriptions and keys is written through the escaped text of the
command, never raw.

## Following a git repository: `skill repo`

`skill repo follow <origin>` follows a git repository as a source of skills. The origin is a
local absolute path, or an `https`, `ssh`, `git`, `file` or scp-style address. An origin that
contains a password, a query, a fragment, that starts with `-`, or that is a relative local path is
refused. The user part of an address must not be empty, must not start with `-`, and must not
contain `:` or `/`; otherwise the address is refused.
`--ref` picks the branch or tag, `--path` the folder of the repository to read, and `--owner` the
owner of the skills created.

`follow`, `list`, `unfollow` and `check` need the owner role and never run for a session.

The address, the branch or tag and the folder are checked before anything is cloned or recorded, so
a refused address leaves no trace, and its secret is never written or shown. Without `--yes`,
`follow` writes nothing: it announces the skills it found. With `--yes`, it clones and reads the
repository shallowly into a temporary folder under the state directory, then records the follow,
creates the new skills and remembers the digest of each one. A repository that cannot be read, or
that holds too many skills, is refused before the follow is recorded. The repository is refused when
it is larger than the file or byte limit, or when the clone takes longer than its timeout. git never
asks a question on the terminal: an ssh key that needs a passphrase, or an unknown host, fails at once.

A skill that holds a credential is refused by name, with the reason and the file and line, and its
value is never shown. A skill with a possible secret is created and reported as a warning with its
file and line. A symbolic link inside a skill refuses that skill; the other skills keep going.

A followed skill that changed upstream never touches its current version. The change becomes one
proposal per follow and skill (see "Proposals"), and a newer change replaces the previous proposal
of the same skill instead of stacking on it. A proposal from a followed repository says so, with
the commit it was read at, and it is withdrawn when the upstream content goes back to the current
version. A proposal the owner refused is not proposed again
while the upstream content stays the same. A local skill that is not followed and carries the same
name is reported as a collision, and nothing is written for it.

- `skill repo list` shows the follows, with their identifier, origin, ref, folder, owner, the
  instant of the last check, the commit seen then, and the reason of the last check that failed.
- `skill repo check [identifier] [--yes]` re-reads one follow, or all of them. Changed skills
  become proposals with or without `--yes`. New skills are only announced, and are created only
  with `--yes`.
- `skill repo unfollow <identifier>` stops the follow. The skills already created stay in the
  library, unlinked from the repository.

The daemon also reviews the followed repositories on its own. A follow whose last check is 24 hours
old or more is checked again, shortly after the daemon starts and then every ten minutes, one
repository at a time. The period is fixed, and a restart keeps it, since it is counted from the
last check recorded for the follow. A check that fails counts as a check: the reason is kept, and
the repository is not read again before the next 24 hours. A `skill repo check` by hand counts too.
If the check ran but its record cannot be written, the daemon does not try that follow again before
24 hours have passed, so the warning is logged at most once per follow in that time; a restart
forgets this and tries again.
The review does exactly what `skill repo check` does without `--yes`: changed skills become
proposals, and new skills are only announced in the output of a check, never created and never
sent anywhere. No current version moves, and nothing notifies anyone. A review that finds the lock
held by a command ends that pass without recording anything, and tries again on its next pass.
When the daemon stops, a clone in progress is cut at once: that cut is not recorded as a failure,
and the repository is read again on the next start.

A followed skill that no longer exists upstream is reported as missing. It is neither deleted nor
modified.

A `check` or an `unfollow` waits for the lock held by another review of the followed repositories,
for at most 30 seconds. If the lock is still held, the command reports that a review is in progress
and changes nothing, so it can be run again shortly. Each command has a time bound derived from its
limits: one follow or one check of a single repository may run for the lock wait, one clone and a
margin. `check` of every repository starts no new check once its budget is spent, and the
repositories it did not reach are reported as skipped, to be checked on their own.

## Projection into each session

Each session gets its own copy of the library skills it may load, in a directory herrscher owns:
`skill-projection/<session>/` beside the state file. When the session starts, herrscher creates that
directory and the skill directories the backends declare inside it, and declares the directory to
the backend as `library-root`. It is the first root of the skill menu, so a projected copy wins over
a local copy of the same name. If the directory cannot be created, the daemon log gives the cause
and the session starts without the library.

On each turn, before the backend runs, herrscher brings the directory up to date with the session's
active skills: a new version replaces the copy, a rollback restores the older one, and a skill that
is deactivated, removed, unreadable or not visible to the session's person disappears from it. A
clean copy is removed when its skill stops being active. If the current version of an active skill
cannot be read or does not match its digest, its clean copy is removed and the error goes to the
daemon log. Writes go into a staging directory and are renamed into place, never through a symlink.
A copy whose content is already right is not rewritten. Two processes on one session serialize on a
lock file beside the directory. A failed sync is logged, once per change, and the turn goes on.

A copy changed by hand, or by the agent, is kept in place while its skill is active and reported as
diverged in the daemon log. When its skill stops being active (deactivated, condition unmet, not
visible to the session's person, removed, unreadable, or its current version corrupt), the copy is
moved, not removed, to `skill-projection/.kept/<session>/<skill>-<n>`, outside the directory the
provider reads. `<n>` is the first free number, and an existing set-aside copy is never overwritten.
The log names the skill and the location once per change. The move keeps the copy byte for byte: a
symlink or a file in place of the copy is moved itself and never followed. A move that fails is
logged and retried on the next turn. When the skill is active again, the library version is placed
and the set-aside copy stays where it is. A directory the backend declares that holds an entry
herrscher did not write and does not want is reported the same way and kept. Herrscher records what
it wrote in a manifest next to the session directory, outside the directory the provider reads, so
it can tell its own copies from others. The manifest records the copy it is about to write before
the old one is removed, so a sync stopped at any step is recognised on the next turn and is not
taken for a copy changed by hand.

Before a copy is read, herrscher walks it without opening anything in it. Any entry that is not a
regular file or a directory (a symbolic link inside or outside the copy, a named pipe, a socket, a
device) makes the copy modified. So does a copy above the library's own limits: 256 files, 1 MiB
for one file, 4 MiB in all. A modified copy is kept while its skill is active and set aside when it
is not, exactly as a copy changed by hand. Such a copy never blocks the sync. A file or directory
that cannot be read also makes the copy modified: the read error goes to the daemon log, and the
keep or set-aside decision is taken anyway. The one case where nothing moves is a failure to look at
the copy's own entry in the session directory, other than its absence: the error goes to the log and
the copy stays as it is.

A skill whose owner the session cannot see is never projected, and the session is told nothing about
it. The daemon log names the skill, once per change, with the reason and no skill content or path.
Unknown names are not logged: a name the library does not hold is normally a skill from the repo.
Visibility is decided first: a skill the session cannot see loses its copies even when its condition
cannot be read. A skill whose condition cannot be evaluated, because the session's directory or
one the condition goes through cannot be read, is reported with its own reason, distinct from an unmet condition. Its copies, intact or
modified, stay where they are until the condition can be read, so the session keeps loading them in
the meantime, whether its backend loads skills itself or uses the built-in engine, and the error goes
to the daemon log. A library record that cannot be read is closed as before: its owner can no longer
be checked, so its copies are removed or set aside.

A session whose name starts with a dot is refused: the projection reserves those names for its own
entries. Two syncs of the same session at the same time run one after the other under the lock.
The manifest records the incarnation of the session it was written for, an identity that survives a
rename and changes each time a session is created. A session created again under a name whose
projection still holds another incarnation's copies first retires those copies under the lock, with
the same rules as a closed session: clean copies are removed, changed copies are set aside under
`.kept` and reported, and nothing of the old incarnation is loaded: when that retirement fails, the
whole session directory is set aside instead, so the next turn reads none of it. A sync of an
incarnation that is no longer the session's touches nothing, and so does a sync whose session state
cannot be read. If `.kept` or `.kept/<session>` is a symbolic link or a file, the sync that needs it
fails with an error and moves nothing, so no copy is written outside the projection.

A manifest that cannot be parsed is set aside under `.kept` and reported, with the copies of the session
directory, and nothing is erased. The session directory itself stays in place and is reused: the sync
then projects into it in the same turn. If the manifest cannot be set aside, the sync fails and projects
nothing. If the copies cannot be retired either, the whole session directory is set aside as well, so
the turn reads none of it.

When a session is closed, its projection is retired in the same way and its directory, manifest and
lock are removed. The wait for the projection lock is bounded to 5 seconds per session, both at a
close and when the daemon starts and sweeps the projections of sessions gone while it was stopped. A
close does not fail on that bound: a projection that cannot be retired within it is logged and left in
place, and the next start retries it. A lock file that the system refuses to open for more than 2 seconds makes the sync fail
with that error, instead of waiting for the sync's own deadline.

Copies in the session's own roots (repo, `~/.claude/skills`, config roots) are left byte for byte
intact.

## Related

- Backend (Claude): the backend that opts out via `SkillNative`.
- The contracts ports: where the capability is declared.
- [Configuration](env.md): the `config.json` precedence chain.
- Terminal (in-tree): the gateway that hosts the `/skills` panel.
