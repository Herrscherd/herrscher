package sessionforge

import (
	"context"
	"net/url"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type viewers struct {
	lookup func(ctx context.Context, host contracts.ForgeHost) (string, error)
	known  map[contracts.ForgeHost]string
}

func newViewers(lookup func(ctx context.Context, host contracts.ForgeHost) (string, error)) *viewers {
	return &viewers{lookup: lookup, known: make(map[contracts.ForgeHost]string)}
}

func (v *viewers) ofPull(ctx context.Context, pullURL string) (string, error) {
	host, ok := forgeHostOf(pullURL)
	if !ok || v.lookup == nil {
		return "", nil
	}
	if login, seen := v.known[host]; seen {
		return login, nil
	}
	login, err := v.lookup(ctx, host)
	if err != nil {
		return "", err
	}
	v.known[host] = login
	return login, nil
}

func forgeHostOf(pullURL string) (contracts.ForgeHost, bool) {
	parsed, err := url.Parse(pullURL)
	if err != nil || parsed.Host == "" {
		return contracts.ForgeHost{}, false
	}
	host, err := contracts.ParseForgeHost(parsed.Host)
	return host, err == nil
}

// SameAccount reports whether two forge logins name the same account, ignoring case; an empty login names none.
func SameAccount(left, right string) bool {
	return left != "" && right != "" && strings.EqualFold(left, right)
}
