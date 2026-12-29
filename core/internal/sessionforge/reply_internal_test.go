package sessionforge

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/forge"
)

func TestRefusedByForgeClassifiesEachClearRefusal(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "unauthorized", err: forge.ErrUnauthorized, want: true},
		{name: "forbidden", err: forge.ErrForbidden, want: true},
		{name: "not found", err: forge.ErrNotFound, want: true},
		{name: "wrong host", err: forge.ErrWrongHost, want: true},
		{name: "not connected", err: forge.ErrNotConnected, want: true},
		{name: "rate limited", err: &forge.RateLimitedError{}, want: true},
		{name: "empty comment", err: forge.ErrEmptyComment, want: true},
		{name: "invalid ref", err: forge.ErrInvalidRef, want: true},
		{name: "invalid login", err: forge.ErrInvalidLogin, want: true},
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
