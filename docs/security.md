# Security baseline

Herrscher chooses cryptographic algorithms in four places: the TLS listeners and clients of the device and tailnet
routes, the ssh connections it opens to remote hosts, the certificates of its own authority, and the host keys it
pins. This page says which choices herrscher enforces itself, which depend on the OpenSSH installed on the machine,
and which stay outside what herrscher can control.

## What herrscher enforces

| Area | Rule | Where it lives |
|------|------|----------------|
| TLS version | TLS 1.3 only, on every listener and every client | `core/internal/tlspolicy`, the one base all TLS configurations start from |
| TLS key exchange | `X25519MLKEM768` preferred, `X25519` as the fallback | the same base |
| Device authority | ECDSA P-384, certificates signed with SHA-384 | `core/internal/devices` |
| Authority from before | an authority on P-256 is refused with an error that asks for its files to be deleted, so it is generated again on P-384 | `core/internal/devices` |
| ssh key exchange | `mlkem768x25519-sha256,sntrup761x25519-sha512` on OpenSSH 9.9 and later, `sntrup761x25519-sha512` on 9.0 to 9.8 | `core/internal/runner`, on every `ssh`, `scp` and host key scan |
| ssh host and login keys | `ssh-ed25519,rsa-sha2-512` only, which leaves out `ssh-rsa` (SHA-1) and the ECDSA keys | `core/internal/runner`, the same calls |
| RSA host key size | an RSA host key under 3072 bits is refused when `host add` learns it | `core/internal/runner` and `core/host` |

The version-dependent rules refuse instead of falling back: an old ssh and an old authority both stop with a typed
error that names the fix.

## What depends on the system

OpenSSH decides the ssh key exchange, so the version of the `ssh` binary on the machine that runs herrscher matters:

- OpenSSH 9.9 and later offer the hybrid `mlkem768x25519-sha256` first, then `sntrup761x25519-sha512`.
- OpenSSH 9.0 to 9.8 offer `sntrup761x25519-sha512` only, since they do not know the ML-KEM exchange.
- OpenSSH older than 9.0 is refused: herrscher does not connect with it.
- An `ssh` that prints no OpenSSH version, such as a client from another project, is refused for the same reason: its
  algorithms cannot be chosen.

The remote end matters too. Its sshd must accept one of the key exchanges above, which every OpenSSH from 9.0 does,
and must present a host key of type `ssh-ed25519` or an RSA key of at least 3072 bits. A host whose sshd only offers
an ECDSA host key cannot be added until it offers one of those two.

The TLS key exchange `X25519MLKEM768` comes from the Go standard library the herrscher binary is built with, so a
binary built with an older Go does not offer it.

The options herrscher passes to `ssh` take precedence over `~/.ssh/config` for its own connections, so a personal
configuration cannot re-enable a weaker algorithm there.

## Fingerprints and signatures

- The authority and the server certificate are ECDSA P-384 keys. Go signs a P-384 certificate with SHA-384, and a test
  checks it.
- Host key fingerprints keep the `SHA256:` format that `ssh-keygen -lf` prints. Operators compare these values by hand
  against that output, and a different digest would break the comparison.

## Limits

- TLS 1.3 cipher suites: Go does not let a program remove AES-128-GCM from the TLS 1.3 negotiation, so it remains
  negotiable beside AES-256-GCM and ChaCha20-Poly1305. herrscher does not enforce AES-256-GCM.
- WireGuard is out of scope. The daemon opens no tunnel of its own. Discovery goes through the existing tailnet, which
  has no pre-shared key that herrscher could pin.
- The encrypted export of the vault with a post-quantum `age` recipient (`age -pq`) is not part of this baseline. It
  comes with the vault itself.
- The ssh algorithm options cover herrscher's own connections. Other tools that run ssh, and `git` when it is pointed
  at ssh by the user, keep whatever their own configuration says.
