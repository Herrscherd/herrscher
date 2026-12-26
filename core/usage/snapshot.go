package usage

import (
	"encoding/json"
	"fmt"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Snapshot is what the daemon answers to the usage verb: the limits of the accounts and
// the spend of one period, both filtered by the account and the vendor asked for.
type Snapshot struct {
	At                 time.Time       `json:"at"`
	Range              Range           `json:"range"`
	Account            AccountKey      `json:"account,omitempty"`
	Vendor             string          `json:"vendor,omitempty"`
	Limits             []AccountLimits `json:"limits"`
	NextTurn           *NextTurn       `json:"nextTurn,omitempty"`
	Spend              Spend           `json:"spend"`
	Foot               contracts.Foot  `json:"foot"`
	LedgerTruncated    bool            `json:"ledgerTruncated,omitempty"`
	TranscriptsPending bool            `json:"transcriptsPending,omitempty"`
	Unreadable         int             `json:"unreadable,omitempty"`
	PricesMissing      bool            `json:"pricesMissing,omitempty"`
}

// Encode writes the snapshot in its wire form.
func Encode(snapshot Snapshot) ([]byte, error) {
	out, err := json.Marshal(toWire(snapshot))
	if err != nil {
		return nil, fmt.Errorf("usage snapshot: %w", err)
	}
	return out, nil
}

// Decode reads a snapshot from its wire form.
func Decode(raw []byte) (Snapshot, error) {
	var wire snapshotWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return Snapshot{}, fmt.Errorf("usage snapshot: %w", err)
	}
	return fromWire(wire), nil
}

type snapshotWire struct {
	At                 time.Time      `json:"at"`
	Range              Range          `json:"range"`
	Account            AccountKey     `json:"account,omitempty"`
	Vendor             string         `json:"vendor,omitempty"`
	Limits             []accountWire  `json:"limits"`
	NextTurn           *NextTurn      `json:"nextTurn,omitempty"`
	Spend              Spend          `json:"spend"`
	Foot               contracts.Foot `json:"foot"`
	LedgerTruncated    bool           `json:"ledgerTruncated,omitempty"`
	TranscriptsPending bool           `json:"transcriptsPending,omitempty"`
	Unreadable         int            `json:"unreadable,omitempty"`
	PricesMissing      bool           `json:"pricesMissing,omitempty"`
}

type accountWire struct {
	Vendor       string       `json:"vendor"`
	Account      string       `json:"account,omitempty"`
	Default      bool         `json:"default,omitempty"`
	Label        string       `json:"label,omitempty"`
	Auth         AuthMode     `json:"authMode,omitzero"`
	Status       LimitsStatus `json:"status"`
	ReadAt       time.Time    `json:"readAt"`
	Plan         string       `json:"plan,omitempty"`
	Limits       []limitWire  `json:"limits,omitempty"`
	Tally        *LocalTally  `json:"tally,omitempty"`
	Projects     []string     `json:"projects,omitempty"`
	ProjectCount int          `json:"projectCount,omitempty"`
}

type limitWire struct {
	Window      contracts.LimitWindow `json:"window"`
	Scope       string                `json:"scope,omitempty"`
	UsedPercent float64               `json:"usedPercent"`
	ResetsAt    time.Time             `json:"resetsAt"`
	Span        time.Duration         `json:"span"`
}

func toWire(snapshot Snapshot) snapshotWire {
	wire := snapshotWire{At: snapshot.At, Range: snapshot.Range, Account: snapshot.Account, Vendor: snapshot.Vendor, NextTurn: snapshot.NextTurn, Spend: snapshot.Spend, Foot: snapshot.Foot, LedgerTruncated: snapshot.LedgerTruncated, TranscriptsPending: snapshot.TranscriptsPending, Unreadable: snapshot.Unreadable, PricesMissing: snapshot.PricesMissing}
	for index := range snapshot.Limits {
		account := &snapshot.Limits[index]
		item := accountWire{Vendor: account.Vendor, Account: account.Account, Default: account.Default, Auth: account.Auth, Status: account.Status, ReadAt: account.ReadAt, Plan: account.Plan, Tally: account.Tally, Projects: account.Projects, ProjectCount: account.ProjectCount(), Label: account.Label}
		for _, limit := range account.Limits {
			item.Limits = append(item.Limits, limitWire{Window: limit.Window, Scope: limit.Scope, UsedPercent: limit.UsedPercent, ResetsAt: limit.ResetsAt, Span: limit.Span})
		}
		wire.Limits = append(wire.Limits, item)
	}
	return wire
}

func fromWire(wire snapshotWire) Snapshot {
	snapshot := Snapshot{At: wire.At, Range: wire.Range, Account: wire.Account, Vendor: wire.Vendor, NextTurn: wire.NextTurn, Spend: wire.Spend, Foot: wire.Foot, LedgerTruncated: wire.LedgerTruncated, TranscriptsPending: wire.TranscriptsPending, Unreadable: wire.Unreadable, PricesMissing: wire.PricesMissing}
	for index := range wire.Limits {
		item := &wire.Limits[index]
		account := AccountLimits{Vendor: item.Vendor, Account: item.Account, Default: item.Default, Auth: item.Auth, Status: item.Status, ReadAt: item.ReadAt, Plan: item.Plan, Tally: item.Tally, Projects: item.Projects, Label: item.Label}
		for _, limit := range item.Limits {
			account.Limits = append(account.Limits, contracts.Limit{Window: limit.Window, Scope: limit.Scope, UsedPercent: limit.UsedPercent, ResetsAt: limit.ResetsAt, Span: limit.Span})
		}
		snapshot.Limits = append(snapshot.Limits, account)
	}
	return snapshot
}
