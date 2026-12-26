package connection

import (
	"context"
	"log/slog"
	"strings"
)

const (
	keyHintMinLength = 20
	keyHintTail      = 4
)

// KeyStoreVault names the vault as the place a connection key is kept.
const KeyStoreVault = "vault"

// WithKeyHints marks each declared connection whose key the vault holds with where the key is kept, and adds the start and the end of that key where the caller may see them: an operator everywhere, a person on what they own, a session nowhere. A vault that cannot be read leaves both out.
func (r *Registry) WithKeyHints(ctx context.Context, listed []Listed) []Listed {
	caller, err := r.needs.Rights.callers.Caller(ctx)
	if err != nil {
		slog.Warn("connection key hints skipped", "err", err)
		return listed
	}
	load, err := r.needs.Tokens.Open(ctx)
	if err != nil {
		slog.Warn("connection key hints skipped, the vault cannot be read", "err", err)
		return listed
	}
	hinted := make([]Listed, 0, len(listed))
	for _, one := range listed {
		if one.Source == SourceDeclared {
			one = withKeyFacts(ctx, load, caller, one)
		}
		hinted = append(hinted, one)
	}
	return hinted
}

func withKeyFacts(ctx context.Context, load TokenLoader, caller Caller, one Listed) Listed {
	token, found, err := load(ctx, one.ID)
	if err != nil {
		slog.Warn("connection key hint skipped", "connection", one.ID, "err", err)
		return one
	}
	if !found {
		return one
	}
	one.KeyStore = KeyStoreVault
	if caller.recognisesKeyOf(one.Owner) {
		one.KeyHint = keyHint(token)
	}
	return one
}

func (c Caller) recognisesKeyOf(owner string) bool {
	if c.Session != "" {
		return false
	}
	return c.Operator || c.Person != "" && c.Person == owner
}

func keyHint(key string) string {
	if len(key) < keyHintMinLength {
		return ""
	}
	return publicPrefix(key) + "…" + key[len(key)-keyHintTail:]
}

func publicPrefix(key string) string {
	for _, prefix := range []string{"sk-proj", "sk-ant", "sk"} {
		if strings.HasPrefix(key, prefix+"-") {
			return prefix
		}
	}
	return ""
}
