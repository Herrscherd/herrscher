---
name: ui-apps
description: Draft a user's own interface app for the Herrscher desktop client, as the `herrscher ui apps` document, and hand it to the person to install from their own shell. Use when the user asks for a screen, panel, board or view inside Herrscher that they own, or asks to change or remove one.
---

# Herrscher user apps

A user app is a small interface declared by the person it belongs to. The desktop
client shows it next to the plugin interfaces, and only that person sees it. The
contract is the same as a plugin's `ui.json`: the host checks every declaration and
refuses what the contract refuses, so a refused app is never stored.

A session agent cannot install an app. Every `herrscher ui apps` verb is refused to
sessions, reads included. Your job is to draft the document, check it against the
rules below, and give the person the exact command to run from their own shell.

## Drafting

1. Write the document (see "The document" below) to a file in the working
   directory, for example `ui-app-chess.json`, so the person can review it.
2. Check the rules yourself: the id, the 32-app limit, the 128 KiB argument bound,
   every identifier beginning with the app id and a dot, every displayed text a
   catalog key, an `en` catalog present. No read-only verb validates a declaration
   today, so this check is yours, and the host has the final word.
3. Give the person the command, with the file's content inlined or the file read
   from disk:

       herrscher ui apps set --id chess --app "$(cat ui-app-chess.json)"

   The host validates the document when they run it and prints the refusal when
   the contract rejects it. Ask them to paste that refusal back if one happens, and
   fix the draft from it.

Do not run `set` or `delete` yourself, and do not try to reach the desktop client
through another verb: installing an app is the person's decision.

## Commands for the person

    herrscher ui apps list
    herrscher ui apps get --id <id>
    herrscher ui apps set --id <id> --app '<json>'
    herrscher ui apps set --id <id> --app '<json>' --if-revision <revision>
    herrscher ui apps delete --id <id>
    herrscher ui apps delete --id <id> --if-revision <revision>

## The document

The `--app` value is one JSON object with two keys:

    {
      "declaration": { ...a ui declaration... },
      "catalog": {
        "en": [ {"id": "<text id>", "other": "text"} ],
        "fr": [ {"id": "<text id>", "other": "texte"} ]
      }
    }

- `declaration` has the same shape as a plugin `ui.json` (`rail`, `views`,
  `settings`, `panels`, `menus`, `palette`, `status`, `notices`, `widgets`). Every
  identifier in it must begin with the app's id followed by a dot, for example
  `chess.board`.
- Every text shown by the app is a key of the catalog, never a literal string. The
  `catalog` object must hold an `en` entry; other languages are optional.
- Each catalog entry is an object with an `id` and its message: `other`, or the
  plural forms `zero`, `one`, `two`, `few`, `many`.

Example, a single widget:

    herrscher ui apps set --id chess --app '{"declaration":{"widgets":[{"id":"chess.board","title":"chess.board.title","root":{"type":"markdown","text":"chess.board.text"}}]},"catalog":{"en":[{"id":"chess.board.title","other":"Board"},{"id":"chess.board.text","other":"Nothing yet."}],"fr":[{"id":"chess.board.title","other":"Plateau"},{"id":"chess.board.text","other":"Rien pour l'"'"'instant."}]}}'

## Revisions

`get` prints the stored app with its revision, `{"revision": "...", "app": ...}`.
`set` and `delete` accept `--if-revision`: the write happens only when the stored app
still has that revision, otherwise the host refuses and writes nothing. When a write
is refused as stale, the person reads the app again, merges the change into the
draft, and retries with the new revision. Never retry with the old one.

`set` without `--if-revision` only creates an app. When an app with that identifier
already exists, the host refuses with "already has an app with this identifier" and
writes nothing. To replace an app, the person reads it with `get`, takes its revision,
and runs `set` with `--if-revision <revision>`. `list` marks each app with `served`:
`true` when the app is served in the interface, `false` when the host leaves it out
(it is no longer valid, or a plugin now has the same kind).

## Rules

- Draft an app only when the person asked for it. Confirm the id before a delete.
- The `--app` argument is one command-line argument, so the document must stay under
  128 KiB on Linux. The host refuses anything over 256 KiB.
- An app can read only the read-only verbs open to every interface; a refusal names
  the verb that is not. It cannot run actions in v1.
- A declaration that fails is not stored. Read the refusal, fix the draft, and hand
  it over again; do not work around the contract.
- Apps are per person. Another person's apps are never visible or changed from here.
