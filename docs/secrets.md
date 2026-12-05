# Secrets

The daemon keeps its secrets in one encrypted vault, read by the key proxy and by the MCP registry for the environment of its servers, and never printed back by any command.

## Where the secrets live

| What | Where |
|------|-------|
| The vault: every secret, encrypted | `vault.json` in the state directory |
| The vault key, when a system keyring answers | the keyring, service `herrscher`, account `vault-<id>` |
| The vault key, when no keyring answers | `vault.key` in the state directory, mode 0600 |
| The state directory | `$HERRSCHER_STATE_DIR`, or the directory of `config.json` by default |
| The access and refresh tokens of an OAuth connector instance | one vault entry, `oauth.<family>.<instance>`, of type `oauth_token`, written with both tokens together |

The account `<id>` is derived from the path of the state directory once its symbolic links are resolved, so two daemons with different state directories never share a key, and a link to the same directory keeps its account. `vault set`, `vault rotate` and `vault list` tell where the key lives. `vault list` also tells where the key is expected when it is missing, so the owner knows which account or file to restore.

Moving the state directory changes the account, because the account comes from the path. After a move, `vault list` reports the account the daemon now expects, and the key must be restored under that account (or copied to `vault.key` in the new directory). The old account stays in the keyring until someone removes it.

The key goes to the system keyring when one answers: Secret Service on Linux, the Keychain on macOS, Credential Manager on Windows. When none answers (a Linux server with no Secret Service, a systemd unit with no D-Bus session, a platform without a keyring), the key goes to the key file instead. A keyring that does not answer within 5 seconds, for instance a locked collection waiting for a prompt, counts as one that answers nothing: the key file is used and `vault` says why. A keyring that has not answered stays out until the stalled call answers; if that call never answers, it stays out until the daemon restarts. Every `vault` command says so while it is out.

The daemon reads the keyring and the key file, and uses the key that opens the entries. A key left stale by an interrupted write, in either place, therefore never wins over the key that opens the vault. After a keyring write times out, the same operation writes nothing more to the keyring, so the next start finds the key that opens the vault wherever it is.

The vault holds every secret the daemon keeps. Each entry has a type that says what it is:

| Type | Entry name | What it holds | Written by |
|------|------------|---------------|------------|
| `api_key` (or any type you choose) | the name you give, such as `anthropic-main` | a provider key, read by the key proxy | `herrscher vault set` |
| `forge` | `forge.` and a digest of the forge host | the token of one forge host, with its refresh token and expiry, as JSON | `herrscher connect` |
| `env` | `env.` and the variable name, such as `env.DISCORD_BOT_TOKEN` | a secret variable of the daemon, put in its environment at start | `herrscher env set` |

`config.json` keeps only names: a key source with `"vault": "<name>"` names the entry the key proxy reads at start. A key value written in `config.json` is not read: the source needs a `vault` entry, and a source without one is left out with the usual warning. Store the key with `vault set` and name it.

`herrscher env set` writes a secret variable into the vault, and a plain setting into `herrscher.env`. A variable is a secret when its name holds `TOKEN`, `KEY`, `SECRET`, `PASSWORD`, `PASSWD`, `CREDENTIAL`, `AUTH`, `HEADERS`, `DSN`, `PAT`, `PASS` or `URL`: such a name is always a secret. Otherwise the timezone and locale names `TZ`, `LANG`, `LC_ALL`, `LC_CTYPE`, `LC_COLLATE`, `LC_MESSAGES`, `LC_MONETARY`, `LC_NUMERIC` and `LC_TIME`, and the names ending in `_ID` or `_CMD`, are not secrets; a name ending in `_BASE_URL` is not one either, unless its value carries a password (`user:password@` before the host) or a secret in its query string: a parameter named `token`, `access_token`, `api_key`, `apikey`, `key`, `secret`, `password`, `sig` or `signature`, in any letter case, with a value. A settings file that holds such a value is refused, and the refusal never shows the value. Names ending in `_CMD` are not classified at all: a command that holds a secret, such as `curl -u user:pass`, is not refused, so put that secret in the vault with `herrscher env set`, never in a command. A name under none of the prefixes `HERRSCHER_`, `MEMORY_`, `AGENT_`, `JEV_`, `OBSIDIAN_`, `OTEL_` and without a suffix such as `_MODEL` or `_DIR` is a secret too. Its value never prints: `env get` shows `(set, hidden)`.

The secret of a connector instance is a vault entry named `connector.<family>.<name>`, with the type `connector`, written by `herrscher <family> add` and forgotten by its removal.

## What is not in the vault

These stay in plain text files of the state directory, outside the vault. Nothing moves them there:

