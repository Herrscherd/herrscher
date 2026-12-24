package host

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	transcriptIndexFile = "transcripts.json"
	pricesFile          = "prices.json"
	transcriptScanEvery = time.Minute
)

// Parameter names of the usage command, shared by its declaration, the client parser and the client daemon call.
const (
	usageName         = "usage"
	UsageParamRange   = "range"
	UsageParamAccount = "account"
	UsageParamVendor  = "vendor"
)

func usageDir(partDir string) string {
	return filepath.Join(partDir, "usage")
}

func (h *hub) recordUsage(ctx context.Context, sess state.Session, records []usage.Record) {
	h.recordUsageWith(ctx, h.persists, sess, records)
}

func (h *hub) recordUsageWith(ctx context.Context, persists *persistWrites, sess state.Session, records []usage.Record) {
	h.usageLedger().record(ctx, persists, h.sessionLanguageSource(sess.Name), sess, records)
}

func (h *hub) usageLedger() usageLedger {
	return usageLedger{partDir: h.partDir, current: h.st, messages: h.messages, warnings: h.warnings, log: h.log}
}

type usageLedger struct {
	partDir  string
	current  *state.State
	messages *clitext.Messages
	warnings io.Writer
	log      *slog.Logger
}

func (l usageLedger) record(ctx context.Context, persists *persistWrites, lang languageSource, sess state.Session, records []usage.Record) {
	end := persists.begin()
	defer end()
	ledger := usage.Ledger{Dir: usageDir(l.partDir), Now: time.Now, Log: l.log}
	if err := ledger.Append(context.WithoutCancel(ctx), stampUsage(records, l.current, sess, func(connID string) bool { return storedTokens().Holds(ctx, connID) })); err != nil {
		warnLiveCaused(l.messages, l.warnings, lang, err, clitext.WarnSessionUsage, map[string]any{clitext.ParamName: sess.Name})
	}
}

func (l usageLedger) oneShotRecorder(runtime oneShotSeedRuntime) func(context.Context, state.Session, []usage.Record) {
	return func(ctx context.Context, sess state.Session, records []usage.Record) {
		l.record(ctx, runtime.persists, runtime.languageOf(sess), sess, records)
	}
}

const connectionLabelPrefix = "connection:"

func stampUsage(records []usage.Record, current *state.State, sess state.Session, holdsToken func(connID string) bool) []usage.Record {
	vendor, account, connection, person, project := sess.Vendor, sess.Account, sess.Connection, sess.Person, sess.Project
	if live, ok := current.FindSession(sess.Name); ok {
		vendor, account, connection, person, project = live.Vendor, live.Account, live.Connection, live.Person, live.Project
	}
	if account == "" && connection != "" && holdsToken(connection) {
		account = connectionLabelPrefix + connection
	}
	subscription := current.ConnectionSubscription(connection)
	for index := range records {
		records[index].Vendor = vendor
		records[index].Account = account
		records[index].Person = person
		records[index].Connection = connection
		records[index].Project = project
		records[index].Subscription = subscription
	}
	return records
}

type usageSource struct {
	linkedPerson    func() string
	ledger          usage.Ledger
	limits          *usage.LimitsCache
	accounts        accounts.Store
	transcripts     *usage.TranscriptIndex
	prices          *usage.PriceSource
	models          *modelcatalog.Discovery
	mu              sync.Mutex
	reported        map[string]bool
	defaultVendor   func() string
	projectSessions func() []state.Session
}

func defaultModelVendor(defaultCmd string, models *modelcatalog.Discovery) func() string {
	return func() string {
		modelID := envx.Getenv(modelcatalog.EnvDefaultModel)
		if modelID == "" {
			return ""
		}
		vendor, err := launchVendor(models, "", modelID, defaultCmd)
		if err != nil {
			slog.Warn("usage: default model vendor not resolved", "err", err)
			return ""
		}
		return vendor
	}
}

func newUsageSource(messages *clitext.Messages, partDir string, log *slog.Logger) *usageSource {
	store, err := accountStore(messages, BackendRequest{})
	if err != nil {
		slog.Warn("usage: account store unavailable", "err", err)
	}
	return &usageSource{
		ledger:      usage.Ledger{Dir: usageDir(partDir), Now: time.Now, Days: &usage.DayCache{}, Log: log},
		limits:      newLimitsCache(),
		accounts:    store,
		transcripts: &usage.TranscriptIndex{Path: filepath.Join(usageDir(partDir), transcriptIndexFile), Now: time.Now, Log: log},
	}
}

