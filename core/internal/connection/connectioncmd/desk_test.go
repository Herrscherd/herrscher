package connectioncmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	ana         = "ana"
	bob         = "bob"
	work        = backendfixture.Kind + ":work"
	mainConn    = backendfixture.Kind + ":main"
	play        = backendfixture.Kind + ":play"
	stored      = backendfixture.Kind + ":max-1"
	forgeFamily = "testforge"
	flagOn      = "true"
)

var errNobody = errors.New("no person stands behind the caller")

type callerKey struct{}

func as(t *testing.T, caller connection.Caller) context.Context {
	t.Helper()
	return context.WithValue(t.Context(), callerKey{}, caller)
}

func asOperator(t *testing.T) context.Context {
	t.Helper()
	return as(t, connection.Caller{Person: authz.LocalPersonID, Owner: true, Operator: true})
}

func asPerson(t *testing.T, person string) context.Context {
	t.Helper()
	return as(t, connection.Caller{Person: person})
}

type callers struct {
	store *state.State
}

func (c callers) Caller(ctx context.Context) (connection.Caller, error) {
	caller, known := ctx.Value(callerKey{}).(connection.Caller)
	if !known {
		return connection.Caller{}, nil
	}
	return caller, nil
}

func (c callers) Author(ctx context.Context) (string, error) {
	caller, err := c.Caller(ctx)
	if err == nil && caller.Person == "" {
		return "", errNobody
	}
	return caller.Person, err
}

func (c callers) Known(person string) bool {
	_, found := c.store.FindPerson(person)
	return found
}

func (c callers) PersonOfSession(session string) string {
	return c.store.PersonOfSession(session)
}

type lease struct {
	connection, session, person string
}

type leases struct {
	running []lease
}

func (l *leases) RevokeConnection(connID string) {
	l.end(func(one lease) bool { return one.connection == connID })
}

func (l *leases) RevokePerson(connID, person string) int {
	return l.end(func(one lease) bool { return one.connection == connID && one.person == person })
}

func (l *leases) Revoke(connID, session string) int {
	return l.end(func(one lease) bool {
		return (connID == "" || one.connection == connID) && (session == "" || one.session == session)
	})
}

func (l *leases) end(ended func(lease) bool) int {
	var kept []lease
	for _, one := range l.running {
		if !ended(one) {
			kept = append(kept, one)
		}
	}
	count := len(l.running) - len(kept)
	l.running = kept
	return count
}

type desk struct {
	t        *testing.T
	store    *state.State
	accounts accounts.Store
	keys     *config.KeysConfig
	partDir  string
	vaultDir string
	leases   *leases
	asked    *askedLevels
	logDir   string
	journal  *connlog.Store
	language i18n.Language
	secret   func() (string, error)
}

