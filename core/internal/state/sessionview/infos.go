package sessionview

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const scrollbackLimit = 200

// Compaction tells when a session summarises its conversation and how much context its model holds.
type Compaction interface {
	PercentFor(own *int) int
	LimitFor(vendor string, window int) int
}

// WindowOf returns the context window of the model of a session, 0 when it is unknown.
type WindowOf func(session state.Session) int

// InfoNeeds is what an Infos reads. Windows is asked once for each listing.
type InfoNeeds struct {
	Store      *state.State
	Tallies    *transcripts.Cache
	Journals   string
	Branches   worktree.BranchReader
	Compaction Compaction
	Windows    func() WindowOf
	Log        *slog.Logger
}

// Infos reads the recorded sessions as the gateways show them.
type Infos struct {
	needs InfoNeeds
}

// NewInfos returns an Infos over needs.
func NewInfos(needs InfoNeeds) *Infos {
	return &Infos{needs: needs}
}

// All returns every session, reading the branches and the transcripts for a bounded time.
func (i *Infos) All(ctx context.Context) []contracts.SessionInfo {
	budgeted, cancel := context.WithTimeout(ctx, worktree.SessionsBranchBudget)
	defer cancel()
	sessions := i.needs.Store.SnapshotSessions()
	infos := make([]contracts.SessionInfo, 0, len(sessions))
	counter := sessiongit.NewBranchCounter(i.needs.Log)
	windowOf := i.needs.Windows()
	for idx := range sessions {
		session := sessions[idx]
		info := i.recorded(session)
		info.ContextWindow = i.needs.Compaction.LimitFor(session.Vendor, windowOf(session))
		info.Branch = localBranch(budgeted, i.needs.Branches, session)
		info.BranchCommits = counter.Commits(budgeted, CheckoutOf(session), info.Branch)
		i.stampTranscript(budgeted, &info)
		infos = append(infos, info)
	}
	return infos
}

func (i *Infos) recorded(session state.Session) contracts.SessionInfo {
	return contracts.SessionInfo{
		Name:               session.Name,
		Incarnation:        session.Incarnation,
		Title:              session.Title,
		ChannelID:          session.ChannelID,
		Type:               session.Type,
		Gateways:           session.BoundGateways(),
		Backend:            session.Vendor,
		Model:              session.LaunchedModel(),
		Effort:             session.LaunchedEffort(),
		Project:            session.Project,
		Repo:               session.RepoName(),
		Archived:           session.Archived,
		Resumable:          session.ResumeToken != "",
		ToolAccess:         approval.ToolAccessOf(session.Approvals),
		Dir:                session.RunDir(),
		AutoCompactPercent: i.needs.Compaction.PercentFor(session.CompactPercent),
		Language:           session.SpokenLanguage(),
		PullRequest:        infoPullRequest(session),
		Issue:              i.issue(session.Name),
		Base:               session.Base,
		Host:               session.Host,
		Account:            session.Account,
	}
}

func (i *Infos) stampTranscript(ctx context.Context, info *contracts.SessionInfo) {
	path := transcripts.Path(i.needs.Journals, info.Name)
	summary := i.needs.Tallies.Summary(path)
	info.LastTs, info.ContextTokens = summary.LastTs, summary.ContextTokens
	info.LaunchedAt = i.needs.Tallies.Tally(path).StartedAt
	info.MessageCount = i.messageCount(ctx, path)
}

func (i *Infos) messageCount(ctx context.Context, path string) *int {
	tally, complete := i.needs.Tallies.TallyWithin(ctx, path)
	if !complete || tally.Entries == 0 {
		return nil
	}
	return &tally.Messages
}

func (i *Infos) issue(name string) contracts.SessionIssue {
	claim, claimed := i.needs.Store.IssueClaimOf(name)
	if !claimed || !claim.Read {
		return contracts.SessionIssue{}
	}
	return contracts.SessionIssue{Number: claim.Number, Checked: claim.Checked, Total: claim.Total}
}

func infoPullRequest(session state.Session) contracts.SessionPullRequest {
	record := session.PullRequestRecord()
	if !record.Known() {
		return contracts.SessionPullRequest{}
	}
	return contracts.SessionPullRequest{Number: record.Number, State: record.State, Draft: record.Draft, URL: record.URL, Checks: record.Checks}
}

// Scrollback returns the last lines of the conversation of name, or nil when nothing was said.
func (i *Infos) Scrollback(name string) []gateway.ScrollbackLine {
	entries := transcripts.Last(i.needs.Log, transcripts.Path(i.needs.Journals, name), scrollbackLimit)
	if len(entries) == 0 {
		return nil
	}
	lines := make([]gateway.ScrollbackLine, 0, len(entries))
	for idx := range entries {
		lines = append(lines, scrollbackLine(entries[idx]))
	}
	return lines
}

func scrollbackLine(entry transcripts.Entry) gateway.ScrollbackLine {
	line := gateway.ScrollbackLine{Role: entry.Role, Text: entry.ShownText(), TurnID: entry.TurnID}
	if entry.Kind == transcripts.KindTurnInterrupted {
		line.Notice = &contracts.Notice{Code: contracts.CodeTurnInterrupted}
	}
	return line
}

// LastActivity returns when something was last said in the session called name, or the zero time.
func (i *Infos) LastActivity(name string) time.Time {
	spoken, err := time.Parse(time.RFC3339Nano, i.needs.Tallies.Summary(transcripts.Path(i.needs.Journals, name)).LastTs)
	if err != nil {
		return time.Time{}
	}
	return spoken
}

// CheckoutOf returns the checkout a session works in, without the rules of its repository.
func CheckoutOf(session state.Session) sessiongit.Session {
	return sessiongit.Session{Name: session.Name, Remote: session.Host != "", Dir: session.RunDir(), Base: session.Base}
}
