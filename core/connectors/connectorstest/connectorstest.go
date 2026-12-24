// Package connectorstest is a connector for the tests of the host: a drive
// kept in a directory, one folder per instance, with a kind for each sign in
// the host runs and an operation for each effect. It records what the host
// handed it, so a test sees what reached the plugin.
package connectorstest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	fileMode   = 0o600
	dirMode    = 0o700
	copyBytes  = 64 << 20
	keptSuffix = ".kept"
	// KindKeyed signs in with a secret typed by the operator.
	KindKeyed = "keyed"
	// KindLinked signs in through a link the daemon posts to the operator.
	KindLinked = "linked"
	// KindTyped signs in once with a password and a code the operator types, and keeps the session itself.
	KindTyped = "typed"
	// KindPlain needs no sign in.
	KindPlain = "plain"
	// KindOAuth signs in through a browser sign in the host runs, and the plugin reads only its access token.
	KindOAuth = "oauth"
	// KindRenewing signs in through a browser sign in whose tokens the host renews at a token endpoint.
	KindRenewing = "renewing"
	// RenewingHost is the setting that carries the forge host of a renewing instance.
	RenewingHost = "host"
	// Link is the link a linked sign in hands the operator, before the instance name.
	Link = "https://sign.example/"
	// Note is what the operator needs to open the link.
	Note = "open it on the daemon's machine"
	// Version is the version of the command the fake drives.
	Version = "fake v1"
)

// ErrFolder reports a read of a folder.
var ErrFolder = errors.New("the path is a folder")

// Fake is an installed fake connector.
type Fake struct {
	family        string
	root          string
	mu            sync.Mutex
	calls         []contracts.OperationCall
	ops           []string
	runs          []contracts.SignInRun
	lent          []string
	oauth         contracts.OAuthEndpoint
	pages         contracts.ConnectorPages
	defaultHost   string
	keyedHost     string
	hold          chan struct{}
	held          chan struct{}
	unsent        bool
	broken        bool
	forgetBroken  bool
	forgetStarted chan struct{}
	forgetRelease chan struct{}
	limit         int
	syncEvery     time.Duration
	syncFn        func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error
	notifyEvery   time.Duration
	notifyFn      func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error)
	ackFn         func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets, []string) error
	afterClaim    func()
	granted       *grantedTokens
}

type grantedTokens struct {
	access  string
	refresh string
	expiry  time.Time
}

// GrantTokens makes the next sign in grant the given access and refresh tokens expiring at expiry.
func (f *Fake) GrantTokens(access, refresh string, expiry time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.granted = &grantedTokens{access: access, refresh: refresh, expiry: expiry}
}

// SetAfterClaim runs hook once, right after the claim of the next sign in.
func (f *Fake) SetAfterClaim(hook func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.afterClaim = hook
}

// Listed is the meta of a listing: whether entries were left out.
type Listed struct {
	Truncated bool `json:"truncated"`
}

// Truncated is the line the text of a listing ends with when entries were left out.
const Truncated = "(more entries were left out)"

// UseOAuth sets the endpoint of the KindOAuth kind, before Connector declares it.
func (f *Fake) UseOAuth(endpoint contracts.OAuthEndpoint) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.oauth = endpoint
}

// UseSignInPages sets the pages and the default host of the renewing kind, before Connector declares it.
func (f *Fake) UseSignInPages(pages contracts.ConnectorPages, defaultHost string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pages = pages
	f.defaultHost = defaultHost
}

// UseKeyedHost gives the keyed kind a host setting whose default is host, so a keyed instance serves that forge host.
func (f *Fake) UseKeyedHost(host string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keyedHost = host
}

// CapListings makes every listing keep its first limit entries and say it left the others out.
func (f *Fake) CapListings(limit int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.limit = limit
}

// New installs a fake connector of family whose instances live in a temporary directory.
func New(tb testing.TB, family string) *Fake {
	tb.Helper()
	return &Fake{family: family, root: tb.TempDir()}
}

