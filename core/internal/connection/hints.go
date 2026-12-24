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

// WithKeyHints adds to each declared connection the start and the end of its key, where the caller may see them: an operator everywhere, a person on what they own, a session nowhere. A vault that cannot be read leaves the hints out.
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
		if one.Source == SourceDeclared && caller.recognisesKeyOf(one.Owner) {
			one.KeyHint = hintOf(ctx, load, one.ID)
		}
		hinted = append(hinted, one)
	}
	return hinted
}

func (c Caller) recognisesKeyOf(owner string) bool {
	if c.Session != "" {
		return false
	}
	return c.Operator || c.Person != "" && c.Person == owner
}

func hintOf(ctx context.Context, load TokenLoader, connID string) string {
	token, found, err := load(ctx, connID)
	if err != nil {
		slog.Warn("connection key hint skipped", "connection", connID, "err", err)
		return ""
	}
	if !found {
		return ""
	}
	return keyHint(token)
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
