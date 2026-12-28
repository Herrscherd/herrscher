# Architecture

Hexagonal.
[herrscher-contracts](https://github.com/Herrscherd/herrscher-contracts) is the
authority: it declares the ports and the neutral types, with zero platform
mechanics. Every dependency arrow points inward at it. The agnostic domain
(`core`) depends on no edge, the edges depend on no core, and only the host's
wiring file ever sees two concrete types at once.

A purity test (`TestTheHostNamesNoPluginOrVendor`, in `purity_test.go`) reads the
whole module and fails the build when a file other than `plugins.go` imports a
plugin module, or when an identifier, a string, a comment, a catalogue or test
data names a plugin or a vendor. Its exemptions are whole identifiers, exact
texts, files or folders, each with its reason, and one that no longer matches anything fails too.

## Layers and domains

Every production package has one place, declared in `internal/layering/table_test.go`:

| Layer | Holds | May import |
|---|---|---|
| common | pieces with no domain of their own | common |
| domain | one bounded context (`worktree`, `mcp`, `device`, ...) and its rules | common, its own context |
| commands | the commands of one context: they read arguments, ask the domain and render its answer | common, the domain of its context |
| storage | the state store | common, domain, storage |
| assembly | `core/host` and the few packages beside it, which build the domains and wire them | everything except edge and tooling |
| edge | the binary and `manage` | everything except tooling |
| tooling | test support and checkers | everything |

A domain must not import another domain or the store. It declares the port it needs
in its own words, and the host gives it the implementation. It never imports its
own commands either: what a command refuses or renders is decided in the domain,
and only put into words by the command.

### How a domain is laid out

- A new domain lives in `core/internal/<domain>`. One that the binary or `manage`
  uses is public, in `core/<domain>`, since neither can import an internal package
  of `core`.
- Its commands live in a `<domain>cmd` package below it. They take everything they
  need at creation, in a `Needs` struct, and give back their part of the command
  tree. No package registers itself in an `init`, and nothing is set later.
- What a domain asks of the store is written once in `core/internal/state/<name>view`,
  which turns the stored records into the words of the domain.
- Its tests move with it, and the fakes several packages share live in
  `core/internal/testsupport` or in a `<name>test` package.

### The assembly

`core/host` builds the domains, gives each one its ports and mounts their commands.
A rule that decides something for a person, a session or a gateway belongs to a
domain, and the host only hands over what the rule reads. What the daemon shares with
another process of the same binary sits beside it, so that this process does not
import the host for it:

| Package | Holds |
|---|---|
| `core/agentlaunch` | how the backend of a session or of a one-shot turn is chosen and started |
| `core/agenttools` | what the agent CLI runs of herrscher: the MCP server of its worktree, and the hooks, headers, relay and worktree orders it calls |
| `core/daemonclient` | which daemon serves a state file, and how to hand it a command |
| `core/operatorterminal` | what the terminal of the operator runs without a daemon: connectors, accounts, setup |
| `core/errortext` | the words of an error for the person who reads it |
| `core/internal/commandregistry` | the command registry, whose help names every value a parameter accepts |
| `core/internal/usagefeed` | the accounts, limits and session facts the usage reports read |

Where the daemon keeps its files is said once, in `core/statedir`, a common package.

### The boundary test

`internal/layering` reads the imports of the production files and fails when a
package breaks its row, has no place, or is placed but no longer exists. No
dependency breaks a rule today: the list in `exemptions_test.go` is empty. An entry
added there names the change that removes it, and one that matches nothing fails
too. The test does not read `tools/`, `e2e/`, `testdata`, hidden
directories and nested modules, and production code that imports one of them is refused.

## A plugin brings all of its own code

This rule is mandatory for every change, in herrscher and in
herrscher-contracts.

- A plugin adds no code of its own to herrscher: no logic, no setting, no
  validation of its settings, no message key, no error text, no test fake that
  only it uses. Everything specific to a plugin lives in its own module.
- herrscher only gains generic mechanisms that serve every plugin of a
  category the same way, and its diff never names a plugin or the domain of
  one (`mail`, `calendar`, `drive`, a platform name).
- herrscher-contracts knows no capability type. It declares the ports and a
  generic API to do things (register, resolve, call, notify, withdraw), never
  the types of what a capability does. A plugin that publishes types for
  another plugin to use does it in a public package of its own module.
- One plugin reaches another only through the host's generic resolver, under
  the grants the operator declared, never by importing its implementation.

A change that needs a plugin-specific line in herrscher or in contracts is the
sign that a generic mechanism is missing: add that mechanism, then put the
plugin's part in its module.

## A note on history

The platform grew out of a Go monolith that bridged Discord to a local Claude.
Herrscher is that monolith decomposed along its natural seams (channel, model,
domain) so each can evolve independently. The contract shapes were chosen
deliberately to make the eventual transport change, in-process to NATS/gRPC, a
detail rather than a rewrite.

