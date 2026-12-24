package sessionforge

import (
	"context"
	"errors"
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestRefusedByForgeClassifiesEachClearRefusal(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "unauthorized", err: contracts.ErrForgeUnauthorized, want: true},
		{name: "forbidden", err: contracts.ErrForgeForbidden, want: true},
		{name: "not found", err: contracts.ErrForgeNotFound, want: true},
		{name: "wrong host", err: contracts.ErrForgeWrongHost, want: true},
		{name: "not connected", err: contracts.ErrForgeNotConnected, want: true},
		{name: "rate limited", err: &contracts.ForgeRateLimitedError{}, want: true},
		{name: "empty comment", err: contracts.ErrEmptyComment, want: true},
		{name: "invalid ref", err: contracts.ErrInvalidRef, want: true},
		{name: "invalid login", err: contracts.ErrInvalidForgeLogin, want: true},
		{name: "timeout", err: context.DeadlineExceeded, want: false},
		{name: "connection reset", err: errors.New("read tcp: connection reset by peer"), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := fmt.Errorf("reply: %w", tc.err)
			if got := refusedByForge(wrapped); got != tc.want {
				t.Fatalf("refusedByForge = %v, want %v", got, tc.want)
			}
		})
	}
}