// Connector declares the fake.
func (f *Fake) Connector() *contracts.Connector {
	target := contracts.OperationParam{Name: f.family, Help: "fake.param.target", Role: contracts.ParamTarget, Required: true}
	path := func(required bool) contracts.OperationParam {
		return contracts.OperationParam{Name: "path", Help: "fake.param.path", Role: contracts.ParamScopedPath, Required: required}
	}
	return contracts.NewConnector(
		f.family, f.kinds(), f.build,
		contracts.NewOperation(contracts.OperationSpec{Resource: contracts.ResourceFolder, Name: "ls", Help: "fake.op.ls", Effect: contracts.EffectRead, Params: []contracts.OperationParam{target, path(false)}}, f.list).WithText(listText),
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceFolder, Name: "read", Help: "fake.op.read", Effect: contracts.EffectRead, Stream: true, MaxBytes: copyBytes,
			Params: []contracts.OperationParam{target, path(true), {Name: "to", Help: "fake.param.to", Role: contracts.ParamLocalSink}},
		}, f.read),
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceFolder, Name: "write", Help: "fake.op.write", Effect: contracts.EffectWrite, MaxBytes: copyBytes,
			Params: []contracts.OperationParam{target, path(true), {Name: "from", Help: "fake.param.from", Role: contracts.ParamLocalSource, Required: true}},
		}, f.write),
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceFolder, Name: "move", Help: "fake.op.move", Effect: contracts.EffectWrite,
			Params: []contracts.OperationParam{target, path(true), {Name: "dest", Help: "fake.param.dest", Role: contracts.ParamScopedPath, Required: true}},
		}, f.move),
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceFolder, Name: "count", Help: "fake.op.count", Effect: contracts.EffectRead, Params: []contracts.OperationParam{target},
		}, f.count),
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceFolder, Name: "send", Help: "fake.op.send", Effect: contracts.EffectSend,
			Params: []contracts.OperationParam{target, {Name: "author", Help: "fake.param.author", Role: contracts.ParamValue, OperatorOnly: true}},
		}, f.send),
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceFolder, Name: "purge", Help: "fake.op.purge", Effect: contracts.EffectAdmin, Params: []contracts.OperationParam{target, path(true)},
		}, f.purge),
	).WithHooks(contracts.ConnectorHooks{Holds: f.holds, Forget: f.forget, Tool: f.tool, Sync: f.sync, SyncEvery: f.syncPeriod(), Notify: f.notify, NotifyEvery: f.notifyPeriod(), Acknowledge: f.acknowledge})
}

func (f *Fake) kinds() []contracts.ConnectorKind {
	keyed := contracts.ConnectorKind{Name: KindKeyed, Help: "fake.kind.keyed", SignIn: contracts.SignInKeys, Settings: []contracts.ConnectorSetting{
		{Key: "region", Help: "fake.setting.region"},
		{Key: "secret", Help: "fake.setting.secret", Required: true, Secret: true},
	}}
	keyed.HostSetting, keyed.DefaultHost = f.keyedHostSetting()
	kinds := []contracts.ConnectorKind{
		keyed,
		{Name: KindLinked, Help: "fake.kind.linked", SignIn: contracts.SignInInteractive, Interactive: f.grantSecrets, Linked: true},
		{Name: KindTyped, Help: "fake.kind.typed", SignIn: contracts.SignInInteractive, Interactive: f.grantSecrets, Settings: []contracts.ConnectorSetting{
			{Key: "username", Help: "fake.setting.username", Required: true},
			{Key: "secret", Help: "fake.setting.password", Required: true, Secret: true, SignInOnly: true},
			{Key: "code", Help: "fake.setting.code", Secret: true, SignInOnly: true},
		}},
		{Name: KindPlain, Help: "fake.kind.plain"},
	}
	if endpoint := f.oauthEndpoint(); endpoint.AuthURL != "" {
		kind := contracts.ConnectorKind{Name: KindOAuth, Help: "fake.kind.oauth", SignIn: contracts.SignInOAuth, OAuth: endpoint}
		if endpoint.ClientIDSetting != "" {
			kind.Settings = []contracts.ConnectorSetting{{Key: endpoint.ClientIDSetting, Help: "fake.setting.client_id", Required: true}}
		}
		kinds = append(kinds, kind)
		renewing := contracts.ConnectorKind{
			Name: KindRenewing, Help: "fake.kind.renewing", SignIn: contracts.SignInInteractive, Interactive: f.grantRenewing,
			Renewal: contracts.OAuthEndpoint{TokenURL: endpoint.TokenURL, ClientID: endpoint.ClientID, ClientIDSetting: endpoint.ClientIDSetting},
		}
		renewing.Settings = append(slices.Clone(kind.Settings), contracts.ConnectorSetting{Key: RenewingHost, Help: "fake.setting.host"})
		renewing.HostSetting = RenewingHost
		renewing.Pages, renewing.DefaultHost = f.signInPages()
		kinds = append(kinds, renewing)
	}
	return kinds
}

