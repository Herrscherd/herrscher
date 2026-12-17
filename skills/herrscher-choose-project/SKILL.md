---
name: herrscher-choose-project
description: Attach a session that has no project yet to a project of its host, with `session open-project`. Use when the session's banner says "no project yet", when the user asks you to work on a project, or when a task needs a repository this session does not have.
---

# Choosing the project of a session

A session created without a project works in a neutral folder with no git
worktree and no repository checked out. Until it has a project it cannot edit
code, commit or open a pull request, so attach it before doing that work.

## Steps

1. List the projects the host knows: `herrscher project list`.
2. If the user has not named one, ask which project this session should work on.
   Do not pick one yourself.
3. Find the repository to use when the project holds several: `herrscher project show <project>`.
4. Attach the session:

   ```
   herrscher session open-project --name <session> --project <project> [--repo <repo>] [--base <ref>]
   ```

   `--repo` is required when the project has more than one repository. `--base`
   is the git ref the new worktree starts from; leave it out for the default.

## What happens

The daemon creates the worktree of the repository, moves the session into it, and
removes the neutral folder. It then restarts the agent and gives it the
conversation again, so keep working from where you left off. The project change
is announced in the session's channel.

## When it is refused

- The session already has a project: use `herrscher session set-project` to move it
  to another project of the same repository, or open a new session.
- The project is governed and you are not a member with write access: ask the user.
- The project does not hold the named repository: check `herrscher project show`.