- the OAuth tokens and the Proton sessions of the drives, in `drives/rclone.conf` (0600), which the drive plugin reads and rewrites itself;
- the account profiles of the vendor tools (the Claude Code configuration directory, the Codex home, the Grok home), where each tool writes its own login. The daemon writes no secret into them, and it does not read them.

Copying the state directory copies these files with it. They are not in the vault, and nothing here moves them there.

## Backup copies

| File | Written by | Holds | Mode |
|------|------------|-------|------|
| `vault.json.bak` | `vault rotate`, before it changes anything | the vault, encrypted under the old key | 0600 |
| `vault.key.bak` | `vault rotate`, when the key is in the key file | the old vault key | 0600 |
| `config.json.bak` | `config set`, when `config.json` has comments | the previous `config.json`, which holds no key value (see below) | the mode of `config.json` |

`config set` and `config unset` refuse to write while `config.json` still holds a key value in a key source (a `key`, `key_env`, `key_file` or `key_cmd` field). The refusal names the provider, the key, the file and the command `herrscher vault set <name>`, and writes nothing. Store the key in the vault, name the entry with `vault`, delete the field by hand, then run `config set` again. So no backup, and no other file herrscher writes, ever holds a key value. The backup has the same permissions as `config.json`, and it is replaced atomically, so a hard link to the backup path is not written through.

## Writing the vault

The vault is write-only. A secret goes in and never comes out through a command, an event or a log.

```
printf %s "$KEY" | herrscher vault set anthropic-main --type api_key
herrscher vault set anthropic-main
herrscher vault rm anthropic-main
herrscher vault list
herrscher vault rotate
herrscher vault export --to age1pq1... --out vault-backup.age
```

