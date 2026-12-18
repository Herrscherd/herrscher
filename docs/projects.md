# Projects

A project is a set of repositories that sessions work on. It has a stable
identifier, `prj_…`, assigned at creation, and a name. The name is used by the
commands and can change; the identifier stays, and each session carries it next
to the name of its project.

A project without members is an open project: only the local person can manage
it, and it stays visible. As soon as a member is added, the project becomes
governed: every action goes through the roles below.

## Roles

| Role | What it allows on the project |
|------|-------------------------------|
| `admin` | Manages members, hosts and visibility, and adds or removes repositories. The last admin cannot be removed nor remove themselves. |
| `write` (écriture) | Launches sessions in the project, moves and resumes them, and writes to its memory. |
| `read` (lecture) | Sees the project, without launching anything. |

A member can be a person or an organisation. A session launched in a governed
project requires the `write` or `admin` role; a `read` member is refused before
any slot is reserved. A session that writes to the project's memory with
`memory record`, or with `memory forget` and `memory unlink`, and a schedule
created in the project with `schedule add`, also require `write`. Removing,
pausing or resuming a schedule requires `write` on the project it reaches, and
that check runs under the state lock, so a role lowered during the request cannot
slip through. Running a schedule requires the same role at the command, and the
scheduler checks the creator again before each firing. A schedule records the
person who created it, and it
fires only while that person still writes every project it reaches: the project
it names and the project of its target session. Once their role drops, the
schedule stays in place but is not fired, and a warning is logged. A schedule
is checked in a fixed order. The project it names, and the project of its session,
must exist; the caller must then write those projects; only after that is the name
checked against the schedules already stored, under the write lock. A caller
refused for rights therefore learns nothing about the names in use. A schedule
whose project, or whose session's project, does not exist is refused at creation,
and never fires.
Project verbs are refused to
sessions: only a person can run them. A guest session carries no person of its
own, so it cannot pin a governed project.

An open project has no roles to check, so a caller with no person behind it, such
as a device or a guest session, can act on it. On a governed project the same
caller is refused with `ErrCallerUnlinked`. Actions that need a real person refuse
an unlinked caller even on an open project: becoming a member, creating a governed
project with oneself as admin, and issuing or accepting an invitation. A schedule
created by an unlinked caller records its principal as its creator. A session
created by an unlinked caller on an open project records no person, so it acts for
nobody until a person owns it. Revoking an invitation needs no linked actor on an
open project, since an open project checks no role. The scheduler creates its
sessions under the local principal, so they belong to the local person. A request
with an empty principal is refused on every verb that is not read-only.

## Visibility

| Visibility | Who sees the project beyond its members |
|------------|-----------------------------------------|
| `private` | Nobody but the admins. |
| `project` | All the members of the project. |
| `org` | The members of the organisations that hold it, and the direct members. |
| `public` | Anyone who asks. |

A private project appears neither in `project list` nor in `project show` for a
person who is not an admin.

Each element of a project (a repository, its memory, a schedule or a session)
has its own visibility: `private`, `project`, `org`, or `public`, which
gives a link carrying an opaque token. Repositories and memory start as
`project`; schedules and sessions start as `private`. Moving a `public`
element to another visibility revokes its link. The token is shown once, when
the link is created: the state keeps only its SHA-256 digest, so a state file
read by someone else does not reveal a working link.

## Hosts

A project can declare the hosts it runs on. A session that asks for no host
takes the project's first declared host. A session that asks for a host missing
from that list is refused before any worktree is created, and that includes the
local host: a project that lives on another host refuses `local`. A session
moved to another host must land on a host the project declares. A project with
no declared host accepts any host.

A session bridged to an orchestrator pins its project explicitly when the project
is governed, so the scope check applies to it. If the state file cannot be read,
every project is taken as governed, so the stricter rule applies.

## Commands