type instance struct {
	fake *Fake
	dir  string
}

func (f *Fake) keyedHostSetting() (string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.keyedHost == "" {
		return "", ""
	}
	return RenewingHost, f.keyedHost
}

func (f *Fake) signInPages() (contracts.ConnectorPages, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pages, f.defaultHost
}

func (f *Fake) oauthEndpoint() contracts.OAuthEndpoint {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.oauth
}

func (f *Fake) build(ctx context.Context, config contracts.ConnectorConfig, secrets contracts.ConnectorSecrets) (*instance, error) {
	if config.Kind == KindOAuth || config.Kind == KindRenewing {
		access, err := secrets.Secret(ctx, contracts.ConnectorAccessToken)
		if err != nil {
			return nil, err
		}
		f.mu.Lock()
		f.lent = append(f.lent, access.Reveal())
		f.mu.Unlock()
	}
	if config.Kind == KindKeyed {
		secret, err := secrets.Secret(ctx, "secret")
		if err != nil {
			return nil, err
		}
		f.mu.Lock()
		f.lent = append(f.lent, secret.Reveal())
		f.mu.Unlock()
	}
	return &instance{fake: f, dir: filepath.Join(f.root, config.Instance.String())}, nil
}

func (f *Fake) record(operation string, call contracts.OperationCall) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ops = append(f.ops, operation)
	f.calls = append(f.calls, call)
}

func (i *instance) file(call contracts.OperationCall) string {
	return filepath.Join(i.dir, filepath.FromSlash(call.Path("path").String()))
}

type entry struct {
	Path  string `json:"Path"`
	Name  string `json:"Name"`
	Size  int64  `json:"Size"`
	IsDir bool   `json:"IsDir"`
}

func (f *Fake) list(_ context.Context, drive *instance, call contracts.OperationCall) (contracts.OperationOutput, error) {
	f.record("ls", call)
	found, err := os.ReadDir(drive.file(call))
	if errors.Is(err, fs.ErrNotExist) {
		return contracts.OperationOutput{}, contracts.ErrConnectorNotFound
	}
	if err != nil {
		return contracts.OperationOutput{}, err
	}
	entries := make([]entry, 0, len(found))
	for _, item := range found {
		info, err := item.Info()
		if err != nil {
			return contracts.OperationOutput{}, err
		}
		entries = append(entries, entry{Path: item.Name(), Name: item.Name(), Size: info.Size(), IsDir: item.IsDir()})
	}
	f.mu.Lock()
	limit := f.limit
	f.mu.Unlock()
	listed := Listed{Truncated: limit > 0 && len(entries) > limit}
	if listed.Truncated {
		entries = entries[:limit]
	}
	return contracts.OperationOutput{Data: entries, Meta: listed}, nil
}

func listText(view contracts.TextView) (string, error) {
	var entries []entry
	if err := json.Unmarshal(view.Data, &entries); err != nil {
		return "", err
	}
	var listed Listed
	if len(view.Meta) > 0 {
		if err := json.Unmarshal(view.Meta, &listed); err != nil {
			return "", err
		}
	}
	lines := make([]string, 0, len(entries)+1)
	for _, item := range entries {
		if item.IsDir {
			lines = append(lines, item.Name+"/")
			continue
		}
		lines = append(lines, item.Name)
	}
	if listed.Truncated {
		lines = append(lines, Truncated)
	}
	return strings.Join(lines, "\n"), nil
}

