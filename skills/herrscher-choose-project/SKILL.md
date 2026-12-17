---
name: herrscher-choose-project
description: Get a session that has no project yet attached to a project of its host, with `session open-project` run by the person. Use when the session's banner says "no project yet", when the user asks you to work on a project, or when a task needs a repository this session does not have.
---

# Choosing the project of a session

A session created without a project works in a neutral folder with no git
worktree and no repository checked out. Until it has a project it cannot edit
code, commit or open a pull request.

A session agent cannot attach itself: `session open-project` is refused when the
caller is the session's own principal. The person attaches it from their own shell.

## Steps

1. List the projects the host knows: `herrscher project list`.
2. Ask the person which project this session should work on, and which repository
   when the project holds several (`herrscher project show <project>`). Do not pick one yourself.
3. Give the person the exact command to run from their own shell:

   ```
   herrscher session open-project --name <session> --project <project> [--repo <repo>] [--base <ref>]
   ```

   `--repo` is required when the project has more than one repository. `--base`
   is the git ref the new worktree starts from; leave it out for the default.

## What happens

The daemon creates the worktree of the repository, moves the session into it, and
removes the neutral folder. It then restarts the agent and gives it the
conversation again, so the work resumes from where it stopped. The project change
is announced in the session's channel.

## When it is refused

- The session already has a project: use `herrscher session set-project` to move it
  to another project of the same repository, or open a new session.
- The project is governed and you are not a member with write access: ask the user.
- The project does not hold the named repository: check `herrscher project show`.
