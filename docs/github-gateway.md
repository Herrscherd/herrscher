# GitHub as a gateway: feasibility study

This study covers part D2 of issue #210: a GitHub gateway on the
`contracts.Gateway` port, where `Post` and `Reply` write issue comments and
`React` adds a reaction. It is a study only: no GitHub gateway is implemented.
The names below are those of the host code and of the `herrscher-contracts`
version pinned in `go.mod`.

## Verdict

A GitHub gateway is feasible on the current port for output, but it cannot be
enabled yet. One prerequisite blocks it, a host behaviour that the port does not
control:

1. **Automatic attachment (blocking).** A session created without a named
   gateway takes the host's default list, which holds every gateway the host
   built, as long as the home has a chat gateway. A registered GitHub gateway
   would therefore receive the final reply of each such session, and publish it
   without condition. The GitHub kind must be excluded from this default before
   any GitHub gateway is registered.
2. **The issue as the room (not blocking).** The host already resolves the
   channel per gateway kind: a session can hold one room for each of them. A
   session has to be bound to its issue explicitly. A session that takes the
   GitHub kind from its gateway list alone holds no room there, and the host
   falls back on the session channel, which is not an issue.
3. **Free-form reactions and chunk size (not blocking today).** `React` takes a
   free emoji string, and the host splits replies at a fixed size that is not a
   property of the gateway. Both are described below.

Recommendation: do not build the write gateway now. The input side opens
sessions from issues already, and an explicit command already writes on one (see
[github.md](github.md)). Open a separate issue for a write gateway once the
blocking prerequisite is settled.

## How a session reaches a gateway

The mechanism, as read in the host code:

- A new session takes its gateway list from the session life cycle
  (`core/internal/session/lifecycle/gateways.go`). When the request names no gateway, the
  list is the `DefaultGateways` of the host, which `kindsOf`
  (`core/host/serve.go`) derives from every built gateway. A home without a chat
  gateway takes none, and refuses a list. The list is stored in the session as
  `state.Session.Gateways`.
- A session reaches the gateways that `Session.BoundGateways()` returns:
  `boundGateways` (`core/host/serve.go`) filters the built gateways with it when
  the session starts, and the binding follows live when a room is followed,
  unfollowed or adopted. A session with an empty list reaches no gateway.
- `Audience.Emit` (`core/internal/session/audience/emit.go`) hands every event to
  a gateway that implements `RoutedEventSink` or `EventSink`. A gateway that
  implements neither gets the final replies only: `postReply`, in the same file,
  sends them with `Post`, in chunks of `postLimit`. The follow level of a room can
  filter the events, but nothing asks for an opt-in.

So a GitHub gateway receives every reply of a session that is bound to it, and
it becomes bound through the default list as soon as it is built. Excluding it
from that default is the first protection to add.

## Mapping onto the port

| Port element | GitHub call | Status |
|---|---|---|
| `Manifest` | none | Kind `github`. Declare `Reactions: true`, `Replies: false`, `SelectMenus: false`. |
| `Post(conv, text)` | `POST /repos/{owner}/{repo}/issues/{number}/comments` | Feasible for a session bound to its issue. The returned MessageID is the comment id. |
| `Reply(conv, replyTo, text)` | same as `Post`, quoting the replied-to body | Feasible but lossy: issue comments have no threads. Review threads have their own port (`ReplyToThread`). |
| `React(conv, msg, emoji)` | `POST .../issues/comments/{id}/reactions` | GitHub accepts a fixed set of names. The adapter must refuse any other value. The set is not sourced in this study. |
| `Unreact` (`contracts.ChannelReader`) | `DELETE` of the reaction | Same fixed set. Part of the reader, not of `Gateway`. |
| `Menu(conv, replyTo, prompt, opts)` | a comment listing the choices | Feasible as text. Declare `SelectMenus: false`. The answer comes back as a comment, through the reader. |
| `MenuRouter.RouteMenu` | none | Optional, implemented by the reader. Not implemented for GitHub. |
| `ChannelAdmin.Kind` (`contracts.ChannelAdmin`) | `GET` of the issue | Lets `session adopt-salon` check the issue before it binds a session to it. |
| file sending | none | Issue comments cannot attach files through the REST API. Declare no file sender. |
| input (`contracts.ChannelReader`) | `Read` on issue comments | Part of the reader port, not of `Gateway`. The host polls it for each room it shows (see below). |

The conversation id must name the repository and the issue number, for example
`owner/repo#123`. The port treats `Conversation.ID` as opaque, so the adapter
parses it and refuses anything else with a typed error. The refusal also covers
a session that holds no room on GitHub, since the host then passes the session
channel.

## How the host calls the gateway

- **Room.** `Audience.Conversation`
  (`core/internal/session/audience/audience.go`) returns the room the session
  holds for that gateway kind, then the session channel, then the default channel
  of the gateway. `session adopt-salon --name <session>
  --gateway github --salon owner/repo#123` binds a session to an existing room,
  once the adapter implements `ChannelAdmin`.