- `vault set` reads the secret from standard input, so it never appears in the command line, the shell history or the process list. On a terminal it prompts with hidden input. The value is one line: it ends at the first line break, from a terminal or from a pipe, so a multi-line value cannot be stored and whatever follows the first line break is not read. A line longer than 64 KiB is refused, and the rest of that line is discarded.
- `vault set` creates the vault and its key on the first write. It replaces an entry with the same name.
- `vault set` refuses to create a key for a vault that already holds entries. A vault whose key is missing is restored from a backup, never regenerated.
- `vault list` prints where the key lives, then the name, the type and the last write of each entry. It never prints a value.
- `vault set`, `vault rm`, `vault rotate`, `vault list` and `vault export` hold `vault.lock` in the state directory while they read and write the vault, so two commands never interleave. A command that cannot take the lock within 10 seconds, because a write holds it, gives up with an error that says a write holds the lock. The 10 seconds count only the wait for the lock: once it is taken, the command runs to the end without a time limit.
- The vault verbs emit no event: `vault set`, `vault rm`, `vault rotate` and `vault list` publish nothing on the event stream, and `TestVaultVerbsNeverPrintTheSecret` enforces it. A new event on these verbs first needs a proof that it never holds the secret.
- `vault rotate` generates a new vault key and re-encrypts every entry under it. On a vault with no entry it refuses, since there is nothing to re-encrypt. To replace a secret's value, run `vault set` again with the new value.
- `vault export` is the only verb that writes values out, and only encrypted for the recipient named by `--to`. See [Export](#export).

Only the owner role may run `vault` verbs, export included. Operators, members, viewers, stewards and the agents of sessions cannot read, write, rotate or export the vault.

The key proxy reads its keys when the daemon starts, so restart the daemon after a value changes: `herrscher service restart`.

`herrscher env set NAME VALUE` writes a secret variable into the vault, and `herrscher env unset NAME` removes it. The daemon loads the vault's variables into its environment at each start, before the settings file. `herrscher connect` writes the forge token of the host into the vault, and `herrscher connect logout` removes it.

## Key

The key is 32 random bytes. It is not derived from a password, so there is no passphrase to remember, and nothing else protects it: whoever holds the key and the vault file can read every secret.

On Unix, the daemon refuses a key file readable or writable by anyone but its owner, and refuses a key that is not a regular file. On other systems that permission check is not made: keep the state directory in a place only its owner can read.

## Backup

Back up the vault file and the key apart, on two different media, so that losing one never gives the other:

1. Copy `vault.json` to the backup place.
2. Copy the key to another backup place, offline if possible:
   - key file: copy `vault.key`;
   - Linux keyring: `secret-tool lookup service herrscher username vault-<id>`, which prints the key in base64;
   - macOS Keychain: `security find-generic-password -s herrscher -a vault-<id> -w`, which prints the key in base64;
   - Windows Credential Manager: the generic credential named `herrscher:vault-<id>`, whose password is the key in base64.

The `<id>` is the account that `vault list` prints after the key location. When the key is missing, `vault list` and the verbs that need it print the account or file they expected, which is the place to restore the key to.

A vault file without its key yields nothing. A key without the vault file is useless. Restoring needs both: put the key back in the keyring (`printf %s "$KEY_BASE64" | secret-tool store --label herrscher service herrscher username vault-<id>` on Linux) or copy `vault.key` into the state directory, then copy `vault.json` back, before the daemon starts.

Moving the daemon to another machine means copying the state directory and restoring the key on the new machine. The state directory is `vault.json`, `config.json` and the rest of the directory, and copying it is enough when the key is in `vault.key`. When the key is in the keyring, take it out first:

1. Linux: `secret-tool lookup service herrscher username vault-<id>` prints the key in base64. On the new machine, `printf %s "$KEY_BASE64" | secret-tool store --label herrscher service herrscher username vault-<id>` stores it under the account that `vault list` prints there.
2. macOS: `security find-generic-password -s herrscher -a vault-<id> -w` prints the key in base64. This repository gives no command that stores it on the other side without putting the key on a command line, so the key is entered in Keychain Access.
3. Windows: this repository gives no command that reads the Credential Manager entry `herrscher:vault-<id>`. Export its password from the Credential Manager, in base64, by the means that system offers.

Then copy the state directory, start the daemon, and run `herrscher vault list` to check that the key is found under the account it expects.

## Export

`vault export` writes every entry, value included, to a file encrypted for one post-quantum recipient. The identity that decrypts it stays outside the daemon's machine:

```
age-keygen -pq -o identity.txt
herrscher vault export --to age1pq1... --out vault-backup.age
age -d -i identity.txt vault-backup.age
```

- The recipient is a post-quantum hybrid key, which starts with `age1pq1` (ML-KEM-768 with X25519, the `-pq` keys of age 1.3 and later). It may be typed in upper case, as bech32 allows, but a mix of cases is refused. A classic X25519 key (`age1...`) or an SSH key is refused before anything is written, with an error that says to create the key with `age-keygen -pq`.
- Without `--out`, the armored file goes to standard output. With `--out`, the command writes the file on the machine it runs on, not the daemon, which only returns the armored export: a remote owner gets the file where they run the command. The recipient is checked before anything else, and a path that exists, a symbolic link included, is refused before the daemon is asked. The file is then created with mode 0600 and never overwritten, and removed if its write fails.
- The armored export is bounded at 4 MiB. A vault whose export is larger is refused with an error before anything is sent, and no file is written.
- The export holds each entry's name, type, last write and value as versioned JSON (`"version": 1`). It never holds the vault key. The clear text is encrypted as it streams, one entry at a time, and never written to disk.
- The export is a copy of every secret: whoever holds the identity and the file reads them all. Keep the identity apart from the export, and off the machine that runs the daemon.
- Go cannot erase the values it holds in memory: the clear values stay there until the garbage collector reclaims them, as they do for the rest of the vault.
- Importing an export into another daemon is not part of this version: it comes with #397.

## Rotation

A rotation keeps a recoverable copy before it changes anything:

1. `vault.json` is copied to `vault.json.bak`. When the key is in the key file, `vault.key` is copied to `vault.key.bak`. When the key is in the keyring, no copy of the key is written to disk.
2. The new key is staged: in the keyring under `vault-<id>.new`, or in `vault.key.new`.
3. `vault.json` is rewritten under the new key.
4. The new key replaces the current one, and the staged key is removed.

If the daemon stops between steps 2 and 4, the next start finds the staged key opens every entry, uses it, and finishes the swap. Nothing is lost in that case.

The `.bak` copies open only with the key they were written under. Back up the key before a rotation if it lives in the keyring, because the old key is gone from the keyring once the rotation ends, when the keyring answers.

## Format

`vault.json` carries a format version. The daemon refuses a version it does not know. Each entry is encrypted with AES-256-GCM under the vault key, with a fresh random nonce on every write. The entry name, its type and its last write are authenticated with the value: a ciphertext copied under another name, or an entry whose type or time was edited, does not open.

## Where the daemon reads secrets from

The daemon reads secrets only from the vault. Nothing is migrated from an earlier version, and no earlier location is looked for. `forge-connections.json`, a connector family's `secrets.json`, a key value in `config.json` and a secret line in `herrscher.env` are not read. A secret line in `herrscher.env` is skipped, so it is not applied to the environment. A key source in `config.json` that has no vault entry is left out, with the usual warning about an ignored value. To give the daemon a secret, store it with the commands above.

Account profiles are not kept in the vault. An account profile is the directory a vendor's own tool uses as its home (the Claude Code configuration directory, the Codex home, the Grok home): the tool writes its login there, and herrscher keeps no secret in it. That directory stays where it is, as described above.
