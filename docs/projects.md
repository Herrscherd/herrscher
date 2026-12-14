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
any slot is reserved. Project verbs are refused to sessions: only a person can
run them.

## Visibility

| Visibility | Who sees the project beyond its members |
|------------|-----------------------------------------|
| `private` | Nobody but the admins. |
| `project` | All the members of the project. |
| `org` | The members of the organisations that hold it, and the direct members. |
| `public` | Anyone who asks. |

A private project appears neither in `project list` nor in `project show` for a
person who is not an admin.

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
| `project host-add <project> --host <host>` | Declares a host the project runs on. | Admin of the project |
| `project visibility <project> --visibility <visibility>` | Sets the visibility of the project. | Admin of the project |
| `project repo-add`, `project repo-remove` | Add or remove a repository. | Admin of the project, or the local person if the project is open |

Every change is journaled with the person who made it.

## Current limits

- Visibility is set for the whole project. There is no per-item visibility yet.
- A member joins a project only by a direct add from an admin. The invitation
  link is not implemented.
- A session that is moved, resumed or attached to a project needs the `ecrire`
  role on that project.
- Session lookups use the project identifier. Memory roots are not migrated yet:
  they are keyed by the project name, and moving them needs a copy that the
  external memory plugin must agree to.
