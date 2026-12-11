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

