package authz

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const claimedPrefix = "unverified:"

type (
	principalKey struct{}
	tokenKey     struct{}
)

// WithPrincipal carries the principal the entry point itself identified.
func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(contracts.WithPrincipal(ctx, principal.ID), principalKey{}, principal)
}

// PrincipalFrom returns who is calling. An id that only names a reserved principal, without WithPrincipal, comes back as OnlyClaimed.
func PrincipalFrom(ctx context.Context) Principal {
	if principal, verified := verifiedPrincipal(ctx); verified {
		return principal
	}
	claimed := contracts.PrincipalFrom(ctx)
	if claimed == "" {
		return Principal{}
	}
	if Reserved(claimed) {
		return Principal{ID: claimedPrefix + claimed}
	}
	return Principal{ID: claimed, Groups: contracts.PrincipalGroupsFrom(ctx)}
}

// Verified reports whether the entry point itself identified the caller through WithPrincipal.
func Verified(ctx context.Context) bool {
	_, verified := verifiedPrincipal(ctx)
	return verified
}

// OnlyClaimed reports whether the caller named a reserved principal that no entry point verified.
func (p Principal) OnlyClaimed() bool {
	return strings.HasPrefix(p.ID, claimedPrefix)
}

// WithCallerToken carries the token the caller presented to prove which session it runs in.
func WithCallerToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, tokenKey{}, token)
}

// CallerToken returns the token the caller presented, or an empty string when it presented none.
func CallerToken(ctx context.Context) string {
	token, presented := ctx.Value(tokenKey{}).(string)
	if !presented {
		return ""
	}
	return token
}

func verifiedPrincipal(ctx context.Context) (Principal, bool) {
	principal, verified := ctx.Value(principalKey{}).(Principal)
	return principal, verified
}
