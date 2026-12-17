---
name: herrscher-choose-project
description: Attach a session that has no project yet to the project its work needs, with `session open-project` run by the session itself. Use when the session's banner says "no project yet", when the request touches a project or a repository this session does not have, or when a task needs code this session cannot reach.
---

# Choosing the project of a session

A session created without a project works in a neutral folder with no git
worktree and no repository checked out. Until it has a project it cannot edit
code, commit or open a pull request.

Your session can attach itself to a project. Nobody has to run a command for you.

## Steps

1. Answer the request normally. If it does not touch a project or a repository,
   stop here.
2. If it does, list the projects you may choose from: `herrscher project list --json`.
   It shows only the projects the person behind this session can see, each with its
   `repos`.
3. Choose the project that matches the request. The request usually names it, or
   names the repository, which tells you the project.
4. Attach your session:

   ```
   herrscher session open-project --name <your session> --project <project> [--repo <repo>] [--base <ref>]
   ```

   `--repo` is required when the project holds several repositories: pick the one
   the request concerns. `--base` is the git ref the new worktree starts from; leave
   it out for the default.
5. Continue the work. The daemon restarts the agent in the new worktree and gives it
   the conversation again, so you resume where you stopped.

Ask the person one short question only when you are torn between several projects
and the choice changes the work. Never ask the person to run a command.

## What happens

The daemon creates the worktree of the repository, moves the session into it, and
removes the neutral folder. It then restarts the agent and gives it the
conversation again. The project change is announced in the session's channel.

## When it is refused

- The session already has a project: it stays where it is. Work in that project.
- The person behind the session has no write access to the project: say so in one
  sentence and continue with what you can do without it.
- The project does not hold the named repository: choose one of the `repos` shown
  by `herrscher project list --json`.