- **Replies.** The final replies go through `Post`, unless the gateway takes
  the events itself (see the mechanism above). `Gateway.React` is never called
  by the host: the only `React` the host calls is `contracts.TurnReactor`, which
  strips memory markers from a reply (`core/bridge/turn.go`). So the free-form
  emoji risk is theoretical today.
- **Input.** `Listener` (`core/internal/session/salon/reading.go`) calls
  `ChannelReader.Read` on the room of the session, from the last message read,
  every `pollInterval` (50 ms), and less often after a failed read. A new message
  becomes an input of the session, unless `AuthorBot` is true, the read ledger of
  the session has already settled it (`core/internal/session/readledger`), or
  `relayMention` takes it as a mention of a child session. `relayMention` looks
  only at messages with an `AuthorID`, so the reader must fill it. A gateway
  without a reader gives no input.
- **Approvals.** `core/internal/approval/approvalprompt` first tries
  `contracts.MenuRouter.RouteMenu` on the reader. When that fails, when the
  reader is not a router, or when the conversation has no id, it falls back to
  `contracts.Degrade(gateway).Menu`. The approval announcements (deadline,
  risk, subject) go only to the gateway when it implements
  `RoutedEventSink` or `EventSink`, never through `Menu`.
- **Chunks.** `postReply` splits the reply with `chunk`. The split counts runes,
  cuts at the last newline in the second half of the window, and otherwise cuts
  at the limit. The limit is the constant `postLimit`, which is 2000. It is not a
  property of the gateway.

## Gaps in the contract and the host

- **Automatic attachment.** See the mechanism above. Blocking prerequisite 1.
- **Reaction set.** `React` takes `emoji string`. The port does not say which
  values a gateway accepts. The GitHub adapter must refuse unknown values with
  a sentinel error, or the port must define the set.
- **Chunk size.** `postLimit` is a host constant. A GitHub comment has its
  own maximum, which this study does not source (see Not verified), so a reply
  may need a different split for GitHub.
- **Quota.** The gateway port has no notion of a request budget. Writes count
  against the same REST budget as the reads of the forge port, so they must
  share the `prwatch.Limit` that the forge watches of the host share. The port
  does not say so.
- **Reading the comments.** The host opens one session per issue, from a label
  or a mention, by polling (`core/internal/issuetrigger`) or by webhook
  (`core/internal/issuewebhook`), and for trusted authors only. The session does
  not receive the comments that follow: the forge ports write a comment on an
  issue but read none. A GitHub gateway can bring them with
  `ChannelReader.Read`, without a change to `herrscher-contracts`. Its reader has
  to answer from what it already holds between two requests, because the host
  asks every 50 ms.

## Risks

- **Public disclosure.** On a public repository, anything the agent writes is
  published to the world: source excerpts, file paths, approval prompts, and
  any secret the agent prints. Automatic output must never reach a GitHub
  conversation.
- **Self-trigger.** A trigger opens at most one session per issue, so a comment
  on an issue that has its session starts nothing today. A reader of the comments
  gets its own back: it must set `AuthorBot` on those of the App and of every
  other bot, which the host then skips.
- **Untrusted authors.** On a public repository anyone can comment, and the host
  takes the messages a reader returns from any author: the filter is up to the
  gateway. The host checks the rights of an author only before it passes a
  mention to a child session, and a mention it refuses can still become an input
  of the parent session. The reader must return only the comments of trusted
  authors, with the same rule as the triggers.
- **Prompt injection through output.** A reply or an approval prompt quotes
  untrusted text from the issue. Posting it back is harmless to the host, but it
  lets other readers treat the agent's words as an instruction.
- **Secondary rate limits.** GitHub throttles bursts of content creation
  separately from the primary budget. Writes must be serialized per
  conversation, with a delay between them.
- **Token.** Writes need `issues: write` on the App. The token stays in the
  host, as for every forge call.

## Proposed order before a write gateway

1. Exclude the GitHub kind from the default gateway list (`kindsOf`), so that no
   session reaches it without an explicit, per-repository configuration stored
   in its gateway list. This is a prerequisite: explicit configuration alone is
   not enough while the default list includes every built gateway.
2. Bind a session to its issue with `session adopt-salon`, and refuse the GitHub
   kind for a session that holds no room there, so that the session channel
   never stands in for an issue.
3. Output reaches GitHub only through an explicit host verb, decided by the
   approval policy like any other write. `session issue comment` is that verb
   today. The host does not post automatically to a GitHub conversation.
4. The GitHub adapter declares `Reactions: true`, accepts only the names GitHub
   defines, and refuses the others with a sentinel error.
5. The chunk limit becomes a property of the gateway, read by `postReply`.
6. Writes share the forge `Limit`, are serialized per conversation, and skip
   comments written by the App itself.

## Not verified

No code was run for this study. Every fact about the host and the contract
comes from reading the code. No fact about GitHub is sourced here. Each one must
be checked against its documentation before any adapter relies on it, starting
with the two values this study leaves open: the list of accepted reaction names,
and the maximum length of an issue comment.
