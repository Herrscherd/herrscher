# Security baseline

Herrscher chooses cryptographic algorithms in four places: the TLS listeners and clients of the device and tailnet
routes and of its outbound requests, the ssh connections it opens to remote hosts, the certificates of its own device
authority, and the host keys it pins. This page says which choices herrscher enforces itself, which depend on the
OpenSSH installed on the machine, and which stay outside what herrscher can control.

## What herrscher enforces

| Area | Rule | Where it lives |
|------|------|----------------|
| TLS version | TLS 1.3 only, on every listener and every client | `core/internal/tlspolicy`, the policies every TLS configuration starts from |
| TLS key exchange between herrscher processes | `X25519MLKEM768` only, with no `X25519` fallback: a client that offers only `X25519` is refused by a herrscher listener | `tlspolicy.Herrscher` |
| TLS key exchange with third-party services | `X25519MLKEM768` preferred, `X25519` as the fallback for servers that do not speak ML-KEM yet | `tlspolicy.ThirdParty` |
| TLS links between herrscher processes | the device listener, the device pairing, renewal and the tailnet probe | `core/host`, `core/discovery` |
| TLS clients of third-party services | the key proxy to the model providers, the attachment and price downloads, the forge sign-in flow and the OTLP exporter | `core/keyproxy`, `core/bridge`, `core/usage`, `core/internal/oauthflow`, `core/otelexport` |
| Device authority | ECDSA P-384, certificates signed with SHA-384 | `core/internal/devices` |
| Authority from before | an authority on P-256 with no paired device is replaced by a P-384 one at start, and the log says so. With paired devices it is refused with an error that gives the order to follow: revoke the paired devices, restart, which replaces the authority, then pair the devices again | `core/internal/devices`, [remote](remote.md) |
| ssh key exchange | `mlkem768x25519-sha256,sntrup761x25519-sha512` on OpenSSH 9.9 and later, `sntrup761x25519-sha512@openssh.com` on 8.5 to 9.8 | `core/internal/runner`, on every `ssh`, `scp` and host key scan |
| ssh host and login keys | `ssh-ed25519,rsa-sha2-512` only, which leaves out `ssh-rsa` (SHA-1) and the ECDSA keys | `core/internal/runner`, the same calls |
| RSA host key size | an RSA host key under 3072 bits is refused when `host add` learns it | `core/internal/runner` and `core/host` |

The version-dependent rules refuse instead of falling back: an old ssh stops with a typed error that names the fix, and
an authority on P-256 stops with an error that names the fix when devices are paired to it.

## What depends on the system

OpenSSH decides the ssh key exchange, so the version of the `ssh` binary on the machine that runs herrscher matters.
herrscher reads the version from the banner of `ssh -V`, which also covers the Windows build, whose banner reads
`OpenSSH_for_Windows_9.5p1`.

- OpenSSH 9.9 and later offer the hybrid `mlkem768x25519-sha256` first, then `sntrup761x25519-sha512`.
- OpenSSH 8.5 to 9.8 offer `sntrup761x25519-sha512@openssh.com` alone. The name without the suffix first appears in
  OpenSSH 9.9, so these versions would refuse it.
- OpenSSH older than 8.5 is refused: herrscher does not connect with it, since it has no post-quantum key exchange.
  The fix is to install OpenSSH 8.5 or newer, or to put that `ssh` first in the PATH.
- An `ssh` that prints no OpenSSH version, such as a binary from another package whose banner does not name OpenSSH,
  is refused for the same reason: its algorithms cannot be chosen. The fix is the same as above.
- A failed `ssh -V` is not remembered: herrscher reads the banner again on the next connection, and a successful read is
  kept for the life of the process.

The remote end matters too. Its sshd must accept one of the key exchanges above: OpenSSH 8.9 and later offer
`sntrup761x25519-sha512@openssh.com` by default, and 8.5 to 8.8 offer it only when configured. Its host key must be of
type `ssh-ed25519` or an RSA key of at least 3072 bits. A host whose sshd only offers an ECDSA host key cannot be added
until it offers one of those two.

A host that was pinned earlier with an ECDSA key is refused too, with an error that names the fix. The ssh options
herrscher passes no longer accept that key, so the connection fails with a host key verification error. The fix is to
add an ed25519 host key to the host, then pin it again with `herrscher host trust`, giving the name of the host and the
fingerprint it shows.

The TLS key exchange `X25519MLKEM768` comes from the Go standard library the herrscher binary is built with, so a
binary built with an older Go does not offer it. Between herrscher processes the policy offers no other curve, so two
herrscher processes built with an older Go cannot talk to each other over TLS.

