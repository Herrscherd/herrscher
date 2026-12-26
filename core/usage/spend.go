package usage

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// AccountKey names one account of a vendor, the native one having an empty name. The
// zero key matches every account.
type AccountKey struct {
	Vendor  string `json:"vendor,omitempty"`
	Account string `json:"account,omitempty"`
}

// ParseAccountKey reads "vendor:name", the name "native" standing for the native account.
// The empty text is the zero key.
func ParseAccountKey(text string) (AccountKey, error) {
	if text == "" {
		return AccountKey{}, nil
	}
	vendor, name, ok := strings.Cut(text, ":")
	if !ok || vendor == "" || name == "" {
		return AccountKey{}, fmt.Errorf("account %q: %w", text, ErrUnknownValue)
	}
	if name == contracts.NativeProfile {
		name = ""
	}
	return AccountKey{Vendor: vendor, Account: name}, nil
}

// String writes the account the way the usage command takes it, vendor:name, native for the vendor's own account.
func (k AccountKey) String() string {
	if k.Vendor == "" {
		return ""
	}
	name := k.Account
	if name == "" {
		name = contracts.NativeProfile
	}
	return k.Vendor + ":" + name
}

// Matches tells whether the account of a vendor is the one the key names, the zero key naming every account.
func (k AccountKey) Matches(vendor, account string) bool {
	return k.Vendor == "" || (vendor == k.Vendor && account == k.Account)
}

// Spend is what the records of a period cost and carry, in total and split by account
// and by model.
type Spend struct {
	Cost         float64        `json:"cost"`
	Sessions     int            `json:"sessions"`
	Tokens       Tokens         `json:"tokens"`
	Buckets      []Bucket       `json:"buckets"`
	Accounts     []Share        `json:"accounts,omitempty"`
	Models       []Share        `json:"models,omitempty"`
	Projects     []ProjectShare `json:"projects,omitempty"`
	Rows         []SessionRow   `json:"sessionRows,omitempty"`
	Tools        []ToolRow      `json:"toolOutputs,omitempty"`
	Split        CostSplit      `json:"split,omitzero"`
	Saved        float64        `json:"saved,omitempty"`
	Unpriced     []string       `json:"unpriced,omitempty"`
	Stages       []StageUsage   `json:"stages,omitempty"`
	PreviousCost *float64       `json:"previousCost,omitempty"`
}

func (s *Spend) empty() bool {
	return s.Sessions == 0 && len(s.Models) == 0
}

// Tokens counts the tokens of a period by type.
type Tokens struct {
	In          int64 `json:"in"`
	Out         int64 `json:"out"`
	CacheRead   int64 `json:"cacheRead"`
	CacheCreate int64 `json:"cacheCreate"`
}

// Total is every token of the period, cached or not.
func (t Tokens) Total() int64 {
	return t.In + t.Out + t.CacheRead + t.CacheCreate
}

// Bucket is the cost of one hour, for a 24 h period, or of one day otherwise.
type Bucket struct {
	Start  time.Time `json:"start"`
	Cost   float64   `json:"cost"`
	Vendor string    `json:"vendor,omitempty"`
}

// ProjectShare is the cost and tokens of one project, the sessions without a project grouped under the empty name.
type ProjectShare struct {
	Project string  `json:"project,omitempty"`
	Cost    float64 `json:"cost"`
	Tokens  int64   `json:"tokens"`
}

// Share is the cost and tokens of one account or one model.
type Share struct {
	Vendor  string  `json:"vendor,omitempty"`
	Account string  `json:"account,omitempty"`
	Model   string  `json:"model,omitempty"`
	Cost    float64 `json:"cost"`
	Tokens  int64   `json:"tokens"`
}

// Summarize totals the records of the period that the key matches, counting back from
// now.
func Summarize(records []Record, rng Range, now time.Time, key AccountKey) Spend {
	step := bucketStep(rng)
	start := bucketStart(rng.Since(now), rng)
	count := bucketIndex(start, step, now) + 1
	totals := spendTotals{
		spend:    Spend{Buckets: make([]Bucket, count)},
		start:    start,
		step:     step,
		vendors:  make([]map[string]float64, count),
		sessions: make(map[string]bool),
		unpriced: make(map[string]bool),
		accounts: make(map[AccountKey]Share),
		models:   make(map[string]Share),
		projects: make(map[string]ProjectShare),
	}
	for index := range totals.spend.Buckets {
		totals.spend.Buckets[index].Start = bucketAt(start, step, index)
	}
	for index := range records {
		if records[index].Compaction == nil && key.Matches(records[index].Vendor, records[index].Account) {
			totals.add(&records[index])
		}
	}
	spend := totals.done()
	spend.Stages = stageUsages(records, rng.Since(now), key)
	return spend
}