| Command | What it does | Who can run it |
|---------|--------------|----------------|
| `project add <project> --member <member> --role <role>` | Adds a member with its role. | Admin of the project, or the local person if the project is open |
| `project remove <project> --member <member>` | Removes a member. | Admin of the project |
| `project role <project> --member <member> --role <role>` | Changes the role of a member. | Admin of the project |
| `project invite <project> --role <role>` | Prints a single-use invitation token, valid for 24 hours, that joins a person with the role. | Admin of the project |
| `project join <token>` | Joins the project with the role of the invitation the token carries. | Any registered person holding the token |
| `project host-add <project> --host <host>` | Declares a host the project runs on. | Admin of the project |
| `project visibility <project> --visibility <visibility>` | Sets the visibility of the project. | Admin of the project |
| `project repo-add`, `project repo-remove` | Add or remove a repository. | Admin of the project, or the local person if the project is open |
| `project abbrev-set <project> --abbrev <abbrev>` | Sets the short abbreviation of the project, one to three ASCII letters such as `HR`, stored in uppercase. | Admin of the project |
| `project abbrev-clear <project>` | Removes the abbreviation of the project. | Admin of the project |
| `session set-project <session> --project <project>` | Moves the session to another project, to the repository the session already works on. | `write` on the session's current project and on the target project when they are governed; a guest session is refused on a governed project |
| `session open-project --name <session> --project <project> [--repo <repo>] [--base <ref>]` | Attaches a session that has no project yet to a project of its host: creates the worktree of the repository, removes the neutral folder, restarts the agent. The session's own agent may run it, and only on its own session: an agent never attaches a session it delegated, nor another session. The person behind the session is the one checked. | `write` on the session and on the target project when they are governed, held by the person behind the session; a guest session is refused on a governed project; a project the caller may not write answers exactly as a project that does not exist |

An abbreviation set by hand wins. Lowercase letters are accepted and stored in uppercase, so `hr` is kept as `HR`. Anything other than one to three ASCII letters is refused.

A project with no abbreviation set shows one derived from its name, computed each time and never stored. A name of two or more words gives the initials of the first two, so `neublox-desk` shows `ND`. A single word gives its first letter and the first consonant that follows a vowel, so `herrscher` shows `HR` and `vogt` shows `VG`; a word with no such consonant gives its first two letters. Anything that is not an ASCII letter separates words, and a name with no ASCII letter shows none. `project list --json` and `project show --json` carry the shown abbreviation as `abbrev`, so a reader cannot tell a hand-set value from a derived one; `abbrev-clear` brings the derived one back.

An invitation reuses the same add path as `project add`: accepting it records the
member and the journal entry exactly as a direct add would. An open project has
no members yet, so it cannot be invited to; the first `project add` by the local
person makes it governed.

A person who is already a member and accepts an invitation is refused with "the
member is already in the project", and the invitation stays unused until it
expires or is revoked. A token that is unknown or already used is refused with
"no such invitation, or it was already used". An expired invitation is refused
with "the invitation has expired" and is dropped. The same drop happens when the
invitation can no longer be honoured: the project is gone, its issuer is no
longer an admin, or the invitee is not a known person.

Every change to a governed project is journaled with the person who made it.
`project create` records no creator and no journal entry for an open project, so
the first `project add` by the local person is the first recorded change.

When an organisation leaves a project, its connections are detached from the
project. The project, its repositories, its elements and the memory roots of its
sessions stay where they are. The last admin cannot leave the project.

## Current limits

- Memory roots carry the project identifier next to the name, but the external
  memory plugin still keys its knowledge by the name. Renaming a project or
  moving its memory needs a copy that the plugin must agree to.
- The memory orchestrator observes every turn of a session, not only the
  explicit `memory record` writes, so memory is not limited to what a session
  writes on purpose.
- The local person removes, pauses, resumes and runs any schedule, even one in a
  governed project where it holds no membership, as the operator of the machine.
- The command that runs a schedule checks the creator before the state lock is
  taken. The firing path checks the creator again under the lock, so a role
  lowered in between stops the firing, but the command may already have reported
  that the run started.
