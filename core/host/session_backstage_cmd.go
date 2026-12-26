package host

import (
	"context"
	"sort"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbBackstage         = "backstage"
	backstageLimitParam   = "limit"
	backstageDefaultLimit = 200
)

var errBackstageLimit = localized.NewSentinel(clitext.HostFaultBackstageLimit, "the --limit of session backstage must be a non-negative integer, 0 for every entry")

type backstageLine struct {
	Date string         `json:"date"`
	From string         `json:"from"`
	To   string         `json:"to"`
	Kind exchange.Genre `json:"kind"`
	Text string         `json:"text"`
}

type backstageView struct {
	Session    string          `json:"session"`
	Limit      int             `json:"limit"`
	Truncated  bool            `json:"truncated"`
	Hidden     bool            `json:"hidden"`
	Unreadable int             `json:"unreadable"`
	Entries    []backstageLine `json:"entries"`
}

func backstageVerb(name func(string) contracts.Name, store *state.State, partDir string, sessions *sessionTable) contracts.LeafNode {
	return contracts.Leaf(name(verbBackstage), contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		limit, err := backstageLimit(input)
		if err != nil {
			return contracts.Result{}, err
		}
		view, err := backstageFor(ctx, store, partDir, sessions, SessionSlug(input.Get(paramName)), limit)
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.JSONText(view), nil
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(backstageLimitParam, clitext.CmdParamSessionBackstageLimit, false)
}

func backstageLimit(input contracts.Input) (int, error) {
	raw, ok := input.Lookup(backstageLimitParam)
	if !ok {
		return backstageDefaultLimit, nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 0 {
		return 0, errBackstageLimit
	}
	return limit, nil
}

func backstageFor(ctx context.Context, store *state.State, partDir string, sessions *sessionTable, parent string, limit int) (backstageView, error) {
	if _, ok := store.FindSession(parent); !ok {
		return backstageView{}, &NotFoundError{Kind: kindSession, Name: parent}
	}
	reader := &backstageReader{store: store, partDir: partDir, sessions: sessions, limit: limit}
	reader.view.Session = parent
	reader.view.Limit = limit
	if err := reader.walk(ctx, parent); err != nil {
		return backstageView{}, err
	}
	return reader.finish(), nil
}

type backstageReader struct {
	store    *state.State
	partDir  string
	sessions *sessionTable
	limit    int
	capped   bool
	lines    []backstageLine
	view     backstageView
}

func (r *backstageReader) walk(ctx context.Context, root string) error {
	queue := []string{root}
	seen := map[string]bool{root: true}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if err := r.visit(ctx, node); err != nil {
			return err
		}
		for _, child := range r.childrenOf(node) {
			if !seen[child] {
				seen[child] = true
				queue = append(queue, child)
			}
		}
	}
	return nil
}

func (r *backstageReader) visit(ctx context.Context, node string) error {
	readable, err := r.admits(ctx, node)
	if err != nil {
		return err
	}
	if readable {
		r.read(node, state.TranscriptPath(r.partDir, node))
	} else {
		r.view.Hidden = true
	}
	for _, agent := range r.closedAgentsOf(node) {
		if readable && r.mayReadClosed(node, agent) {
			r.read(agent.Name, state.TranscriptPath(r.partDir, agent.Transcript))
		} else {
			r.view.Hidden = true
		}
	}
	return nil
}

func (r *backstageReader) mayReadClosed(parent string, agent state.ClosedAgent) bool {
	return agent.Person == "" || agent.Person == r.store.PersonOfSession(parent)
}

func (r *backstageReader) admits(ctx context.Context, node string) (bool, error) {
	err := r.sessions.admitRead(ctx, node)
	if err == nil {
		return true, nil
	}
	if !isAccessRefusal(err) {
		return false, err
	}
	return false, nil
}

func (r *backstageReader) childrenOf(node string) []string {
	var children []string
	sessions := r.store.SnapshotSessions()
	for idx := range sessions {
		if sessions[idx].Parent == node {
			children = append(children, sessions[idx].Name)
		}
	}
	return children
}

func (r *backstageReader) closedAgentsOf(node string) []state.ClosedAgent {
	sess, ok := r.store.FindSession(node)
	if !ok {
		return nil
	}
	var agents []state.ClosedAgent
	for _, agent := range sess.ClosedAgents {
		if agent.Transcript != "" {
			agents = append(agents, agent)
		}
	}
	return agents
}

func (r *backstageReader) read(owner, path string) {
	entries, unreadable := transcripts.LastMatching(r.store.Log(), path, r.probe(), isExchange)
	r.view.Unreadable += unreadable
	if r.limit > 0 && len(entries) > r.limit {
		r.capped = true
		entries = entries[len(entries)-r.limit:]
	}
	for idx := range entries {
		r.lines = append(r.lines, backstageLine{Date: entries[idx].Ts, From: entries[idx].From, To: owner, Kind: entries[idx].Genre, Text: entries[idx].Text})
	}
}

func (r *backstageReader) probe() int {
	if r.limit <= 0 {
		return 0
	}
	return r.limit + 1
}

func (r *backstageReader) finish() backstageView {
	sort.SliceStable(r.lines, func(i, j int) bool {
		return lineTime(r.lines[i]).Before(lineTime(r.lines[j]))
	})
	view := r.view
	view.Truncated = r.limit > 0 && (r.capped || len(r.lines) > r.limit)
	if r.limit > 0 && len(r.lines) > r.limit {
		r.lines = r.lines[len(r.lines)-r.limit:]
	}
	view.Entries = r.lines
	return view
}

func isExchange(entry state.TranscriptEntry) bool {
	return entry.From != ""
}

func lineTime(line backstageLine) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, line.Date)
	if err != nil {
		return time.Time{}
	}
	return parsed
}
