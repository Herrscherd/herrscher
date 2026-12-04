# Secrets

The daemon keeps its secrets in one encrypted vault, read only by the key proxy and never printed back by any command.

## Where the secrets live

| What | Where |
|------|-------|
| The vault: every secret, encrypted | `vault.json` in the state directory |
| The vault key | `vault.key` in the state directory, a separate file |
| The state directory | `$HERRSCHER_STATE_DIR`, or the directory of `config.json` by default |

The state directory is the one that holds `state.json` and `config.json`. The vault and its key sit next to them, so moving the daemon means copying that folder and the key file.

The vault holds the secret values. `config.json` keeps only names: a key source with `"vault": "<name>"` names the entry the key proxy reads at start.

## Writing the vault

The vault is write-only. A secret goes in and never comes out through a command, an event or a log.

```
herrscher vault set anthropic-main "$KEY" --type api_key
herrscher vault rm anthropic-main
herrscher vault list
herrscher vault rotate
```

- `vault set` creates the vault and its key on first use. It replaces an entry with the same name.
- `vault list` prints the name, the type and the last write of each entry. It never prints a value.
- `vault rotate` generates a new vault key and re-encrypts every entry under it. To replace a secret's value, run `vault set` again with the new value.

Only the owner role may run `vault` verbs. Agents, operators and the steward cannot read, write or rotate the vault from a session.

The key proxy reads its keys when the daemon starts, so restart the daemon after a value changes: `herrscher service restart`.

## Key file

The key file is 32 random bytes with mode 0600. The daemon refuses a key file readable or writable by anyone but its owner, and refuses a key that is not a regular file. The key is not derived from a password, so there is no passphrase to remember and nothing else protects it: whoever holds the key file and the vault file can read every secret.

The key lives in a file rather than in the system keyring. The keyring is not a dependency of this build, and a file lets the daemon run on a server with no desktop session.

## Backup

Save the vault file and the key file apart, on two different media, so that losing one never gives the other:

1. Copy `vault.json` to the backup place.
2. Copy `vault.key` to another backup place, offline if possible.

A vault file without its key yields nothing. A key without the vault file is useless. Restoring needs both, copied back into the state directory before the daemon starts.

A rotation rewrites `vault.json` and then replaces `vault.key`. If the daemon stops between those two steps, restore both files from the backup taken before the rotation.

## Format

`vault.json` carries a format version. The daemon refuses a version it does not know. Each entry is encrypted with AES-256-GCM under the vault key, with a fresh random nonce on every write. The entry name is authenticated with the value, so a ciphertext copied under another name does not open.

## Not in the vault yet

Forge tokens, account profiles, `herrscher.env` tokens and the drive credential files are still stored where they were. Their migration into the vault is a later step.
