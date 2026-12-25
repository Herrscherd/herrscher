# Mail

Herrscher has no mail logic of its own. Mail is the `mail` family of
[connectors](plugins.md#connectors), provided by the
[herrscher-mail](https://github.com/Herrscherd/herrscher-mail) plugin, which
declares the operations, talks to the provider and keeps the messages. Herrscher
gives the family its verbs, its tools, its access rules, its journal and the
schedule of its sync.

## What works today

Gmail and Google Workspace accounts, through the `gmail` kind. Each connected
account is one mailbox. The sign-in asks Google for the `gmail.modify` scope.

| Verb | Access | What it does |
|------|--------|--------------|
| `mail ls` | read | Lists the synced messages of a folder, a label or a rule. |
| `mail read` | read | Shows one message: headers, text and the list of its attachments. |
| `mail search` | read | Searches the synced messages, without the network. |
| `mail folders` | read | Counts the messages and the unread ones of each folder. |
| `mail labels` | read | Lists the labels of the mailbox. |
| `mail aliases` | read | Lists the addresses the mailbox can send from. |
| `mail mark` | write | Marks messages read, unread, starred or unstarred. |
| `mail label` | write | Adds or removes an existing label. |
| `mail move` | write | Moves messages to the inbox, the archive, the trash or spam. |
| `mail snooze` | write | Takes messages out of the inbox until a date. |
| `mail drafts` | read | Lists the drafts, which stay on this machine. |
| `mail draft-read` | read | Shows one draft. |
| `mail draft` | write | Creates or edits a draft, or a reply to a message. |
| `mail attach`, `mail detach` | write | Adds a file to a draft, or removes it. |
| `mail discard` | write | Deletes a draft. |
| `mail check` | read | Lists what looks wrong in a draft, and corrects nothing. |
| `mail send` | send | Queues a draft, which leaves 10 seconds later. |
| `mail schedule` | send | Queues a draft for a date. |
| `mail cancel` | send | Brings a queued or blocked message back to the drafts. |
| `mail outbox` | read | Lists the messages that are queued, leaving, blocked or uncertain. |
| `mail resolve` | admin | Settles a message whose departure got no clear answer. |
| `mail rules` | read | Lists the rules of the mailbox. |
| `mail rule-test` | read | Shows the messages a rule would match, and writes nothing. |
| `mail rule-set`, `mail rule-remove` | admin | Creates, edits or removes a rule. |

No agent sends mail until you grant it `send` on the mailbox, a scheduled task
included. Rules and `mail resolve` are reserved to you.

## Sync without an agent

The daemon syncs each mailbox at the period the plugin declares, with no session
and no model involved. The same pass sends the queued messages that are due,
brings the snoozed ones back and applies the rules to new messages. The read
verbs use the local copy only, so they answer without the network, except
`mail check`, which asks GitHub, GitLab or Codeberg whether a linked repository
is public.

A failed pass never deletes a message: only a deletion confirmed by Gmail, an
exclusion or the storage cap of the plugin removes one. A message leaves once:
when Gmail gives no clear answer it is marked uncertain, it is never sent again
on its own, and you get a notice.

Attachments of received messages are described by name, type and size. Their
content is not downloaded.

## Excluded domains

The `exclude` setting of a mailbox takes a comma-separated list of domains, such
as `bank.example, example.org`. An entry that is not a dotted domain name is
refused, and the mailbox stays unavailable until the setting is corrected. A
message whose sender or recipient, Bcc included, is under one of them is never
stored and no verb shows it, to a session or to you. Subdomains count. A domain
added later applies to the messages already stored: they are hidden at once and
removed from disk at the next pass. A draft that names an excluded domain is
hidden and never leaves.

The rules of the sync, of the storage and of the exclusions are detailed in the
README of the plugin.
