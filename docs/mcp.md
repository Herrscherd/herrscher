# MCP servers

The daemon keeps a registry of the MCP servers its sessions use. The registry is the only source: a session no longer reads a `mcp.json` file of its agent, and the configuration files of each provider are generated from the registry when the session is provisioned. Each entry has a name, a transport, a command or a URL, arguments, the names of its environment variables, an origin, a state, and the journal line of its last failed start. The registry lives in the daemon's state, next to the hosts.

## Commands

```
herrscher mcp add <name> --command <cmd> [--args '["-y","pkg"]'] [--env '{"KEY":"value"}']
herrscher mcp add <name> --url <url> [--transport http|sse]
herrscher mcp list
herrscher mcp restart <name>
herrscher mcp remove <name>
herrscher mcp enable <name>
herrscher mcp disable <name>
herrscher mcp import --from <file>
```

- `add` takes exactly one of `--command` (transport `stdio`) or `--url` (transport `http` by default, `sse` on request). Any other transport is refused: the registry knows `stdio`, `http` and `sse` only.
- A server name is 1 to 32 letters, digits, dashes or underscores, the first one a letter or a digit. A name with a dot, a space or a slash is refused, because the name is part of the vault entry names of its variables.
- An environment variable name is not empty, holds no `=`, no NUL and no line break, and gives a vault entry name the vault accepts once joined to the server name. A value shorter than four characters is refused: it would spoil the journal without protecting anything.
- `list` shows each server with its state: `to connect`, `connected`, `failed` or `disabled`, then its command and arguments or its URL, then where it came from (`added by hand` or `imported from <file>`). A failed server also shows why its last start failed and the last line of its journal.
- `restart` starts a stdio server once, the same way `mcp weight --deep` does, and records whether it answered. The started process inherits only `PATH`, `HOME`, `LANG`, `LC_ALL`, `TMPDIR`, `USER` and `LOGNAME` from the daemon, plus the variables the server declares. A URL server cannot be started locally, so its restart records `failed` with the cause `not_stdio`. A disabled server cannot be restarted.
- `enable` and `disable` switch a server on or off. A disabled server is in no provider configuration, and `list` shows it as disabled.
- `import` reads a Claude Code `.mcp.json` (or `~/.claude.json`), a Cursor `mcp.json`, or a Codex `config.toml` (a file whose name ends in `.toml`), and adds its servers to the registry. The file must be a regular file of at most 1 MiB, so a pipe, a device or an oversized file is refused before it is read. A name already registered refuses the whole import, and the file is only read, never written.

Only the owner runs these verbs. The operator, a session agent and a steward are refused the writes (`add`, `remove`, `restart`, `import`, `enable`, `disable`), and they can still run `mcp list`.

## Secrets

The environment variables of a server are write-only. `mcp add` and `mcp import` take their values, and the values go to the vault (see [secrets](secrets.md)) under the entry name `mcp.<server>.<NAME>`. The registry keeps the names only, so `state.json` never holds a value. `mcp list` shows the names, and the journal of a failed start has every value replaced by `***`. Errors never echo a value.

`mcp remove` deletes the vault entries of the server. `restart` and the generation of the provider files read the values from the vault at the moment they are used.

## Provider configuration

When a session is provisioned, the registry's enabled servers are written to the worktree of the session, in three files:

| File | Provider | Transports |
|------|----------|------------|
| `.mcp.json` | Claude Code | `stdio`, `http`, `sse` |
| `.cursor/mcp.json` | Cursor | `stdio` as a command, `http` and `sse` as a URL |
| `.codex/config.toml` | Codex | `stdio` only |

- The files are owner-only (mode 0600) and excluded from git locally.
- The files a git repository tracks in the worktree are never rewritten: the session is refused with a typed error that names the file and its remedy (the French catalog calls it « fichier suivi refusé »). No consent path exists yet, so a tracked file always refuses.
- Each generation records the hash of what it wrote in `.herrscher/mcp-footprint.json`. A file changed by hand since then is refused with its own error, instead of being overwritten.
- An agent whose backend is Codex refuses a server Codex cannot run, with a typed transport error. Any other agent gets a Codex file holding its `stdio` servers only, so a remote server never blocks a Claude or Cursor session.
- The values of the environment variables are written into these generated files, because a provider reads them from there. The files stay out of git (excluded, owner-only), and a tracked file is refused before anything is written, so no value reaches a file the repository owns. Remote worktrees are staged from the daemon: the check on tracked files runs on the local worktree only.

## Not in this release

The following belong to the next changes under #406:

- activation per agent and per session, inheritance by sub-agents, and the default set for sessions without an agent;
- the weight of each server as a registry field;
- the per-tool rule (Auto, Ask, Never) on the approvals;
- a consent path for the provider files the repository tracks;
- OAuth, the local relay, and the connection-required event.