func newDesk(t *testing.T, declared ...string) *desk {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	keyring.MockInit()
	d := &desk{
		t:        t,
		store:    state.NewState(filepath.Join(t.TempDir(), "state.json")),
		accounts: accounts.Store{Root: filepath.Join(t.TempDir(), "accounts")},
		keys:     &config.KeysConfig{},
		partDir:  t.TempDir(),
		vaultDir: t.TempDir(),
		leases:   &leases{},
		asked:    &askedLevels{},
		logDir:   t.TempDir(),
		language: i18n.English,
		secret:   func() (string, error) { return "", errors.New("nobody asked for a secret") },
	}
	journal, err := connlog.Open(d.logDir)
	if err != nil {
		t.Fatal(err)
	}
	d.journal = journal
	for _, person := range []string{authz.LocalPersonID, ana, bob} {
		if err := d.store.AddPerson(organisation.Person{ID: person, Name: person, Identities: []string{person}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, connID := range declared {
		d.declare(connID, authz.LocalPersonID)
	}
	return d
}

func (d *desk) declare(connID, owner string) {
	d.t.Helper()
	if err := d.store.AddDeclaredConnection(connID, connection.TypeOf(connID), owner, false, d.directory().FoundIDs); err != nil {
		d.t.Fatal(err)
	}
}

func (d *desk) maxProfile() {
	d.t.Helper()
	profile, err := contracts.ParseProfileName("max-1")
	if err != nil {
		d.t.Fatal(err)
	}
	if _, err := d.accounts.Create(backendfixture.Kind, profile); err != nil {
		d.t.Fatal(err)
	}
}

func (d *desk) connector(name, token string) {
	d.t.Helper()
	instance := connectors.Instance{Name: name, Kind: forgeFamily}
	if err := connectors.Open(d.partDir, forgeFamily).Add(d.t.Context(), instance, map[string]string{"token": token}, "token"); err != nil {
		d.t.Fatal(err)
	}
}

func (d *desk) lendToAna(connID string, level contracts.Level, origin string) {
	d.t.Helper()
	share := connection.Share{Connection: connID, Kind: connection.ShareToPerson, Target: ana, Level: level, Origin: origin, GrantedBy: authz.LocalPersonID}
	if err := d.store.PutShare(share, d.directory().FoundIDs); err != nil {
		d.t.Fatal(err)
	}
}

func (d *desk) session(name, person, connID string) {
	d.t.Helper()
	if err := d.store.AddSessionInSlot(state.Session{Name: name, Person: person, ChannelID: name, Connection: connID}, nil); err != nil {
		d.t.Fatal(err)
	}
}

func (d *desk) breakVault() {
	d.t.Helper()
	d.vaultDir = filepath.Join(d.t.TempDir(), "not-a-dir")
	if err := os.WriteFile(d.vaultDir, []byte("x"), 0o600); err != nil {
		d.t.Fatal(err)
	}
}

type askedLevels struct{ levels []contracts.Level }

func (*askedLevels) SessionOf([]string) string { return "" }

func (a *askedLevels) Show(_ context.Context, question *connection.Question) {
	a.levels = append(a.levels, question.Level)
}

func (*askedLevels) Close(*connection.Question, connection.Answer) {}

func noon() time.Time { return time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC) }

type storedCalls struct{ *connlog.Store }

func (s storedCalls) Read(connID string, limit int) ([]connection.Record, int, error) {
	calls, skipped, err := s.Store.Read(connID, limit)
	records := make([]connection.Record, 0, len(calls))
	for _, call := range calls {
		records = append(records, connection.Record(call))
	}
	return records, skipped, err
}

func (d *desk) tokens() connection.Tokens {
	return connection.NewTokens(d.vaultDir)
}

func (d *desk) directory() *connection.Directory {
	return connection.New(connection.Needs{
		Messages: clitext.NewMessages(),
		Ledger:   d.store,
		Tokens:   d.tokens(),
		Accounts: d.accounts.List,
		Keys:     func() (*config.KeysConfig, error) { return d.keys, nil },
		PartDir:  d.partDir,
		Families: func() []string { return []string{forgeFamily} },
	})
}

func (d *desk) registry() *cli.Registry {
	d.t.Helper()
	messages, directory := clitext.NewMessages(), d.directory()
	rights := connection.NewRights(d.store, callers{store: d.store})
	node, err := Family(Needs{
		Registry: connection.NewRegistry(connection.RegistryNeeds{
			Messages: messages, Directory: directory, Rights: rights, Ledger: d.store, Leases: d.leases, Tokens: d.tokens(),
			Lock: func(context.Context) (func(), error) { return func() {}, nil },
		}),
		Sharing:  connection.NewSharing(connection.SharingNeeds{Messages: messages, Directory: directory, Rights: rights, Ledger: d.store, Leases: d.leases, Clock: noon}),
		Log:      connection.NewLog(rights, storedCalls{d.journal}),
		Messages: messages,
		Language: func() i18n.Language { return d.language },
		Secret:   func() (string, error) { return d.secret() },
		Transfers: connection.NewTransfers(connection.TransfersNeeds{
			Messages: messages, Rights: rights, Leases: d.leases,
			Recipients: organisation.NewRecipients(organisation.RecipientsNeeds{Messages: messages, Holdings: d.store, Acting: callers{store: d.store}.Author}),
		}),
		Access: connection.NewAccess(connection.AccessNeeds{
			Messages: messages, Directory: directory, Rights: rights, Ledger: d.store, Leases: d.leases,
			Desk: d.asked, Clock: noon, NewID: func() string { return "question" },
		}),
	})
	if err != nil {
		d.t.Fatal(err)
	}
	reg := cli.NewRegistry(messages)
	if err := reg.MountNative(node); err != nil {
		d.t.Fatal(err)
	}
	return reg
}

func (d *desk) run(ctx context.Context, verb string, input command.Input) (string, error) {
	d.t.Helper()
	res, err := d.registry().Run(ctx, []string{FamilyName, verb}, input)
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), res, nil, input.JSON, d.language)
}

func (d *desk) mustRun(ctx context.Context, verb string, input command.Input) string {
	d.t.Helper()
	text, err := d.run(ctx, verb, input)
	if err != nil {
		d.t.Fatalf("connection %s: %v", verb, err)
	}
	return text
}

func (d *desk) listed() map[string]connection.Listed {
	d.t.Helper()
	rows, err := connection.NewRegistry(connection.RegistryNeeds{Directory: d.directory(), Ledger: d.store}).List()
	if err != nil {
		d.t.Fatal(err)
	}
	byID := make(map[string]connection.Listed, len(rows))
	for index := range rows {
		row := &rows[index]
		byID[row.ID] = *row
	}
	return byID
}

func args(pairs ...string) command.Input {
	values := make(map[string]string)
	for idx := 0; idx+1 < len(pairs); idx += 2 {
		values[pairs[idx]] = pairs[idx+1]
	}
	return command.Input{Args: values}
}

func words(rest ...string) command.Input {
	return command.Input{Rest: rest}
}
