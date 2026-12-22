package host

import (
	"context"
	"sort"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbBackstage         = "backstage"
	backstageLimitParam   = "limit"
	backstageDefaultLimit = 200
	backstageMaxLimit     = 1000
)

type backstageLine struct {
	Date string              `json:"date"`
	From string              `json:"from"`
	To   string              `json:"to"`
	Kind state.ExchangeGenre `json:"kind"`
	Text string              `json:"text"`
}

type backstageView struct {
	Session   string          `json:"session"`
	Limit     int             `json:"limit"`
	Truncated bool            `json:"truncated"`
	Hidden    int             `json:"hidden"`
	Entries   []backstageLine `json:"entries"`
}

func backstageVerb(name func(string) contracts.Name, store *state.State, partDir string, sessions *sessionTable) contracts.LeafNode {
	return contracts.Leaf(name(verbBackstage), contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		view, err := backstageFor(ctx, store, partDir, sessions, SessionSlug(input.Get(paramName)), backstageLimit(input))
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(marshalJSON(view))
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads).SessionParam(paramName).
		Help(clitext.CmdHelpSessionBackstage).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(backstageLimitParam, clitext.CmdParamSessionBackstageLimit, false)
}

func backstageLimit(input contracts.Input) int {
	raw, ok := input.Lookup(backstageLimitParam)
	if !ok {
		return backstageDefaultLimit
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit <= 0 {
		return backstageDefaultLimit
	}
	return min(limit, backstageMaxLimit)
}

func backstageFor(ctx context.Context, store *state.State, partDir string, sessions *sessionTable, parent string, limit int) (backstageView, error) {
	if _, ok := store.FindSession(parent); !ok {
		return backstageView{}, &NotFoundError{Kind: kindSession, Name: parent}
	}
	var lines []backstageLine
	hidden := 0
	for _, owner := range backstageOwners(store, parent) {
		if err := sessions.readAdmission(ctx, owner); err != nil {
			if !isAccessRefusal(err) {
				return backstageView{}, err
			}
			hidden++
			continue
		}
		entries := state.ReadTranscript(store.Log(), state.TranscriptPath(partDir, owner), 0)
		for index := range entries {
			if entries[index].From == "" {
				continue
			}
			lines = append(lines, backstageLine{Date: entries[index].Ts, From: entries[index].From, To: owner, Kind: entries[index].Genre, Text: entries[index].Text})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].Date < lines[j].Date })
	truncated := len(lines) > limit
	if truncated {
		lines = lines[len(lines)-limit:]
	}
	return backstageView{Session: parent, Limit: limit, Truncated: truncated, Hidden: hidden, Entries: lines}, nil
}

func backstageOwners(store *state.State, parent string) []string {
	seen := map[string]bool{parent: true}
	owners := []string{parent}
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			owners = append(owners, name)
		}
	}
	sessions := store.SnapshotSessions()
	for index := range sessions {
		if sessions[index].Parent == parent {
			add(sessions[index].Name)
		}
	}
	if sess, ok := store.FindSession(parent); ok {
		for _, agent := range sess.ClosedAgents {
			add(agent.Name)
		}
	}
	return owners
}