func (f *Fake) read(ctx context.Context, drive *instance, call contracts.OperationCall) (contracts.OperationOutput, error) {
	f.record("read", call)
	if err := f.waitHold(ctx); err != nil {
		return contracts.OperationOutput{}, err
	}
	info, err := os.Stat(drive.file(call))
	if errors.Is(err, fs.ErrNotExist) {
		return contracts.OperationOutput{}, contracts.ErrConnectorNotFound
	}
	if err != nil {
		return contracts.OperationOutput{}, err
	}
	if info.IsDir() {
		return contracts.OperationOutput{}, ErrFolder
	}
	file, err := os.Open(drive.file(call))
	return contracts.OperationOutput{Stream: file}, err
}

func (f *Fake) write(_ context.Context, drive *instance, call contracts.OperationCall) (contracts.OperationOutput, error) {
	f.record("write", call)
	f.mu.Lock()
	unsent := f.unsent
	f.mu.Unlock()
	if unsent {
		return contracts.OperationOutput{}, contracts.ErrConnectorUnsent
	}
	source, _ := call.Source("from")
	content, err := io.ReadAll(source)
	if err != nil {
		return contracts.OperationOutput{}, err
	}
	if err := os.MkdirAll(filepath.Dir(drive.file(call)), dirMode); err != nil {
		return contracts.OperationOutput{}, err
	}
	return contracts.OperationOutput{}, os.WriteFile(drive.file(call), content, fileMode)
}

func (f *Fake) move(_ context.Context, drive *instance, call contracts.OperationCall) (contracts.OperationOutput, error) {
	f.record("move", call)
	dest := filepath.Join(drive.dir, filepath.FromSlash(call.Path("dest").String()))
	if err := os.MkdirAll(filepath.Dir(dest), dirMode); err != nil {
		return contracts.OperationOutput{}, err
	}
	return contracts.OperationOutput{}, os.Rename(drive.file(call), dest)
}

func (f *Fake) count(_ context.Context, drive *instance, call contracts.OperationCall) (contracts.OperationOutput, error) {
	f.record("count", call)
	found, err := os.ReadDir(drive.dir)
	if err != nil {
		return contracts.OperationOutput{}, err
	}
	return contracts.OperationOutput{Data: len(found)}, nil
}

func (f *Fake) send(_ context.Context, _ *instance, call contracts.OperationCall) (contracts.OperationOutput, error) {
	f.record("send", call)
	return contracts.OperationOutput{}, nil
}

func (f *Fake) purge(_ context.Context, drive *instance, call contracts.OperationCall) (contracts.OperationOutput, error) {
	f.record("purge", call)
	return contracts.OperationOutput{}, os.RemoveAll(drive.file(call))
}

func (f *Fake) grantSecrets(ctx context.Context, run contracts.SignInRun) (contracts.ConnectorGrant, error) {
	secrets, err := f.signIn(ctx, run)
	return contracts.ConnectorGrant{Secrets: secrets}, err
}

func (f *Fake) grantRenewing(ctx context.Context, run contracts.SignInRun) (contracts.ConnectorGrant, error) {
	secrets, err := f.signIn(ctx, run)
	if err != nil {
		return contracts.ConnectorGrant{}, err
	}
	f.mu.Lock()
	granted := f.granted
	f.mu.Unlock()
	if granted == nil {
		return contracts.ConnectorGrant{Secrets: secrets}, nil
	}
	access, err := contracts.NewConnectorSecret(granted.access)
	if err != nil {
		return contracts.ConnectorGrant{}, err
	}
	refresh, err := contracts.NewConnectorSecret(granted.refresh)
	if err != nil {
		return contracts.ConnectorGrant{}, err
	}
	return contracts.ConnectorGrant{Secrets: secrets, Tokens: &contracts.ConnectorTokens{AccessToken: access, RefreshToken: refresh, Expiry: granted.expiry}}, nil
}

