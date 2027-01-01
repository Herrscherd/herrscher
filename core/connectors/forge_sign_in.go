package connectors

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const accountTimeout = 15 * time.Second

var (
	// ErrForgeSignInMissing is returned when no connector of this build declares an interactive sign in with a host setting.
	ErrForgeSignInMissing = localized.NewSentinel(clitext.HostFaultSignInConnectorMissing, "no connector of this build declares an interactive sign in with a host setting")
	errForgeKindMissing   = localized.NewSentinel(clitext.HostFaultSignInKindMissing, "the connector declares no interactive sign in with a host setting")
)

// ForgeSignIn connects a forge from a terminal, through the interactive sign in its connector declares with a host setting.
type ForgeSignIn struct {
	terminal Terminal
	kind     connector.Kind
}

// ForgeSignInOf returns the sign in of a connector family among signIns, or ErrForgeSignInMissing.
func ForgeSignInOf(signIns []ForgeSignIn, family string) (ForgeSignIn, error) {
	index := slices.IndexFunc(signIns, func(sign ForgeSignIn) bool { return sign.Family() == family })
	if index < 0 {
		return ForgeSignIn{}, ErrForgeSignInMissing
	}
	return signIns[index], nil
}

// NewForgeSignIn returns the forge sign in of the connector that terminal adds instances to.
func NewForgeSignIn(terminal Terminal) (ForgeSignIn, error) {
	kinds := terminal.service.connector.Kinds()
	index := slices.IndexFunc(kinds, func(kind connector.Kind) bool {
		return kind.SignIn == connector.SignInInteractive && kind.HostSetting != ""
	})
	if index < 0 {
		return ForgeSignIn{}, errForgeKindMissing
	}
	return ForgeSignIn{terminal: terminal, kind: kinds[index]}, nil
}

// Family returns the connector family of the sign in.
func (s ForgeSignIn) Family() string {
	return s.terminal.service.connector.Family()
}

// DefaultHost returns the host the sign in uses when none is given.
func (s ForgeSignIn) DefaultHost() (contracts.ForgeHost, error) {
	return s.kind.ForgeHostOf(nil)
}

// Pages returns the install and revoke pages the sign in declares.
func (s ForgeSignIn) Pages() connector.Pages {
	return s.kind.Pages
}

// Connections lists the forge connections of the connector family.
func (s ForgeSignIn) Connections(ctx context.Context) ([]ForgeConnection, error) {
	return s.terminal.service.ForgeConnections(ctx)
}

// Connect signs the connector family in to forgeHost, for the folders it covers.
func (s ForgeSignIn) Connect(ctx context.Context, forgeHost contracts.ForgeHost, folders []string, run connector.SignInRun) error {
	name, err := contracts.ParseConnectorName(s.instanceName(forgeHost))
	if err != nil {
		return err
	}
	instance := Instance{
		Name:     name.String(),
		Kind:     s.kind.Name,
		Folders:  folders,
		Settings: map[string]string{s.kind.HostSetting: forgeHost.String()},
	}
	return s.terminal.Add(ctx, name, func(commit Commit) error {
		return s.terminal.service.SignInRecorded(ctx, instance, run, commit)
	})
}

// Disconnect removes the connection bound to forgeHost and reports whether one was found.
func (s ForgeSignIn) Disconnect(ctx context.Context, forgeHost contracts.ForgeHost) (bool, RevocationOutcome, error) {
	connections, err := s.Connections(ctx)
	if err != nil {
		return false, RevocationNotRequired, err
	}
	connection, found := connectionOf(connections, forgeHost)
	if !found {
		return false, RevocationNotRequired, nil
	}
	outcome, err := s.terminal.service.Remove(ctx, connection.Name)
	return true, outcome, err
}

func (s ForgeSignIn) instanceName(forgeHost contracts.ForgeHost) string {
	text := forgeHost.String()
	family := s.Family()
	if strings.EqualFold(text, s.kind.DefaultHost) {
		return family
	}
	return family + "-" + strings.NewReplacer("-", "-h", ".", "-d", ":", "-c").Replace(strings.ToLower(text))
}

// HelpKey returns the help key the kind declares for its name.
func (s ForgeSignIn) HelpKey() string {
	return s.kind.Help
}

// HostSetting returns the setting that names the host a connection serves.
func (s ForgeSignIn) HostSetting() string {
	return s.kind.HostSetting
}

// Settings returns the settings the operator types to add a connection, never a secret.
func (s ForgeSignIn) Settings() []connector.Setting {
	return slices.DeleteFunc(slices.Clone(s.kind.Settings), func(setting connector.Setting) bool {
		return setting.Secret || setting.SignInOnly
	})
}

// ForgeAccount is the state of the account a sign in holds on one forge host.
type ForgeAccount struct {
	Connected   bool
	Source      forge.TokenSource
	Credentials forge.Credentials
}

// Account reports whether a connection on forgeHost holds a usable token, bounded by accountTimeout.
func (s ForgeSignIn) Account(ctx context.Context, forgeHost contracts.ForgeHost) (ForgeAccount, error) {
	connections, err := s.Connections(ctx)
	if err != nil {
		return ForgeAccount{}, err
	}
	bounded, cancel := context.WithTimeout(ctx, accountTimeout)
	defer cancel()
	return accountOf(bounded, connections, forgeHost)
}

func accountOf(ctx context.Context, connections []ForgeConnection, forgeHost contracts.ForgeHost) (ForgeAccount, error) {
	connection, found := connectionOf(connections, forgeHost)
	if !found {
		return ForgeAccount{}, nil
	}
	token, err := connection.Credentials.Token(ctx, forgeHost)
	if errors.Is(err, forge.ErrNotConnected) {
		return ForgeAccount{}, nil
	}
	if err != nil {
		return ForgeAccount{}, err
	}
	return ForgeAccount{Connected: true, Source: token.Source(), Credentials: connection.Credentials}, nil
}

func connectionOf(connections []ForgeConnection, forgeHost contracts.ForgeHost) (ForgeConnection, bool) {
	for _, connection := range connections {
		if connection.Host == forgeHost {
			return connection, true
		}
	}
	return ForgeConnection{}, false
}
