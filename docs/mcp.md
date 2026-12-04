# MCP servers

The daemon keeps a registry of the MCP servers a session can use. Each entry has a name, a transport, a command or a URL, a state, and the last failed start's journal line. The registry lives in the daemon's state, next to the hosts.

## Commands

```
herrscher mcp add <name> --command <cmd> [--args '["-y","pkg"]'] [--env '{"KEY":"value"}']
herrscher mcp add <name> --url <url> [--transport http|sse]
herrscher mcp list
herrscher mcp restart <name>
herrscher mcp remove <name>
herrscher mcp import --from <file>
```

- `add` takes exactly one of `--command` (transport `stdio`) or `--url` (transport `http` by default, `sse` on request). Any other transport is refused: the registry knows `stdio`, `http` and `sse` only.
- `list` shows each server with its state: `to connect`, `connected` or `failed`. A failed server also shows why its last start failed and the last line of its journal.
- `restart` starts a stdio server once, the same way `mcp weight --deep` does, and records whether it answered. A URL server cannot be started locally, so its restart records `failed` with the cause `not_stdio`.
- `import` reads a Claude Code `.mcp.json` (or `~/.claude.json`), a Cursor `mcp.json`, or a Codex `config.toml` (a file whose name ends in `.toml`), and adds its servers to the registry. A name already registered refuses the whole import, and the file is only read, never written.

Only the owner runs these verbs. The operator, a session agent and a steward are refused the writes (`add`, `remove`, `restart`, `import`), and they can still run `mcp list`.

## Secrets

The environment variables of a server are write-only. `mcp add` takes them as a JSON object, `mcp list` and `mcp import` show their names only, and the journal of a failed start has every value replaced by `***`. Errors never echo the value either.

The values are stored in the daemon's state file, which is not encrypted yet. Moving them to the daemon's secret store (#391) is the planned next step.

## Not in this release

The registry does not yet write the configuration files of Claude Code, Codex and Cursor from its content, so a session still reads the `mcp.json` of its agent. The following are planned for the next changes under #406:

- generation of each provider's config from the registry, with the fingerprint check on hand-edited files and the consent for files the repository tracks;
- activation per agent and per session, inheritance by sub-agents, and the default set for sessions without an agent;
- the weight of each server as a registry field;
- the per-tool rule (Auto, Ask, Never) on the approvals;
- OAuth, and the local relay for providers that need it.
