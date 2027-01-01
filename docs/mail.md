# Mail

Herrscher has no mail logic of its own. Mail is the `mail` family of
[connectors](plugins.md#connectors), provided by the
[herrscher-mail](https://github.com/Herrscherd/herrscher-mail) plugin, which
declares the operations, talks to the provider and keeps the messages. Herrscher
gives the family its verbs, its tools, its access rules, its journal and the
schedule of its sync.

## What works today

Two kinds of accounts. Each connected account is one mailbox.

- `gmail`: Gmail and Google Workspace. The sign-in asks Google for the
  `gmail.modify` scope.
- `imap`: an IMAP server over TLS or STARTTLS, such as Proton Mail Bridge. Read,
  starred and the moves to the inbox, the archive, the trash or spam are written on
  the server. It sends only when the `smtp_host` setting is given, over SMTP with the
  same user and password: without it, `mail send`, `mail schedule`, `mail cancel` and
  `mail resolve` are refused. Rules and labels work there too, and snooze
  when the server announces `UIDPLUS`; what depends on
  the server, such as labels kept as IMAP keywords, is detailed in the README of the
  plugin. A sent message is copied to
  the folder that the server marks `\Sent`; without that folder it still leaves, and
  you get a notice that its copy is missing. Follow-ups need that folder too, and a
  message sent from an alias is watched only when the `aliases` setting names that
  alias.

| Verb | Access | What it does |
|------|--------|--------------|
| `mail ls` | read | Lists the synced messages of a folder, a label or a rule. |
| `mail read` | read | Shows one message: headers, text, links and the list of its attachments. |
| `mail thread` | read | Shows the messages of one thread, with its summary and links. |
| `mail compare` | read | Compares an attachment with its previous version in the mailbox. |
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
| `mail slots` | write | Adds the free periods of a calendar to a draft. |
| `mail attach`, `mail detach` | write | Adds a file to a draft, as an attachment or as a drive link, or removes it. |
| `mail discard` | write | Deletes a draft. |
| `mail check` | read | Lists what looks wrong in a draft, and corrects nothing. |
| `mail send` | send | Queues a draft, which leaves 10 seconds later. |
| `mail schedule` | send | Queues a draft for a date. |
| `mail cancel` | send | Brings a queued or blocked message back to the drafts. |
| `mail outbox` | read | Lists the messages of the outbox with their state: queued, sending, blocked, uncertain, returning, unreadable, or sent during the last 24 hours. |
| `mail resolve` | admin | Settles a message whose departure got no clear answer. |
| `mail rules` | read | Lists the rules of the mailbox. |
| `mail rule-test` | read | Shows the messages a rule would match, and writes nothing. |
| `mail rule-set`, `mail rule-remove` | admin | Creates, edits or removes a rule. |
| `mail groups`, `mail group` | read | Lists the groups the rules filed messages in, or the messages of one group. |
| `mail group-remove` | admin | Removes a group; its messages stay in the mailbox. |
| `mail week` | read | Lists the messages each group received over a week. |
| `mail digests` | read | Lists the summaries of the threads. |
| `mail digest`, `mail digest-remove` | write | Writes or removes the summary of a thread. |
| `mail untriaged` | read | Lists the received messages of the inbox without a decision. |
| `mail triage` | write | Records whether a message needs a reply. |
| `mail to-reply` | read | Lists the messages that need a reply and have none, oldest first. |
| `mail day-write` | write | Writes the summary of a day. |
| `mail days` | read | Lists the summaries of the days. |
| `mail links` | read | Lists the links of the messages. |
| `mail link`, `mail unlink` | write | Links a message to a session, an issue, an event, a drive folder or a project, or removes the link. |
| `mail followups` | read | Lists the sent messages still without a reply, nearest due first. |
| `mail followup` | write | Sets the follow-up delay of a thread, or turns it off. |

No agent sends mail until you grant it `send` on the mailbox, a scheduled task
included. Setting or removing a rule, `mail group-remove` and `mail resolve` are
reserved to you.

A scheduled task runs with the access its agent holds when it fires, not the one it held
when you created the task. Take `send` back, and its next run sends nothing.

## Sync without an agent

The daemon syncs each mailbox at the period the plugin declares, with no session
and no model involved. The same pass sends the queued messages that are due,
brings the snoozed ones back and applies the rules to new messages. The read
verbs use the local copy only, so they answer without the network, except two:
`mail check` asks GitHub, GitLab or Codeberg whether a linked repository is
public, and `mail compare` reads the attachments from the mail server.

A failed pass never deletes a message: only a deletion confirmed by the server,
an exclusion or the storage cap of the plugin removes one. A message leaves once:
when Gmail or the SMTP server gives no clear answer it is marked uncertain, it is
never sent again on its own, and you get a notice.

Attachments of received messages are described by name, type and size. On an IMAP
message over 2 MiB, only the attachments that start within the first 2 MiB are
listed, and the size of one cut by that limit is partial. Their content is not
kept: `mail compare` reads it from the server when you ask, and writes nothing.

## Follow-ups

The `followup` setting of a mailbox, such as `3d` or `72h`, watches the latest
message you send to someone else in each thread, from the end of the first sync
pass that finds it set, or from the first change to a follow-up if that comes
sooner. A message sent before that moment is watched only when its thread has its
own delay and it is the latest send of that thread. When the delay passes without
a reply, you get a notice with the recipient and the subject. It is withdrawn
when the reply arrives. Nothing is ever sent to the recipient, and an empty
setting watches only the threads that have their own delay.

A bounce or an automatic reply does not count as a reply. A notice comes only
after a complete sync that started at or after the due time, so a mailbox that
cannot be read raises nothing. On a mailbox too large for one sync, a reply left
unread by that sync is not seen, and a notice can come for an answered message.

## Triage by an agent

The plugin calls no model. A [scheduled task](self-tools.md) runs the agent, which
reads `mail untriaged`, records a decision per message with `mail triage`, and writes
the summary of the day with `mail day-write`. Decisions and summaries stay on this
machine. `mail to-reply` then lists what you still owe an answer, and a message leaves
that list when the mailbox answers in its thread. The README of the plugin gives an
instruction to start from.

## Links

`mail link` ties a message to a session, an issue, an event, a drive folder or a
project. The link is a note kept on this machine: nothing is sent to the mail server
or to the target, and the plugin does not check that the target exists.

## What a rule can do

A rule applies once to each message that arrives after it was created. Its actions
star, mark, label, archive or trash the message, link it to a project
(`project:<name>`), file it in a group (`group:<name>`) or deposit its PDFs on a drive
(`file-pdf`). `mail week` lists what each group received over seven days,
at most 20 groups and 50 messages per group, without calling a model.

`file-pdf` deposits each PDF attachment in the folder that the [drive](drives.md) of the
`drive` setting offers with `--peer-folder`, and links the message to the file. Any
drive that offers a folder can receive them, and nothing is shared. A PDF
that the drive refuses before it leaves is tried again by the next pass. When the drive
gives no clear answer you get a notice naming the file, and it is never deposited again
on its own.

## A file sent as a drive link

`mail attach --as link` sends a link instead of the file. The `drive` setting of the
mailbox names the [drive](drives.md) connection that receives it, in the folder that
drive offers with `--peer-folder`. The file is deposited, and the recipients of To and
Cc get read access, only when the message leaves. If it does not leave, the access is
taken back. Only Google Drive can give that access.

## Free slots in a draft

`mail slots` reads the calendar connection named by the `calendar` setting of the
mailbox and adds its free periods to the body of a draft, one per line. It writes
nothing in the calendar and sends nothing. Each task or reminder of Herrscher blocks
one minute from its start, because only its start is known, so a slot can overlap one
that lasts longer.

## Excluded domains

The `exclude` setting of a mailbox takes a comma-separated list of domains, such
as `bank.example, example.org`. An entry that is not a dotted domain name is
refused, and the mailbox stays unavailable until the setting is corrected. A
message whose sender or recipient, Bcc included, is under one of them is never
stored and no verb shows it, to a session or to you. Subdomains count. A domain
added later applies to the messages already stored: they are hidden at once and
removed from disk at the next pass. A draft that names an excluded domain is
hidden and never leaves.

The rules of the sync, of the storage, of the follow-ups and of the exclusions are
detailed in the README of the plugin.
