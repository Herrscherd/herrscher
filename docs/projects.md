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
| `ecrire` | Launches sessions in the project, moves and resumes them, and writes to its memory. |
| `lire` | Sees the project, without launching anything. |

A member can be a person or an organisation. A session launched in a governed
project requires the `ecrire` or `admin` role; a `lire` member is refused before
any slot is reserved. A session that writes to the project's memory with
`memory record`, and a schedule created in the project with `schedule add`,
also require `ecrire`. The same role is required to remove, pause, resume or run
a schedule of the project. A schedule records the person who created it, and it
fires only while that person still writes every project it reaches: the project
it names and the project of its target session. Once their role drops, the
schedule stays in place but is not fired, and a warning is logged. A schedule
naming a project that does not exist is refused at creation, and never fires.
A schedule created before creators were recorded is attributed to the local
person when the state loads, so it keeps firing. Project verbs are refused to
sessions: only a person can run them.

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
has its own visibility: `private`, `project`, `org`, or `public-link`, which
gives a link carrying an opaque token. Repositories and memory start as
`project`; schedules and sessions start as `private`. Moving a `public-link`
element to another visibility revokes its link.

## Hosts

A project can declare the hosts it runs on. A session that asks for no host
takes the project's first declared host. A session that asks for a host missing
from that list is refused before any worktree is created, and that includes the
local host: a project that lives on another host refuses `local`. A session
moved to another host must land on a host the project declares. A project with
no declared host accepts any host, as before.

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

An invitation reuses the same add path as `project add`: accepting it records the
member and the journal entry exactly as a direct add would. An open project has
no members yet, so it cannot be invited to; the first `project add` by the local
person makes it governed.

Every change is journaled with the person who made it.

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