type spendTotals struct {
	spend    Spend
	start    time.Time
	step     time.Duration
	vendors  []map[string]float64
	sessions map[string]bool
	unpriced map[string]bool
	accounts map[AccountKey]Share
	models   map[string]Share
	projects map[string]ProjectShare
}

func (t *spendTotals) add(record *Record) {
	spend := &t.spend
	spend.Cost += record.Cost
	spend.Split = spend.Split.plus(record.Split)
	spend.Saved += record.Saved
	spend.Tokens = spend.Tokens.plus(recordTokens(*record))
	if record.Session != "" {
		t.sessions[record.Session] = true
	}
	if record.Unpriced {
		t.unpriced[record.Model] = true
	}
	if bucket := bucketIndex(t.start, t.step, record.Time); bucket >= 0 && bucket < len(spend.Buckets) {
		spend.Buckets[bucket].Cost += record.Cost
		t.addVendorCost(bucket, record.Vendor, record.Cost)
	}
	account := AccountKey{Vendor: record.Vendor, Account: record.Account}
	accountShare := t.accounts[account]
	accountShare.Vendor, accountShare.Account = record.Vendor, record.Account
	accountShare.Cost += record.Cost
	accountShare.Tokens += tokensOf(*record)
	t.accounts[account] = accountShare
	modelShare := t.models[record.Model]
	modelShare.Model = record.Model
	modelShare.Cost += record.Cost
	modelShare.Tokens += tokensOf(*record)
	t.models[record.Model] = modelShare
	projectShare := t.projects[record.Project]
	projectShare.Project = record.Project
	projectShare.Cost += record.Cost
	projectShare.Tokens += tokensOf(*record)
	t.projects[record.Project] = projectShare
}

func (t *spendTotals) addVendorCost(bucket int, vendor string, cost float64) {
	if t.vendors[bucket] == nil {
		t.vendors[bucket] = make(map[string]float64)
	}
	t.vendors[bucket][vendor] += cost
}

func (t *spendTotals) done() Spend {
	for index := range t.spend.Buckets {
		t.spend.Buckets[index].Vendor = leadingVendor(t.vendors[index])
	}
	t.spend.Sessions = len(t.sessions)
	t.spend.Accounts = sortedShares(t.accounts)
	t.spend.Models = sortedShares(t.models)
	t.spend.Projects = sortedProjects(t.projects)
	t.spend.Unpriced = slices.Sorted(maps.Keys(t.unpriced))
	return t.spend
}

func tokensOf(record Record) int64 {
	return record.In + record.Out + record.CacheRead + record.CacheCreate
}

func sortedShares[K comparable](shares map[K]Share) []Share {
	out := make([]Share, 0, len(shares))
	for _, share := range shares {
		out = append(out, share)
	}
	slices.SortFunc(out, func(left, right Share) int {
		if c := cmp.Compare(right.Cost, left.Cost); c != 0 {
			return c
		}
		return cmp.Compare(left.Vendor+left.Account+left.Model, right.Vendor+right.Account+right.Model)
	})
	return out
}

func sortedProjects(projects map[string]ProjectShare) []ProjectShare {
	out := make([]ProjectShare, 0, len(projects))
	for _, share := range projects {
		out = append(out, share)
	}
	slices.SortFunc(out, func(left, right ProjectShare) int {
		if c := cmp.Compare(right.Cost, left.Cost); c != 0 {
			return c
		}
		return cmp.Compare(left.Project, right.Project)
	})
	return out
}

func bucketStep(rng Range) time.Duration {
	if rng == Range24h {
		return time.Hour
	}
	return day
}

func bucketStart(when time.Time, rng Range) time.Time {
	if rng == Range24h {
		return when.UTC().Truncate(time.Hour)
	}
	if rng == RangeMonth {
		return when
	}
	return truncDay(when)
}

func bucketAt(start time.Time, step time.Duration, index int) time.Time {
	if step == day {
		return start.AddDate(0, 0, index)
	}
	return start.Add(time.Duration(index) * step)
}

func bucketIndex(start time.Time, step time.Duration, when time.Time) int {
	if step != day {
		return int(when.Sub(start) / step)
	}
	year, month, dayOfMonth := when.In(start.Location()).Date()
	midnight := time.Date(year, month, dayOfMonth, 0, 0, 0, 0, start.Location())
	return int(math.Round(float64(midnight.Sub(start)) / float64(day)))
}

func leadingVendor(costs map[string]float64) string {
	leader, leaderCost := "", 0.0
	for _, vendor := range slices.Sorted(maps.Keys(costs)) {
		if vendor != "" && costs[vendor] > leaderCost {
			leader, leaderCost = vendor, costs[vendor]
		}
	}
	return leader
}
