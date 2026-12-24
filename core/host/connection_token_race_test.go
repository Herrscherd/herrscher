package host

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

type removeDuringTokenPrompt struct {
	t     *testing.T
	fx    tokenFixture
	token io.Reader
	fired bool
}

func (r *removeDuringTokenPrompt) Read(p []byte) (int, error) {
	if !r.fired {
		r.fired = true
		input := connectionInput(map[string]string{connRefParam: "testbackend:work"})
		if err := removeConnectionWithToken(WithLocalOperator(r.t.Context()), clitext.NewMessages(), r.fx.store, r.fx.catalog.over(r.fx.store), r.fx.tokens, input); err != nil {
			r.t.Errorf("the remove that runs during the token prompt failed: %v", err)
		}
	}
	return r.token.Read(p)
}

func TestRemoveDuringTokenPromptLeavesNoOrphanToken(t *testing.T) {
	fx := isolateTokenTest(t)
	prompt := &removeDuringTokenPrompt{t: t, fx: fx, token: strings.NewReader(tokenSentinel + "\n")}
	args := map[string]string{connRefParam: "testbackend:work", connTokenParam: "true"}
	_, err := addConnectionWithToken(WithLocalOperator(t.Context()), clitext.NewMessages(), i18n.English, fx.store, fx.catalog.over(fx.store), secretSource{in: prompt, prompt: io.Discard}, fx.tokens, connectionInput(args))
	if !errors.Is(err, connection.ErrUnknown) {
		t.Fatalf("err = %v, want the add refused with ErrConnectionUnknown once the connection was removed", err)
	}
	if got, found, loadErr := fx.tokens.Load(WithLocalOperator(t.Context()), "testbackend:work"); loadErr != nil || found {
		t.Fatalf("token found %v (%q), err %v: a removed connection must leave no token in the vault", found, got, loadErr)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none after the remove", rows)
	}
}
