# Herrscher documentation

The [README](../README.md) is the startup page. These guides go deeper.

| Guide | What it covers |
|-------|----------------|
| [Install and run](install.md) | Building, the first session, starting work, sockets, the service. |
| [Sessions](sessions.md) | What a session gives you: durable state, memory, learning, skills, delegation. |
| [Remote sessions](remote.md) | Sessions that run on another machine, the trust model, plugins there. |
| [Security baseline](security.md) | The cryptographic choices herrscher enforces, what depends on OpenSSH, and the limits. |
| [Approvals](approvals.md) | Tool calls under policy, who may change approvals, the daemon that knows its callers. |
| [People](people.md) | Who the daemon acts for: the local person, linked identities, the roles of owner, operator, member and viewer. |
| [Observability](observability.md) | Following a session, health, usage, model routing. |
| [Context placement](context-placement.md) | Where each backend puts the injected context, the stable prefix and its switch. |
| [Context tokens](context.md) | What goes into a turn's context, how to measure it, and each switch that reduces it. |
| [GitHub connection](github.md) | Connecting the GitHub App, the token sources, status, logout, GitHub Enterprise. |
| [GitHub gateway study](github-gateway.md) | Feasibility of a GitHub gateway on the gateway port, what blocks it, and the order before building it. |
| [Plugins](plugins.md) | The compiled-in plugins, managing the set, languages. |
| [Architecture](architecture.md) | The layout of the code and where the project came from. |
| [Testing](testing.md) | The test suite, scenarios on the real binary, the remote paths. |
| [Service](service.md) | The native OS service: units, update, uninstall. |
| [Skills](skills.md) | Cross-backend skills: discovery, the menu, hot reload. |
| [Budgets](budgets.md) | Spend and token caps for sessions, and how a paused session resumes. |
| [Memory bench](memory-bench.md) | Measuring the memory settings against each other, under a hard spend ceiling. |
| [Self tools](self-tools.md) | The MCP server a session uses to read and configure its own daemon, and what it may change. |
| [MCP servers](mcp.md) | The daemon's registry of MCP servers: adding, listing, restarting, importing, and keeping their secrets write-only. |
| [Calendar](calendar.md) | The family calendar: what a session proposes (checked against the agenda), what you keep or ignore, invitations kept to you, and the agenda with the scheduled runs. |
| [Mail](mail.md) | The family mail: the verbs that read, sort, write and send, the access each one needs, the sync the daemon runs without an agent, and the domains no model ever reads. |
| [Drives](drives.md) | Google Drive, Dropbox, OneDrive, Proton Drive, S3 and R2 folders, the access of each agent, each write asked, the journal. |
| [Images](images.md) | A local bank of generated pictures: what the agents may read, store and rate, and the sorting they propose for you to apply. |
| [Client protocol](protocol.md) | The sockets, framing, replay, error codes and version a client that is not written in Go speaks, and where the schema lives. |
| [Environment variables](env.md) | Every variable the binary reads, its default, and who reads it. |
| [Secrets](secrets.md) | Where the secrets live, the `vault` verbs, the key file, and how to back up the vault and its key apart. |
| [Connections](connections.md) | The external accounts the daemon acts through, their owner, the default of each type, and the verbs that manage them. |
