package usage

import (
	"context"
	"log/slog"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// TurnJournal is where the turns of the sessions are written down, and the clock they are dated by.
type TurnJournal interface {
	LocalNow() time.Time
	Records(rng Range) ([]Record, error)
	RecordsFrom(since time.Time) ([]Record, error)
}

// LimitReadings asks the vendors what is left on the accounts. ReadRecent may answer from an older reading.
type LimitReadings interface {
	Read(ctx context.Context, targets []Target) []AccountLimits
	ReadRecent(ctx context.Context, targets []Target) []AccountLimits
	Known(targets []Target) []AccountLimits
}

// TranscriptTotals counts what the vendors wrote down on their own. Scan reads the sources again, View answers from the last scan.
type TranscriptTotals interface {
	Scan(ctx context.Context, sources []TranscriptSource) error
	View(since time.Time) TranscriptView
}

// PriceList is the published prices. Refresh fetches them again when they are due, Book holds the last ones fetched.
type PriceList interface {
	Refresh(ctx context.Context) error
	Book() PriceBook
}

// Needs is what a Reporter reads. Ledger and Limits are required. Without Transcripts
// and Prices the ledger alone is counted, at the costs it holds. Any function may be left
// out: nothing is then reported of what it would answer.
type Needs struct {
	Ledger        TurnJournal
	Limits        LimitReadings
	Transcripts   TranscriptTotals
	Prices        PriceList
	Targets       func() []Target
	Homes         func() []TranscriptSource
	ProjectCounts func() map[AccountKey][]string
	AccountLabels func() map[AccountKey]string
	DefaultVendor func() string
	LinkedPerson  func() string
	Log           *slog.Logger
}

func (n Needs) orNothing() Needs {
	if n.Targets == nil {
		n.Targets = func() []Target { return nil }
	}
	if n.Homes == nil {
		n.Homes = func() []TranscriptSource { return nil }
	}
	if n.ProjectCounts == nil {
		n.ProjectCounts = func() map[AccountKey][]string { return nil }
	}
	if n.AccountLabels == nil {
		n.AccountLabels = func() map[AccountKey]string { return nil }
	}
	if n.DefaultVendor == nil {
		n.DefaultVendor = func() string { return "" }
	}
	if n.LinkedPerson == nil {
		n.LinkedPerson = func() string { return "" }
	}
	if n.Log == nil {
		n.Log = slog.New(slog.DiscardHandler)
	}
	return n
}

// Reporter answers what was spent and what is left, from the ledger, the vendor
// transcripts and the limits of the accounts.
type Reporter struct {
	needs Needs
}

// NewReporter builds a Reporter over what it reads.
func NewReporter(needs Needs) *Reporter {
	return &Reporter{needs: needs.orNothing()}
}

// Report is the usage the query covers. The limits are read while the ledger is.
func (r *Reporter) Report(ctx context.Context, query Query) Snapshot {
	read := make(chan []AccountLimits, 1)
	go func() { read <- r.needs.Limits.ReadRecent(ctx, r.targets(query)) }()
	views := r.ledgerViews(query.Range)
	if views.rangedErr != nil {
		r.needs.Log.Warn("usage ledger not read whole", "err", views.rangedErr)
	}
	now := r.needs.Ledger.LocalNow()
	spend, notes := r.spend(views.ranged, query, now)
	if previous, covered := r.previousCost(query, now); covered {
		spend.PreviousCost = &previous
	}
	limits := <-read
	r.attachAccountFacts(limits)
	tallied := AttachTallies(limits, views.week)
	if tallied && views.weekErr != nil {
		r.needs.Log.Warn("usage ledger of the week not read whole, the local tallies are short", "err", views.weekErr)
	}
	return Snapshot{
		At:                 now,
		Range:              query.Range,
		Account:            query.Account,
		Vendor:             query.Vendor,
		Limits:             limits,
		NextTurn:           NextTurnOf(limits, r.needs.DefaultVendor()),
		Spend:              spend,
		Foot:               r.foot(),
		LedgerTruncated:    views.rangedErr != nil || (tallied && views.weekErr != nil),
		TranscriptsPending: notes.pending,
		Unreadable:         notes.unreadable,
		PricesMissing:      !notes.priced,
	}
}

// Limits reads the limits of every account.
func (r *Reporter) Limits(ctx context.Context) []AccountLimits {
	return r.needs.Limits.Read(ctx, r.targets(Query{}))
}

// KnownLimits is what the accounts already show, with the projects and labels they have, without asking any vendor.
func (r *Reporter) KnownLimits() []AccountLimits {
	limits := r.needs.Limits.Known(r.targets(Query{}))
	r.attachAccountFacts(limits)
	return limits
}

// Balance chooses the account a new session of a vendor starts on, from the limits read
// again for every account of that vendor, its default account first.
func (r *Reporter) Balance(ctx context.Context, vendor, planned string) Choice {
	targets := slices.DeleteFunc(r.targets(Query{}), func(target Target) bool {
		return target.Vendor != vendor
	})
	return ChooseAccount(planned, r.needs.Limits.Read(ctx, defaultFirst(targets)))
}

// Warm reads the ledger and the limits once, so the first report finds them ready.
func (r *Reporter) Warm(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	if _, err := r.needs.Ledger.Records(DefaultRange()); err != nil && ctx.Err() == nil {
		r.needs.Log.Warn("usage ledger not read whole", "err", err)
	}
	if ctx.Err() != nil {
		return
	}
	r.Limits(ctx)
}

// Refresh brings the price list and the totals of the transcripts up to date.
func (r *Reporter) Refresh(ctx context.Context) {
	if r.needs.Prices != nil {
		if err := r.needs.Prices.Refresh(ctx); err != nil && ctx.Err() == nil {
			r.needs.Log.Warn("usage: price list not refreshed", "err", err)
		}
	}
	if r.needs.Transcripts != nil {
		if err := r.needs.Transcripts.Scan(ctx, r.needs.Homes()); err != nil && ctx.Err() == nil {
			r.needs.Log.Warn("usage: transcripts not read", "err", err)
		}
	}
}

// DaySpend is what the turns of the last 24 hours cost, those paid by a subscription counted only when asked.
func (r *Reporter) DaySpend(countSubscriptions bool) (float64, error) {
	records, err := r.needs.Ledger.Records(Range24h)
	r.price(records)
	return CountedSpend(ChargesOf(records), countSubscriptions).Cost, err
}

// OldestDaySpend is when the oldest turn of the last 24 hours ran, false when there is none or the ledger is unreadable.
func (r *Reporter) OldestDaySpend() (time.Time, bool) {
	records, err := r.needs.Ledger.Records(Range24h)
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

func (r *Reporter) targets(query Query) []Target {
	return slices.DeleteFunc(r.needs.Targets(), func(target Target) bool {
		return !query.matches(target.Vendor, string(target.Account))
	})
}

type ledgerViews struct {
	ranged    []Record
	week      []Record
	rangedErr error
	weekErr   error
}

func (r *Reporter) ledgerViews(rng Range) ledgerViews {
	ledger := r.needs.Ledger
	if rng.Span() >= Range7d.Span() {
		records, err := ledger.Records(rng)
		return ledgerViews{ranged: records, week: RecordsSince(records, ledger.LocalNow().Add(-Range7d.Span())), rangedErr: err, weekErr: err}
	}
	week, weekErr := ledger.Records(Range7d)
	if weekErr == nil {
		return ledgerViews{ranged: RecordsSince(week, ledger.LocalNow().Add(-rng.Span())), week: week}
	}
	ranged, err := ledger.Records(rng)
	return ledgerViews{ranged: ranged, week: week, rangedErr: err, weekErr: weekErr}
}

func (r *Reporter) spend(ledger []Record, query Query, now time.Time) (Spend, transcriptState) {
	kept := query.filter(ledger)
	rows := SessionRows(kept)
	records, notes := r.withTranscripts(kept, query, query.Range.Since(now))
	r.priceCompactions(records)
	spend := Summarize(records, query.Range, now, query.Account)
	spend.Rows = rows
	spend.Tools = ToolRows(kept)
	return spend, notes
}

func (r *Reporter) foot() contracts.Foot {
	records, err := r.needs.Ledger.RecordsFrom(DayStart(r.needs.Ledger.LocalNow()))
	if err != nil {
		r.needs.Log.Warn("usage: today not read whole, its spend is short", "err", err)
	}
	r.price(records)
	return contracts.Foot{
		SpendToday:   CountedSpend(ChargesOf(records), true).Cost,
		LinkedPerson: r.needs.LinkedPerson(),
	}
}

func (r *Reporter) price(records []Record) {
	if r.needs.Prices == nil {
		return
	}
	book := r.needs.Prices.Book()
	book.Price(records)
}

func (r *Reporter) priceCompactions(records []Record) {
	var book PriceBook
	if r.needs.Prices != nil {
		book = r.needs.Prices.Book()
	}
	book.PriceCompactions(records)
}

type transcriptState struct {
	pending    bool
	unreadable int
	priced     bool
}

func (r *Reporter) withTranscripts(kept []Record, query Query, since time.Time) ([]Record, transcriptState) {
	if r.needs.Transcripts == nil || r.needs.Prices == nil {
		return kept, transcriptState{priced: true}
	}
	view := r.needs.Transcripts.View(since)
	records := slices.DeleteFunc(kept, func(record Record) bool {
		return record.Compaction == nil && view.Covered[AccountKey{Vendor: record.Vendor, Account: record.Account}]
	})
	book := r.needs.Prices.Book()
	book.Price(view.Records)
	return append(records, query.filter(view.Records)...), transcriptState{
		pending:    !view.Scanned,
		unreadable: view.Unreadable,
		priced:     !book.Empty() || len(view.Records) == 0,
	}
}

func (r *Reporter) attachAccountFacts(limits []AccountLimits) {
	counts := r.needs.ProjectCounts()
	labels := r.needs.AccountLabels()
	for index := range limits {
		key := AccountKey{Vendor: limits[index].Vendor, Account: limits[index].Account}
		limits[index].Projects = counts[key]
		limits[index].Label = labels[key]
	}
}

func (r *Reporter) previousCost(query Query, now time.Time) (float64, bool) {
	end := query.Range.previousEnd(now)
	since := query.Range.Since(end)
	if truncDay(since).Before(truncDay(now.Add(-Retention))) {
		return 0, false
	}
	ledger, err := r.needs.Ledger.RecordsFrom(since)
	if err != nil {
		return 0, false
	}
	window, notes := r.withTranscripts(query.filter(ledger), query, since)
	if notes.pending || notes.unreadable > 0 {
		return 0, false
	}
	window = slices.DeleteFunc(window, func(record Record) bool {
		return record.Time.Before(since) || !record.Time.Before(end)
	})
	return Summarize(window, query.Range, end, query.Account).Cost, true
}
