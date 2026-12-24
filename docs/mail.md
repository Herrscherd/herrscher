# Mail

Herrscher has no mail logic of its own. Mail is the `mail` family of
[connectors](plugins.md#connectors), provided by the
[herrscher-mail](https://github.com/Herrscherd/herrscher-mail) plugin, which
declares the operations, talks to the provider and keeps the messages. Herrscher
gives the family its verbs, its tools, its access rules, its journal and the
schedule of its sync.

## What works today

Gmail and Google Workspace accounts, read only, through the `gmail` kind. Each
connected account is one mailbox.

| Verb | Access | What it does |
|------|--------|--------------|
| `mail ls` | read | Lists the synced messages of a mailbox, or those of one label. |
| `mail read` | read | Shows one message: headers, text and the list of its attachments. |
| `mail labels` | read | Lists the labels of the mailbox. |

`mail draft` and `mail send` are declared so that their access is settled, but
they answer that they are not available yet.

## Sync without an agent

The daemon syncs each mailbox at the period the plugin declares, with no session
and no model involved. The verbs read the local copy only, so they answer without
the network. A failed pass never deletes a message: only a deletion confirmed by
Gmail, an exclusion or the storage cap of the plugin removes one.

Attachments are described by name, type and size. Their content is not
downloaded.

## Excluded domains

The `exclude` setting of a mailbox takes a comma-separated list of domains, such
as `bank.example, example.org`. An entry that is not a dotted domain name is
refused, and the mailbox stays unavailable until the setting is corrected. A
message whose sender or recipient, Bcc included, is under one of them is never
stored and no verb shows it, to a session or to you. Subdomains count. A domain
added later applies to the messages already stored: they are hidden at once and
removed from disk at the next pass.

The rules of the sync, of the storage and of the exclusions are detailed in the
README of the plugin.
