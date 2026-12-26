package accountlist

import (
	"math"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// LimitsStatus tells whether the limits of an account could be read on its machine.
type LimitsStatus string

// The outcomes of a limits read. An empty status is a read that the machine has not made.
const (
	LimitsReady       LimitsStatus = "ready"
	LimitsUnavailable LimitsStatus = "unavailable"
	LimitsFailed      LimitsStatus = "failed"
)

// AuthMode tells whether an account is reached through a subscription login or through an API key.
type AuthMode string

// The ways an account is reached.
const (
	AuthSubscription AuthMode = "subscription"
	AuthKey          AuthMode = "key"
)

var (
	limitsStatuses = []LimitsStatus{LimitsReady, LimitsUnavailable, LimitsFailed}
	authModes      = []AuthMode{AuthSubscription, AuthKey}
)

const maxLimitRows = 8

// LimitRow is one limit of an account: its window, what share of it is used and when it resets.
type LimitRow struct {
	Window      contracts.LimitWindow `json:"window"`
	Scope       string                `json:"scope,omitempty"`
	UsedPercent float64               `json:"usedPercent"`
	ResetsAt    time.Time             `json:"resetsAt"`
	Span        time.Duration         `json:"span"`
}

// Facts is what the machine of an account knows of it beyond its login. A fact the machine did not read is empty and left out of the JSON, so that an unknown value never shows as a zero.
type Facts struct {
	Plan         string       `json:"plan,omitempty"`
	Status       LimitsStatus `json:"status,omitempty"`
	AuthMode     AuthMode     `json:"authMode,omitempty"`
	Limits       []LimitRow   `json:"limits,omitempty"`
	ProjectCount *int         `json:"projectCount,omitempty"`
	KeyHint      string       `json:"keyHint,omitempty"`
}

func (f Facts) trusted() Facts {
	if !slices.Contains(limitsStatuses, f.Status) {
		f.Status = ""
	}
	if !slices.Contains(authModes, f.AuthMode) {
		f.AuthMode = ""
	}
	if !ValidLabel(f.Plan) {
		f.Plan = ""
	}
	if !ValidLabel(f.KeyHint) {
		f.KeyHint = ""
	}
	if f.ProjectCount != nil && *f.ProjectCount < 0 {
		f.ProjectCount = nil
	}
	f.Limits = trustedLimits(f.Limits)
	return f
}

func trustedLimits(rows []LimitRow) []LimitRow {
	kept := slices.DeleteFunc(slices.Clone(rows), func(row LimitRow) bool {
		return !row.trusted()
	})
	if len(kept) > maxLimitRows {
		kept = kept[:maxLimitRows]
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}

func (r LimitRow) trusted() bool {
	return slices.Contains(contracts.LimitWindows(), r.Window) && ValidLabel(r.Scope) && r.UsedPercent >= 0 && !math.IsInf(r.UsedPercent, 1)
}

// Key names an account of a machine by its vendor and its name.
type Key struct {
	Vendor string
	Name   string
}

// Attach gives each account of the list the facts that facts holds for it, and none to the others.
func (l List) Attach(facts map[Key]Facts) {
	for index := range l {
		l[index].Facts = facts[Key{Vendor: l[index].Vendor, Name: l[index].Name}]
	}
}

const (
	keyHintMinLength = 20
	keyHintTail      = 4
)

var keyPrefixes = []string{"sk-proj", "sk-ant", "sk"}

// KeyHint is the public start and the last characters of an API key, as a listing shows it. It is empty when the key is too short to be recognised.
func KeyHint(key string) string {
	if len(key) < keyHintMinLength {
		return ""
	}
	return publicPrefix(key) + "…" + key[len(key)-keyHintTail:]
}

func publicPrefix(key string) string {
	for _, prefix := range keyPrefixes {
		if strings.HasPrefix(key, prefix+"-") {
			return prefix
		}
	}
	return ""
}