func (f *Fake) signIn(ctx context.Context, run contracts.SignInRun) (map[string]contracts.ConnectorSecret, error) {
	f.mu.Lock()
	f.runs = append(f.runs, run)
	f.mu.Unlock()
	if run.Linked() {
		run.Link(Link+run.Config.Instance.String(), Note)
	}
	if err := f.waitHold(ctx); err != nil {
		return nil, err
	}
	if err := run.Claim(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	hook := f.afterClaim
	f.afterClaim = nil
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	if err := os.MkdirAll(run.Config.Dir, dirMode); err != nil {
		return nil, err
	}
	return make(map[string]contracts.ConnectorSecret), os.WriteFile(filepath.Join(run.Config.Dir, run.Config.Instance.String()+keptSuffix), nil, fileMode)
}

func (f *Fake) holds(_ context.Context, dir string, name contracts.ConnectorName) (bool, error) {
	_, err := os.Stat(filepath.Join(dir, name.String()+keptSuffix))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (f *Fake) forget(_ context.Context, config contracts.ConnectorConfig) error {
	f.mu.Lock()
	broken := f.forgetBroken
	started, release := f.forgetStarted, f.forgetRelease
	f.forgetStarted, f.forgetRelease = nil, nil
	f.mu.Unlock()
	if started != nil {
		close(started)
		<-release
	}
	if broken {
		return ErrForgetDown
	}
	err := os.Remove(filepath.Join(config.Dir, config.Instance.String()+keptSuffix))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// ErrToolDown reports the command of the fake that does not run.
var ErrToolDown = errors.New("the fake command does not run")

// ErrForgetDown is the failure the fake connector gives when its forget is broken.
var ErrForgetDown = errors.New("the fake connector could not forget its files")

func (f *Fake) tool(context.Context, string) (contracts.ConnectorTool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.broken {
		return contracts.ConnectorTool{Command: "fake", Remedy: "fake.remedy"}, ErrToolDown
	}
	return contracts.ConnectorTool{Command: "fake", Version: Version}, nil
}

// SetSync gives the fake connector a sync run by sync every period, before Connector declares it.
func (f *Fake) SetSync(every time.Duration, run func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.syncEvery, f.syncFn = every, run
}

// SetNotify gives the fake connector a notify run by notify every period, before Connector declares it.
func (f *Fake) SetNotify(every time.Duration, run func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notifyEvery, f.notifyFn = every, run
}

// SetAcknowledge gives the fake connector an acknowledge run, called with the identifiers of the notices the host posted.
func (f *Fake) SetAcknowledge(run func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets, []string) error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ackFn = run
}

func (f *Fake) acknowledge(ctx context.Context, config contracts.ConnectorConfig, secrets contracts.ConnectorSecrets, ids []string) error {
	f.mu.Lock()
	run := f.ackFn
	f.mu.Unlock()
	if run == nil {
		return nil
	}
	return run(ctx, config, secrets, ids)
}

func (f *Fake) notifyPeriod() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.notifyEvery
}

func (f *Fake) notify(ctx context.Context, config contracts.ConnectorConfig, secrets contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
	f.mu.Lock()
	run := f.notifyFn
	f.mu.Unlock()
	if run == nil {
		return nil, nil
	}
	return run(ctx, config, secrets)
}

func (f *Fake) syncPeriod() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.syncEvery
}

func (f *Fake) sync(ctx context.Context, config contracts.ConnectorConfig, secrets contracts.ConnectorSecrets) error {
	f.mu.Lock()
	run := f.syncFn
	f.mu.Unlock()
	if run == nil {
		return nil
	}
	return run(ctx, config, secrets)
}

// SetForgetBroken makes the fake connector fail to forget its files while broken is true.
func (f *Fake) SetForgetBroken(broken bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forgetBroken = broken
}

// BreakTool makes the command the fake drives fail to run.
func (f *Fake) BreakTool() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.broken = true
}