The options herrscher passes to `ssh` take precedence over `~/.ssh/config` for its own connections, so a personal
configuration cannot re-enable a weaker algorithm there.

## Fingerprints and signatures

- The authority and the server certificate are ECDSA P-384 keys. Go signs a P-384 certificate with SHA-384, and a test
  checks it.
- Host key fingerprints keep the `SHA256:` format that `ssh-keygen -lf` prints. Operators compare these values by hand
  against that output, and a different digest would break the comparison.

## Outbound connections

Every TLS client starts from one of the two policies above. The clients of herrscher processes (the device pairing,
renewal and the tailnet probe) take the herrscher policy, with `X25519MLKEM768` as the only curve. The clients of
third-party services (the key proxy to the model providers, the attachment and price downloads, the forge sign-in flow,
the setup probes, the NATS client and the OTLP exporter) take the third-party policy, which keeps `X25519` as a fallback
for servers that do not speak ML-KEM yet.

A third-party server that speaks neither `X25519MLKEM768` nor `X25519` is refused at the handshake, with the TLS
`handshake failure` alert. P-256 is not offered by either policy, so a server that only accepts P-256 cannot be
reached by these clients until it speaks one of the two curves. Dropping P-256 is a deliberate choice of the policy, not an
accident of the defaults.

The NATS server is third-party software, so its client takes the third-party policy when the URL asks for TLS
(`tls://` or `wss://`): TLS 1.3 only, with `X25519` kept next to `X25519MLKEM768` because a NATS server does not
always speak ML-KEM yet. A plaintext `nats://` or `ws://` URL is accepted only for `localhost` or a loopback address,
and any other host is refused before a connection is opened. The CONNECT line carries the credentials of the URL, so a
plaintext URL off this machine would send them in clear, and the NATS client would upgrade such a URL to TLS with its
own TLS 1.2 settings when the server asks for it. That upgrade still happens for a local server that asks for TLS
behind a `nats://` URL, so such a server is reached with a TLS 1.2 floor; give it a `tls://` URL to get the
third-party policy. A host is matched as written: `localhost`, with or without a final dot, or an IP address Go
parses as loopback and that carries no final dot, so a short form such as `127.1` or a dotted `127.0.0.1.`, which
the resolver would look up as a name, is refused like any other host. `localhost` is trusted by its name and its resolved
address is not checked: RFC 6761 reserves it for loopback, and a machine whose hosts file points it elsewhere has
already lost that guarantee. An empty or unreadable entry is
refused with its own message, which never repeats the URL. The client also ignores the servers a cluster announces, so a
reconnection only goes to the servers of the URL.

The OTLP exporter is the one client that may run in plaintext, and only on purpose. The gRPC exporter goes in
plaintext when the endpoint is `http://`, or when it is a bare address and `OTEL_EXPORTER_OTLP_INSECURE` (or its traces
variant) is `true`. The HTTP exporter goes in plaintext only for an `http://` endpoint. A plaintext collector receives
the spans in clear, so it is meant for a collector on the same machine.

The tailscale local API is reached over a unix socket, which carries no TLS.

## Limits

- TLS 1.3 cipher suites: Go does not let a program remove AES-128-GCM from the TLS 1.3 negotiation, so it remains
  negotiable beside AES-256-GCM and ChaCha20-Poly1305. herrscher does not enforce AES-256-GCM.
- WireGuard is out of scope. The daemon opens no tunnel of its own. Discovery goes through the existing tailnet, which
  has no pre-shared key that herrscher could pin.
- The encrypted export of the vault with a post-quantum `age` recipient (`age -pq`) is not part of this baseline. It
  comes with the vault itself.
- The ssh algorithm options cover herrscher's own connections. Other tools that run ssh, and `git` when it is pointed
  at ssh by the user, keep whatever their own configuration says.
- The gRPC connections to remote plugins use mTLS, built from `HERRSCHER_TLS_CA`, `HERRSCHER_TLS_CERT` and
  `HERRSCHER_TLS_KEY` when the host starts. The client presents the host's certificate, verifies the plugin against the
  CA, and accepts only the post-quantum hybrid key exchange `X25519MLKEM768` with TLS 1.3, so a plugin that offers only
  X25519 is refused. A partial setting stops the start with a typed error. Without those settings the connections stay
  in plaintext on loopback, the default, and a remote address is refused. Known limit: the plugin side of the handshake
  is built by `herrscher-transport`, which keeps an X25519 fallback there; herrscher's client offers only ML-KEM, so the
  handshake runs with ML-KEM.
