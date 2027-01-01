package launchenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

// Standing is what a backend says of a token before a session starts on it.
type Standing int

const (
	// Open is a token the backend takes.
	Open Standing = iota
	// Refused is a token the backend no longer takes.
	Refused
	// Spent is a token with no quota left in its current window.
	Spent
)

// Credential is a token a quota is asked about: the profile it stands for, the fingerprint that names it, and the variables it gives.
type Credential struct {
	Profile     contracts.ProfileName
	Fingerprint string
	Getenv      func(string) string
}

// Quota reports what the backend says of a credential.
type Quota func(ctx context.Context, credential Credential) Standing

type connectionToken struct {
	declared backend.TokenDeclaration
	hold     connection.Hold
	value    string
}

// RefuseToken refuses a launch whose connection token the backend refuses or has spent. A backend that reports no quota has a nil one and refuses nothing.
func (e *Environment) RefuseToken(ctx context.Context, vendor string, quota Quota) error {
	if quota == nil {
		return nil
	}
	token, found, err := e.token(ctx, vendor)
	if err != nil || !found {
		return err
	}
	switch quota(ctx, e.credential(token)) {
	case Refused:
		return e.refused(strings.Join(token.declared.SetupCommand, " "))
	case Spent:
		return clitext.RefuseNamed(e.needs.Messages, ErrTokenExhausted, clitext.AccountTokenExhausted, contracts.CodeAccountTokenExhausted, e.launch.Connection)
	case Open:
	}
	return nil
}

func (e *Environment) credential(token connectionToken) Credential {
	sum := sha256.Sum256([]byte(token.value))
	return Credential{
		Profile:     contracts.ProfileName(connection.VaultEntry(e.launch.Connection)),
		Fingerprint: hex.EncodeToString(sum[:]),
		Getenv: func(name string) string {
			if name == token.declared.Env {
				return token.value
			}
			return ""
		},
	}
}

func (e *Environment) refused(setupCommand string) error {
	return clitext.Refuse(e.needs.Messages, clitext.Refusal{
		Key:    clitext.AccountTokenRefused,
		Params: clitext.Params{clitext.ParamName: e.launch.Connection, clitext.ParamCommand: setupCommand},
		Notice: contracts.Notice{Code: contracts.CodeAccountTokenRefused, Args: []contracts.Arg{
			contracts.Text(clitext.ParamName, e.launch.Connection),
			contracts.Text(clitext.ParamCommand, setupCommand),
		}},
		Cause: ErrTokenRefused,
	})
}

func (e *Environment) connectionToken(ctx context.Context, vendor string) (Access, bool, error) {
	token, found, err := e.token(ctx, vendor)
	if err != nil {
		return Access{}, false, err
	}
	if !found {
		return Access{}, false, e.missingToken(vendor)
	}
	upstream, gateway, relayed := e.relayOf(vendor)
	if !relayed {
		if token.hold.Level != contracts.LevelAdmin {
			return Access{}, false, fmt.Errorf("%w: %q", ErrRawTokenLevel, e.launch.Connection)
		}
		return Access{Env: map[string]string{token.declared.Env: token.value}}, true, nil
	}
	secret := keyproxy.NewSecret(e.launch.Connection, token.value)
	grant, err := e.grant(upstream.BaseURL, keyproxy.AuthBearer, secret, e.lease(e.launch.Connection, token.hold.Level))
	if err != nil {
		return Access{}, false, err
	}
	if !token.hold.Still() {
		grant.Release()
		return Access{}, false, connection.ErrNotShared
	}
	env := map[string]string{token.declared.Env: grant.Token, gateway.BaseURLEnv: grant.BaseURL + gateway.BaseURLSuffix}
	return Access{Env: env, release: grant.Release}, true, nil
}

func (e *Environment) missingToken(vendor string) error {
	if !e.runsOnToken(vendor) {
		return nil
	}
	if _, declared := connection.TokenOf(e.launch.Connection); !declared {
		return nil
	}
	return fmt.Errorf("%w: %q", connection.ErrNoToken, e.launch.Connection)
}

func (e *Environment) runsOnToken(vendor string) bool {
	_, declared := declaration.Token(vendor)
	return declared && e.launch.Account == "" && e.launch.Connection != ""
}

func (e *Environment) token(ctx context.Context, vendor string) (connectionToken, bool, error) {
	if !e.runsOnToken(vendor) {
		return connectionToken{}, false, nil
	}
	hold, err := e.holdOnce(ctx, e.tokenLevel(vendor))
	if err != nil {
		return connectionToken{}, false, err
	}
	value, found, err := e.needs.Tokens.Load(ctx, e.launch.Connection)
	if err != nil {
		return connectionToken{}, false, e.needs.Messages.CausedFailure(i18n.English, err, clitext.AccountTokenRead, nil)
	}
	declared, _ := declaration.Token(vendor)
	return connectionToken{declared: declared, hold: hold, value: value}, found, nil
}

func (e *Environment) holdOnce(ctx context.Context, level contracts.Level) (connection.Hold, error) {
	if !e.held {
		e.hold, e.holdErr = e.askHold(ctx, level)
		e.held = true
	}
	return e.hold, e.holdErr
}

func (e *Environment) askHold(ctx context.Context, level contracts.Level) (connection.Hold, error) {
	if e.launch.Person == "" {
		return connection.Hold{}, fmt.Errorf("%w: %q", authz.ErrCallerUnlinked, e.launch.Connection)
	}
	hold, err := e.needs.Holder.Hold(ctx, e.launch.Connection, e.launch.Person, level)
	if err != nil {
		return connection.Hold{}, fmt.Errorf("%w: %q", err, e.launch.Connection)
	}
	return hold, nil
}

func (e *Environment) tokenLevel(vendor string) contracts.Level {
	if _, _, relayed := e.relayOf(vendor); relayed {
		return contracts.LevelRead
	}
	return contracts.LevelAdmin
}

func (e *Environment) relayOf(vendor string) (backend.UpstreamDeclaration, backend.GatewayEnv, bool) {
	upstream, declared := declaration.UpstreamOf(vendor)
	gateway, routed := declaration.Gateway(vendor)
	return upstream, gateway, e.needs.Keys != nil && declared && routed
}