func (f *Fake) waitHold(ctx context.Context) error {
	f.mu.Lock()
	hold, held := f.hold, f.held
	f.mu.Unlock()
	if hold == nil {
		return nil
	}
	select {
	case held <- struct{}{}:
	default:
	}
	select {
	case <-hold:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// Hold makes every read and every sign in wait until Release, or until its
// context ends, so a test sees what happens meanwhile. Held receives once
// each time one starts waiting.
func (f *Fake) Hold() (<-chan struct{}, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hold, f.held = make(chan struct{}), make(chan struct{}, 1)
	var once sync.Once
	hold := f.hold
	return f.held, func() { once.Do(func() { close(hold) }) }
}

// HoldForget makes the next forget wait until the returned release runs, whatever its context, and started receives when it waits.
func (f *Fake) HoldForget() (<-chan struct{}, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forgetStarted, f.forgetRelease = make(chan struct{}), make(chan struct{})
	release := f.forgetRelease
	var once sync.Once
	return f.forgetStarted, func() { once.Do(func() { close(release) }) }
}

// RefuseWrites makes every write fail before anything is sent.
func (f *Fake) RefuseWrites() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unsent = true
}

// Put stores content at path of instance.
func (f *Fake) Put(tb testing.TB, name, path, content string) {
	tb.Helper()
	full := filepath.Join(f.root, name, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), dirMode); err != nil {
		tb.Fatalf("make fake folder: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), fileMode); err != nil {
		tb.Fatalf("write fake file: %v", err)
	}
}

// Get reads path of instance, empty when it is absent.
func (f *Fake) Get(tb testing.TB, name, path string) string {
	tb.Helper()
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(f.root, name, filepath.FromSlash(path))))
	if err != nil {
		return ""
	}
	return string(raw)
}

// Ran is the name of every operation the plugin ran, in order.
func (f *Fake) Ran() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.ops)
}

// Calls is every call the plugin received, in order.
func (f *Fake) Calls() []contracts.OperationCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Lent is every secret the host lent an instance it built, in order.
func (f *Fake) Lent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.lent)
}

// SignIns is every sign in the plugin ran, in order.
func (f *Fake) SignIns() []contracts.SignInRun {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.runs)
}

const (
	checkAccess     = "checked-access-token"
	checkRefresh    = "checked-refresh-token"
	checkRefreshKey = "refresh_token"
	checkInstance   = "checked"
)

// CheckOAuth fails tb unless every OAuth kind of connector builds from its
// access token alone: the plugin's build asks the secrets for
// [contracts.ConnectorAccessToken] and for nothing else, and the refresh token
// the host keeps never reaches it.
func CheckOAuth(tb testing.TB, connector *contracts.Connector) {
	tb.Helper()
	name, err := contracts.ParseConnectorName(checkInstance)
	if err != nil {
		tb.Fatalf("ParseConnectorName: %v", err)
	}
	kinds := connector.Kinds()
	for index := range kinds {
		if kinds[index].SignIn != contracts.SignInOAuth {
			continue
		}
		source := &checkedSecrets{values: map[string]string{contracts.ConnectorAccessToken: checkAccess, checkRefreshKey: checkRefresh}}
		config := contracts.ConnectorConfig{Instance: name, Kind: kinds[index].Name, Dir: tb.TempDir()}
		if _, err := connector.Build(context.Background(), config, source); err != nil {
			tb.Fatalf("Build of the OAuth kind %s = %v", kinds[index].Name, err)
		}
		if !slices.Equal(source.asked, []string{contracts.ConnectorAccessToken}) {
			tb.Fatalf("the OAuth kind %s asked for %q, want only %q", kinds[index].Name, source.asked, contracts.ConnectorAccessToken)
		}
	}
}

type checkedSecrets struct {
	values map[string]string
	asked  []string
}

func (s *checkedSecrets) Secret(_ context.Context, key string) (contracts.ConnectorSecret, error) {
	s.asked = append(s.asked, key)
	value, held := s.values[key]
	if !held {
		return contracts.ConnectorSecret{}, contracts.ErrConnectorSecretMissing
	}
	return contracts.NewConnectorSecret(value)
}

func (s *checkedSecrets) Replace(context.Context, string, contracts.ConnectorSecret) error {
	return contracts.ErrUndeclaredSecret
}