func (s *usageSource) startWatch(ctx context.Context) func() {
	watchCtx, stop := context.WithCancel(ctx)
	var running sync.WaitGroup
	running.Go(func() { s.watch(watchCtx) })
	running.Go(func() { s.warm(watchCtx) })
	return func() {
		stop()
		running.Wait()
	}
}

func (s *usageSource) warm(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	if _, err := s.ledger.Records(usage.DefaultRange()); err != nil && ctx.Err() == nil {
		slog.Warn("usage ledger not read whole", "err", err)
	}
	if ctx.Err() != nil {
		return
	}
	s.limits.Read(ctx, s.targets(usageQuery{}))
}

func (s *usageSource) watch(ctx context.Context) {
	ticker := time.NewTicker(transcriptScanEvery)
	defer ticker.Stop()
	for {
		if err := s.prices.Refresh(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("usage: price list not refreshed", "err", err)
		}
		if err := s.transcripts.Scan(ctx, s.transcriptSources()); err != nil && ctx.Err() == nil {
			slog.Warn("usage: transcripts not read", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *usageSource) transcriptSources() []usage.TranscriptSource {
	var sources []usage.TranscriptSource
	for _, vendor := range declaration.Kinds(declaration.HasTranscripts) {
		if home := nativeHome(vendor); home != "" {
			sources = append(sources, usage.TranscriptSource{Vendor: vendor, Home: home})
		}
	}
	profiles, err := s.accounts.List()
	if err != nil {
		slog.Warn("usage: account profiles unreadable", "err", err)
	}
	for _, profile := range profiles {
		sources = append(sources, usage.TranscriptSource{Vendor: profile.Vendor, Account: profile.Name, Home: profile.Dir})
	}
	return sources
}

func nativeHome(vendor string) string {
	name, err := declaration.HomeEnv(vendor)
	if err != nil {
		return ""
	}
	if home := envx.Getenv(name); home != "" {
		return home
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(user, "."+vendor)
}

type usageQuery struct {
	rng     usage.Range
	account usage.AccountKey
	vendor  string
}

func (q usageQuery) matches(vendor, account string) bool {
	return (q.vendor == "" || vendor == q.vendor) && q.account.Matches(vendor, account)
}

func (q usageQuery) keeps(record usage.Record) bool {
	return q.matches(record.Vendor, record.Account)
}

func (q usageQuery) filter(records []usage.Record) []usage.Record {
	return slices.DeleteFunc(slices.Clone(records), func(record usage.Record) bool {
		return !q.keeps(record)
	})
}

func (s *usageSource) run(ctx context.Context, query usageQuery) usage.Snapshot {
	read := make(chan []usage.AccountLimits, 1)
	go func() { read <- s.limits.ReadRecent(ctx, s.targets(query)) }()
	views := s.ledgerViews(query.rng)
	if views.rangedErr != nil {
		slog.Warn("usage ledger not read whole", "err", views.rangedErr)
	}
	now := s.ledger.LocalNow()
	spend, notes := s.spend(views.ranged, query, now)
	limits := <-read
	s.countProjects(limits)
	tallied := usage.AttachTallies(limits, views.week)
	if tallied && views.weekErr != nil {
		slog.Warn("usage ledger of the week not read whole, the local tallies are short", "err", views.weekErr)
	}
	return usage.Snapshot{
		At:                 now,
		Range:              query.rng,
		Account:            query.account,
		Vendor:             query.vendor,
		Limits:             limits,
		NextTurn:           s.nextTurn(limits),
		Spend:              spend,
		Foot:               s.foot(),
		LedgerTruncated:    views.rangedErr != nil || (tallied && views.weekErr != nil),
		TranscriptsPending: notes.pending,
		Unreadable:         notes.unreadable,
		PricesMissing:      !notes.priced,
	}
}

type ledgerViews struct {
	ranged    []usage.Record
	week      []usage.Record
	rangedErr error
	weekErr   error
}

func (s *usageSource) ledgerViews(rng usage.Range) ledgerViews {
	if rng.Span() >= usage.Range7d.Span() {
		records, err := s.ledger.Records(rng)
		return ledgerViews{ranged: records, week: usage.RecordsSince(records, s.ledger.Now().Add(-usage.Range7d.Span())), rangedErr: err, weekErr: err}
	}
	week, weekErr := s.ledger.Records(usage.Range7d)
	if weekErr == nil {
		return ledgerViews{ranged: usage.RecordsSince(week, s.ledger.Now().Add(-rng.Span())), week: week}
	}
	ranged, err := s.ledger.Records(rng)
	return ledgerViews{ranged: ranged, week: week, rangedErr: err, weekErr: weekErr}
}

func (s *usageSource) nextTurn(limits []usage.AccountLimits) *usage.NextTurn {
	if s.defaultVendor == nil {
		return nil
	}
	return usage.NextTurnOf(limits, s.defaultVendor())
}

func (s *usageSource) spend(ledger []usage.Record, query usageQuery, now time.Time) (usage.Spend, transcriptState) {
	kept := query.filter(ledger)
	rows := usage.SessionRows(kept)
	records, notes := s.withTranscripts(kept, query, query.rng.Since(now))
	s.priceCompactions(records)
	spend := usage.Summarize(records, query.rng, now, query.account)
	spend.Rows = rows
	spend.Tools = usage.ToolRows(kept)
	return spend, notes
}

func (s *usageSource) todaySpend() (float64, error) {
	records, err := s.ledger.RecordsFrom(usage.DayStart(s.ledger.LocalNow()))
	if s.prices != nil {
		book := s.prices.Book()
		book.Price(records)
	}
	return usage.CountedSpend(usage.ChargesOf(records), true).Cost, err
}

func (s *usageSource) foot() contracts.Foot {
	var foot contracts.Foot
	today, err := s.todaySpend()
	if err != nil {
		slog.Warn("usage: today not read whole, its spend is short", "err", err)
	}
	foot.SpendToday = today
	if s.linkedPerson != nil {
		foot.LinkedPerson = s.linkedPerson()
	}
	return foot
}

func (s *usageSource) daySpend(countSubscriptions bool) (float64, error) {
	records, err := s.dayRecords()
	return usage.CountedSpend(usage.ChargesOf(records), countSubscriptions).Cost, err
}

func (s *usageSource) dayRecords() ([]usage.Record, error) {
	records, err := s.ledger.Records(usage.Range24h)
	if s.prices != nil {
		book := s.prices.Book()
		book.Price(records)
	}
	return records, err
}

func (s *usageSource) oldestDaySpend() (time.Time, bool) {
	records, err := s.dayRecords()
	if err != nil || len(records) == 0 {
		return time.Time{}, false
	}
	oldest := records[0].Time
	for index := 1; index < len(records); index++ {
		if records[index].Time.Before(oldest) {
			oldest = records[index].Time
		}
	}
	return oldest, true
}

func (s *usageSource) priceCompactions(records []usage.Record) {
	var book usage.PriceBook
	if s.prices != nil {
		book = s.prices.Book()
	}
	book.PriceCompactions(records)
}

type transcriptState struct {
	pending    bool
	unreadable int
	priced     bool
}

func (s *usageSource) withTranscripts(kept []usage.Record, query usageQuery, since time.Time) ([]usage.Record, transcriptState) {
	if s.transcripts == nil || s.prices == nil {
		return kept, transcriptState{priced: true}
	}
	view := s.transcripts.View(since)
	records := slices.DeleteFunc(kept, func(record usage.Record) bool {
		return record.Compaction == nil && view.Covered[usage.AccountKey{Vendor: record.Vendor, Account: record.Account}]
	})
	book := s.prices.Book()
	book.Price(view.Records)
	return append(records, query.filter(view.Records)...), transcriptState{
		pending:    !view.Scanned,
		unreadable: view.Unreadable,
		priced:     !book.Empty() || len(view.Records) == 0,
	}
}

func (s *usageSource) countProjects(limits []usage.AccountLimits) {
	if s.projectSessions == nil {
		return
	}
	profiles, err := s.accounts.List()
	if err != nil {
		slog.Warn("usage: account profiles unreadable, project counts may read zero", "err", err)
	}
	counts := projectCountsByAccount(s.projectSessions(), profiles)
	for index := range limits {
		limits[index].ProjectCount = counts[usage.AccountKey{Vendor: limits[index].Vendor, Account: limits[index].Account}]
	}
}

func (s *usageSource) targets(query usageQuery) []usage.Target {
	profiles, err := s.accounts.List()
	if err != nil {
		slog.Warn("usage: account profiles unreadable", "err", err)
	}
	var targets []usage.Target
	backends := contracts.Default.Backends()
	for index := range backends {
		plugin := backends[index]
		if plugin.Limits == nil {
			continue
		}
		kind := plugin.Manifest.Kind
		targets = append(targets, limitTarget(plugin, "", false, envGetter(nil), s.models))
		for _, profile := range profiles {
			if profile.Vendor != kind {
				continue
			}
			env, envErr := declaration.ProfileEnv(kind, profile.Dir)
			if envErr != nil {
				s.reportProfileEnv(kind, profile.Name, envErr)
				continue
			}
			targets = append(targets, limitTarget(plugin, contracts.ProfileName(profile.Name), profile.Default, envGetter(env), s.models))
		}
	}
	return slices.DeleteFunc(targets, func(target usage.Target) bool {
		return !query.matches(target.Vendor, string(target.Account))
	})
}

func (s *usageSource) reportProfileEnv(vendor, profile string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := vendor + ":" + profile
	if s.reported[key] {
		return
	}
	if s.reported == nil {
		s.reported = make(map[string]bool)
	}
	s.reported[key] = true
	slog.Warn("usage: profile env unavailable", "vendor", vendor, "profile", profile, "err", err)
}

func newLimitsCache() *usage.LimitsCache {
	return &usage.LimitsCache{Now: time.Now, Timeout: limitsTimeout(os.Getenv)}
}

func limitTarget(plugin contracts.Plugin, account contracts.ProfileName, isDefault bool, getenv func(string) string, models *modelcatalog.Discovery) usage.Target {
	return usage.Target{
		Vendor:  plugin.Manifest.Kind,
		Account: account,
		Default: isDefault,
		Read:    limitReader(plugin, getenv, models),
		Access:  contracts.ProbeAccess{Getenv: getenv, Account: account},
		Auth:    authModeOf(plugin.Manifest.Kind, getenv),
	}
}

func authModeOf(kind string, getenv func(string) string) usage.AuthMode {
	decl, declared := declaration.Token(kind)
	if declared && getenv(decl.Env) != "" {
		return usage.AuthKey
	}
	return usage.AuthSubscription
}

func limitReader(plugin contracts.Plugin, getenv func(string) string, models *modelcatalog.Discovery) contracts.LimitReader {
	backends := contracts.Default.Backends()
	return func(ctx context.Context, access contracts.ProbeAccess) (contracts.LimitReport, error) {
		cfg, err := contracts.Resolve(plugin.Manifest.Config, getenv)
		if err != nil {
			return contracts.LimitReport{}, err
		}
		access.Config = cfg
		return plugin.Limits(ctx, models.ProbeAccess(backends, plugin.Manifest.Kind, access))
	}
}

func usageNode(source *usageSource) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(usageName)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		rng, err := usageRange(input)
		if err != nil {
			return contracts.Result{}, err
		}
		key, err := usageAccount(input)
		if err != nil {
			return contracts.Result{}, err
		}
		vendor, given := input.Lookup(UsageParamVendor)
		if given && vendor == "" {
			return contracts.Result{}, usage.ErrEmptyValue
		}
		snapshot := source.run(ctx, usageQuery{rng: rng, account: key, vendor: vendor})
		raw, encodeErr := usage.Encode(snapshot)
		return cli.Data(string(raw), encodeErr)
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads).Bound(maxLimitsTimeout).
		ValueParam(UsageParamRange, clitext.CmdParamUsageRange, false).
		ValueParam(UsageParamAccount, clitext.CmdParamUsageAccount, false).
		ValueParam(UsageParamVendor, clitext.CmdParamUsageVendor, false), nil
}

// ParseUsage analyses the usage arguments against the declaration of the usage command, without any daemon state.
func ParseUsage(messages *clitext.Messages, args []string) (contracts.Input, error) {
	node, err := usageNode(nil)
	if err != nil {
		return contracts.Input{}, err
	}
	_, input, err := cli.ParseNode(messages, node, append([]string{usageName}, args...))
	return input, err
}

func usageRange(input contracts.Input) (usage.Range, error) {
	text, given := input.Lookup(UsageParamRange)
	if !given {
		return usage.DefaultRange(), nil
	}
	if text == "" {
		return 0, usage.ErrEmptyValue
	}
	return usage.ParseRange(text)
}

func usageAccount(input contracts.Input) (usage.AccountKey, error) {
	text, given := input.Lookup(UsageParamAccount)
	if given && text == "" {
		return usage.AccountKey{}, usage.ErrEmptyValue
	}
	return usage.ParseAccountKey(text)
}
