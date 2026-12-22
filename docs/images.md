# Images

The `images` family of [connectors](plugins.md#connectors) reaches a local bank
of pictures, with how each one was generated. It is provided by the
[herrscher-imagebank](https://github.com/Herrscherd/herrscher-imagebank) plugin,
which talks to [imagebank](https://github.com/Akayashuu/imagebank) over a Unix
socket. herrscher gives the family its verbs, its [self tools](self-tools.md),
its access rules, its proposals and its journal.

## Connecting a bank

The bank runs on the machine of the daemon, under the same account, because its
socket is open to its owner only. `imagebank` is its own program, installed apart
from herrscher:

```sh
imagebank serve
herrscher images add sprites --kind imagebank --agents write
```

`--socket <path>` names another socket, for a second bank for instance, and
`--owner <name>` sets the name the history of the bank gives your own changes.
There is no secret to enter.

## What a session may do

| Verb | Access | What it does |
|------|--------|--------------|
| `images overview` | read | Counts the images by lot, verdict and generator. |
| `images search` | read | Lists the images that match the filters. |
| `images show --entry <id>` | read | One image, how it was made, its history and its neighbours. |
| `images content --hash <hash>` | read | The bytes of an image in base64, for a screen. |
| `images fetch --hash <hash> --to <file>` | read | Writes an image to a file of the worktree of the session, so that an agent can look at it. |
| `images annotate` | write, asks you | Changes the verdict, the rating, the note or a tag of an image. |
| `images store` | write, asks you | Adds a local file to a lot. |
| `images propose-triage` | write | Leaves the sorting of a lot for you to decide: a verdict, a reason and tags for many images. It writes nothing to the bank. |

herrscher asks for your approval before each `images annotate` and each
`images store` of a session. `images triage`, which writes a sorting at once, is
yours alone: a session goes through `images propose-triage`.

`--folders` narrows the writes to the lots it names, written
`project/collection`, or to every lot of a project when it names the project
alone. It does not narrow the reads: an agent that may read a
bank reads all of it. Keep the images an agent must not see in a second bank.

## Sorting a lot

A session looks at the images of a lot, then runs `images propose-triage`. The
sorting waits with the [proposals](calendar.md#proposals) of the family:
`images proposals` lists them, `images keep <id>` applies one as you and
`images ignore <id>` drops it. The Images screen of the desktop client shows the
sorting on the images themselves, lets you correct each verdict, and applies it
under the name of the session that made it, with `images triage --author`. Only
you give that parameter: herrscher refuses it from a session, in a call as in a
proposal, so no session signs a sorting with the name of another.

The bank has no transaction over several images. A sorting it stops halfway says
how many images were written, and applying it again is safe. A note already on an
image is never replaced.
