# MCP servers

The daemon keeps a registry of the MCP servers its sessions use. The registry is the only source: a session no longer reads a `mcp.json` file of its agent, and the configuration files of each provider are generated from the registry when the session is provisioned. Each entry has a name, a transport, a command or a URL, arguments, the names of its environment variables, an origin, a state, and the journal line of its last failed start. The registry lives in the daemon's state, next to the hosts.

## Commands

```
herrscher mcp add <name> --command <cmd> [--args '["-y","pkg"]'] [--env '{"KEY":"value"}']
herrscher mcp add <name> --url <url> [--transport http|sse]
herrscher mcp list
herrscher mcp restart <name>
herrscher mcp remove <name>
herrscher mcp enable <name> [--agent <agent> | --session <session> | --default]
herrscher mcp disable <name> [--agent <agent> | --session <session> | --default]
herrscher mcp import --from <file>
```

- `add` takes exactly one of `--command` (transport `stdio`) or `--url` (transport `http` by default, `sse` on request). Any other transport is refused: the registry knows `stdio`, `http` and `sse` only.
- A server name is 1 to 32 letters, digits, dashes or underscores, the first one a letter or a digit. A name with a dot, a space or a slash is refused, because the name is part of the vault entry names of its variables.
- An environment variable name is not empty, holds no `=`, no NUL and no line break, and gives a vault entry name the vault accepts once joined to the server name. A value shorter than four characters is refused: it would spoil the journal without protecting anything.
- `list` shows each server with its state: `to connect`, `connected`, `failed` or `disabled`, then its command and arguments or its URL, then where it came from (`added by hand` or `imported from <file>`). A failed server also shows why its last start failed and the last line of its journal.
- `restart` starts a stdio server once, the same way `mcp weight --deep` does, and records whether it answered. A server it measures keeps its weight (tools, bytes and estimated tokens) in the registry, which `list` shows; the read-only `mcp weight` records nothing. The started process inherits only `PATH`, `HOME`, `LANG`, `LC_ALL`, `TMPDIR`, `USER` and `LOGNAME` from the daemon, plus the variables the server declares. A URL server cannot be started locally, so its restart records `failed` with the cause `not_stdio`. A disabled server cannot be restarted.
- `enable` and `disable` switch a server on or off for the whole registry. With one of `--agent <agent>`, `--session <session>` or `--default` (at most one), they change only that scope: the set of an agent, the cut of one session, or the set used by sessions without agent. A globally disabled server is in no provider configuration, and `list` shows it as disabled. See [Activation](#activation).
- `import` reads a Claude Code `.mcp.json` (or `~/.claude.json`), a Cursor `mcp.json`, or a Codex `config.toml` (a file whose name ends in `.toml`), and adds its servers to the registry. The file must be a regular file of at most 1 MiB, so a pipe, a device, a symbolic link or an oversized file is refused before it is read. A name already registered refuses the whole import, and the file is only read, never written.
- A file git tracks is refused, because a tracked `mcp.json` can name a command that runs at the next start. Read it, then run `mcp import --from <file> --trust-tracked` to accept it. The flag belongs to the owner, like the verb.
- `import` reads only the top-level `mcpServers` of `~/.claude.json`. The servers declared per project in that file are ignored, without a warning.

The writes (`add`, `remove`, `restart`, `import`, `enable`, `disable`) belong to the owner: the operator, a session agent and a steward cannot run them. A session's request for one of them is refused outright and never put to the approval desk. `mcp list` is open to the owner, the operator and the steward only: a session agent, a member and a viewer are refused it.

## Secrets

The environment variables of a server are write-only. `mcp add` and `mcp import` take their values, and the values go to the vault (see [secrets](secrets.md)) under the entry name `mcp.<server>.<NAME>`. The vault entries are written before the registry entry, and a registry that refuses the server takes its vault entries back. The registry keeps the names only, so `state.json` never holds a value. `mcp list` shows the names. The journal of a failed start is cut from the last 16 KiB the server wrote, every value is replaced by `***` in that window, and the result is cut to its last kilobyte, so no fragment of a value survives the cut. A value holding a line break is refused, since the journal works line by line. Errors never echo a value.

`--args` is not a secret channel: its arguments are stored in clear in `state.json` and shown by `mcp list`. A secret goes in `--env`, never in `--args`. The registry does not guess which arguments are secret.

`mcp remove` deletes the vault entries of the server. It drops the server from the registry first, then erases every `mcp.<server>.*` entry of the vault, even one the registry no longer names. If the erase fails, the server stays out of the registry and the error asks to run `mcp remove <server>` again; that retry succeeds as soon as it erases an entry, and fails as unknown only when neither the registry nor the vault holds the name. `restart` and the generation of the provider files read the values from the vault at the moment they are used. A registered server whose vault entry is gone fails closed, and so does every agent. The registry resolves all its servers before any provider file is written, so one missing entry blocks the provisioning of all the agents, not only of those that use that server. This is deliberate: a provider never runs with a partial set of servers. The error names the server and the variable, with the remedy `mcp remove <server>`, or adding the server again after the removal.

## Activation

A registered server reaches a session when three things agree: the server is enabled globally, the agent of the session keeps it, and the session does not cut it.

- The set of an agent is the servers it uses. `enable <server> --agent <agent>` adds the server to that set, and `disable --agent` removes it. An agent that has declared a set keeps exactly that set, even an empty one. An agent that never declared a set keeps nothing, so each server must be activated for each agent that uses it.
- A sub-agent whose own agent declares no set inherits the effective set of its parent session, including the parent's cut. A sub-agent whose agent declares a set uses its own set.
- `--default` changes the default set, used by every session without an agent. Such a session keeps the default set and nothing else.
- `disable <server> --session <session>` cuts the server for that session only; the agent's set stays as it is. `enable --session` lifts the cut. The provider files of the session are written again at once. If that write fails, the cut is reverted and the error names the session.
- `mcp remove` takes the server out of every agent set, out of the default set and out of every session cut.

Changing an agent's set or the default set rewrites the provider files of every running session whose kept servers change, the same way a session cut does. If one of those writes fails, the change is reverted, every changed session is written again under the reverted set, and the error names the session that failed.

A session without agent gets the same provider files as an agent session, but no approval hook and no permissions block. Its `.claude/settings.json` approves the servers of the last generation under `enabledMcpjsonServers`, and nothing else: a project server that was not generated stays unapproved, and a server added to the project later stays unapproved until a generation writes it again. An agent session gets the same approval. Nothing sets `enableAllProjectMcpServers`. A session created while the default set keeps no server writes nothing, since a new worktree holds no file Herrscher wrote. When a regeneration finds the default set empty, the provider files Herrscher wrote are removed, and so is their approval: the key goes, and the settings file goes with it when Herrscher created it and nothing else is left in it. On a remote host, the server list travels as JSON on the standard input of `worktree materialize --worktree <path> --mcp`, which regenerates the files on the far side. No local temporary file holds the list or its environment values, and an empty list clears the files. A removal refused for a file edited by hand or never written by Herrscher is reported as the other refusals are, and the file stays.

`mcp list` shows the weight of each server, the agents whose set holds it on an `agents:` line, and a `default:` line when the default set holds it.

## Provider configuration

When a session is provisioned, the registry's enabled servers are written to the worktree of the session, in three files:

| File | Provider | Transports |
|------|----------|------------|
| `.mcp.json` | Claude Code | `stdio`, `http`, `sse` |
| `.cursor/mcp.json` | Cursor | `stdio` as a command, `http` and `sse` as a URL |
| `.codex/config.toml` | Codex | `stdio` only |

- The files are owner-only (mode 0600) and excluded from git locally. Each one is written to a temporary file under `.herrscher/tmp/`, excluded from git with the rest of `.herrscher/`, then renamed over the old one, so a generation never leaves a half-written file. A generation that a cut interrupts can leave its temporary file there, and the next generation removes what is left in that directory.
- The files a git repository tracks in the worktree are never rewritten: the session is refused with a typed error that names the file and its remedy (the French catalog calls it « fichier suivi refusé »). No consent path exists yet, so a tracked file always refuses.
- Each generation records the hash of the content it is about to write as a pending footprint in `.herrscher/mcp-footprint.json`, next to the validated footprint of each file, before that file is renamed into place. Once the rename is done, the pending footprint becomes the validated one. A file on disk is accepted when it matches either footprint, so a generation that a cut interrupts between the two steps is not taken for a file edited by hand: the next generation accepts the previous file under its validated footprint, or the new file under its pending one. A write that fails leaves the validated footprint in place, and the file on disk still matches it. A file changed by hand since then is refused with its own error, instead of being overwritten. A provider file another program holds open, on Windows, cannot be replaced: the session is refused with a typed error that names the file and asks to close the provider, then start the session again. A file with no footprint, which Herrscher never wrote, is refused with another error that tells the operator to remove it or rename it. When a write fails, its pending footprint is retired at once, so the footprint file keeps only the validated footprints. A footprint file that is not in the `{validated, pending}` form, such as one written by an earlier version, or that holds any data after its object, is refused with an error that names it and asks to remove it: Herrscher does not migrate it, and removing it means every provider file it covered is then refused as foreign until it is removed or renamed.

The self tools (the `herrscher` MCP server declared in `.mcp.json`, `.cursor/mcp.json` and `.codex/config.toml`) record a footprint only for a file they create, or for a file that already has a footprint of Herrscher. In a file the operator wrote, they merge their entry without a footprint, so the next generation still refuses that file as foreign and leaves the operator's own entries intact. In a file Herrscher wrote, they first check that its content still matches its footprint: a file edited by hand is refused with the same error as a generation, and is not overwritten. A session launch does not stop on that refusal: the session starts without the `herrscher` entry in that file, the operator gets a warning that names the file and says how to get the registry back: launch does not rewrite the file, so the remedy is to delete it, then delete the session and create it again, which writes the file from the registry. The hand edits in the file are lost by that remedy. Herrscher warns and leaves the file as it is; it never repairs it silently.

The missing entry is kept in the daemon's memory and shown on the self tools line of `herrscher health` (the self tools check reads as degraded meanwhile). The entry of a session is dropped at the moment that session is deleted, so a session created again under the same name starts without one. A launch still running when its session is deleted writes no entry either: the entry is recorded only while the session is in memory, checked under the state lock. The session is followed by its incarnation, which a rename keeps and a new session under the same name does not share, so a rename that happens during a launch moves that launch's entry and warning to the new name. Renaming a session moves its entry to the new name, so the health line names the session under its current name. Both happen even when the state cannot be saved to disk: the session has already left the daemon's memory, and an error from the save is reported without restoring it. A later launch that writes the file without a hand edit clears the entry; a launch that fails for another reason keeps it. A daemon restart forgets every entry, so after a restart the health line shows the missing entry again only once the session is launched again. The footprint detects accidental edits only: a session can change both the file and the footprint, so it is not a security boundary.
- An agent whose backend is Codex refuses a server Codex cannot run, with a typed transport error. Any other agent gets a Codex file holding its `stdio` servers only, so a remote server never blocks a Claude or Cursor session.
- The values of the environment variables are written into these generated files, because a provider reads them from there. The files stay out of git (excluded, owner-only), and a tracked file is refused before anything is written, so no value reaches a file the repository owns.
- The MCP files of a remote session are never staged on the local host: the far side regenerates them from the server list, under the same refusals, and writes nothing when one fires.
- The agent's files of a remote worktree are checked where they live, before the staged files are extracted into it: the same refusals apply (tracked file, file edited by hand, file Herrscher never wrote), and when one fires nothing is extracted. Each extracted file goes through the same write as a provider file: it is written to a temporary file under `.herrscher/tmp/` and renamed over its target. A symbolic link planted in the worktree after the check is therefore refused or replaced, and the file it points to is never written through the link. Between the remote check and the extraction, an actor local to the host can still replace a provider file, as on a local session.
- Claude Code is not given a permission rule for each MCP server: the `mcp__<server>__*` entry is no longer written to `settings.json`, so Claude Code asks for confirmation before each call to an MCP tool.
- The approval in `.claude/settings.json` (`enabledMcpjsonServers`) is the exact list of servers the last generation wrote, so Claude Code starts those servers without asking. The owner's consent to `add` and `import` is the check before a server starts: nothing asks again per server, and a server missing from the generated list is never approved, whatever the project declares.
- For a session without agent, a generation merges `enabledMcpjsonServers` into an existing `.claude/settings.json` and keeps every other key. A settings file that is not a JSON object is refused with a typed error, and so is one that already sets `enabledMcpjsonServers` without a footprint of Herrscher: the key is never overwritten silently. The key is footprinted like a provider file, so a value edited by hand since the last generation is refused. A tracked `.claude/settings.json` is merged rather than refused, unlike the provider files: the change shows in git, so commit or revert it on purpose.
- An agent session still rewrites `.claude/settings.json` from the agent's own template, hooks and permissions included, as it always has. That is an exception to the merge above: the approval list is written there without a footprint, and a later generation rewrites the file as well.

## Not in this release

The following belong to the next changes under #406:

- the per-tool rule (Auto, Ask, Never) on the approvals;
- a consent path for the provider files the repository tracks;
- OAuth, the local relay, and the connection-required event.
