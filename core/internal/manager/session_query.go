package manager

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/session/participants"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func previousAgentRows(agents []state.ClosedAgent) []protocol.SessionPreviousAgent {
	views := make([]protocol.SessionPreviousAgent, 0, len(agents))
	floor := max(len(agents)-state.ClosedAgentsLimit, 0)
	for idx := len(agents) - 1; idx >= floor; idx-- {
		agent := agents[idx]
		views = append(views, protocol.SessionPreviousAgent{Name: agent.Name, Status: protocol.SessionAgentStatus(agent.Status), EndedAt: agent.EndedAt, DurationMs: agent.BusyMs, Cost: agent.Cost})
	}
	return views
}

func sessionPullRequestView(record forge.PullRequestRecord) *protocol.SessionPullRequest {
	view := &protocol.SessionPullRequest{Number: record.Number, State: protocol.SessionPullRequestState(clitext.PullRequestStateID(record.State)), Draft: record.Draft, URL: record.URL}
	if record.Checks != contracts.ChecksUnknown {
		view.Checks = protocol.SessionChecks(record.Checks.String())
	}
	return view
}

func sessionIssueView(claim forge.IssueClaim) *protocol.SessionIssue {
	if !claim.Read {
		return nil
	}
	return &protocol.SessionIssue{Number: claim.Number, Checked: &claim.Checked, Total: &claim.Total}
}

func (h *Handler) sessionPullRequestText(session state.Session) string {
	record := session.PullRequestRecord()
	return h.text(clitext.SessionListPullRequest, clitext.Params{
		clitext.ParamNumber: record.Number,
		clitext.ParamState:  h.text(clitext.PullRequestStateKey(record.State, record.Draft), nil),
	})
}

func (h *Handler) stampBudget(row *protocol.SessionRow, session state.Session) {
	if session.CostCap == 0 && session.TokenCap == 0 && session.CohortCostCap == 0 &&
		session.CohortTokenCap == 0 && session.PausedReason == 0 {
		return
	}
	if row.Usage == nil {
		row.Usage = &protocol.SessionUsage{}
	}
	row.Usage.CostCap = session.CostCap
	row.Usage.TokenCap = session.TokenCap
	row.Usage.CohortCostCap = session.CohortCostCap
	row.Usage.CohortTokenCap = session.CohortTokenCap
	row.Usage.PausedReason = pauseReasonOf(session.PausedReason)
}

func pauseReasonOf(reason pause.Reason) protocol.SessionPauseReason {
	return protocol.SessionPauseReason(reason.String())
}

func sessionRowOf(store *state.State, roles state.SessionRoles, session state.Session) protocol.SessionRow {
	status := protocol.SessionRunning
	if session.PausedReason != 0 {
		status = protocol.SessionPaused
	}
	if session.Archived {
		status = protocol.SessionArchived
	}
	row := protocol.SessionRow{
		ID: session.Name, Incarnation: session.Incarnation, Name: session.Name, Agent: session.Agent, Project: session.Project, Repo: session.RepoName(), Status: status,
		Worktree: session.Worktree, Gateways: session.BoundGateways(), Parent: session.Parent,
		Host: session.Host, Account: session.Account,
		Title: session.Title, Resumable: session.ResumeToken != "", TaskDone: session.TaskDone,
	}
	row.OpenPullRequests = roles.OpenPullRequests(session.Name)
	if roles.Reviewing(session.Name, session.Incarnation) {
		row.Role = protocol.SessionPurposeReview
	}
	row.Follows = followsOf(session)
	row.PreviousAgentsTotal = session.PreviousAgentsTotal
	if len(session.ClosedAgents) > 0 {
		row.PreviousAgents = previousAgentRows(session.ClosedAgents)
	}
	if session.PullRequest != 0 {
		row.PullRequest = sessionPullRequestView(session.PullRequestRecord())
	}
	if claim, ok := store.IssueClaimOf(session.Name); ok {
		row.Issue = sessionIssueView(claim)
	}
	if level := approval.ToolAccessOf(session.Approvals); level != 0 {
		row.ToolAccess = level
	}
	return row
}

func (h *Handler) sessionListRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	sessions := h.st.SnapshotSessions()
	var roles state.SessionRoles
	if input.JSON {
		roles = h.st.ReadSessionRoles()
	}
	rows := h.sessionBaseRows(sessions, roles)
	if input.JSON {
		h.enrichSessionRows(ctx, sessions, rows)
	}
	return cli.Rendered(cli.Rows(rows), staticText(h.sessionListText(sessions))), nil
}

func (h *Handler) sessionBaseRows(sessions []state.Session, roles state.SessionRoles) []protocol.SessionRow {
	rows := make([]protocol.SessionRow, 0, len(sessions))
	for i := range sessions {
		rows = append(rows, sessionRowOf(h.st, roles, sessions[i]))
	}
	return rows
}

func (h *Handler) enrichSessionRows(ctx context.Context, sessions []state.Session, rows []protocol.SessionRow) {
	branchCtx, cancel := context.WithTimeout(ctx, worktree.SessionsBranchBudget)
	defer cancel()
	usageCtx, cancelUsage := context.WithTimeout(ctx, worktree.SessionsBranchBudget)
	defer cancelUsage()
	for idx := range rows {
		session := sessions[idx]
		h.attachUsage(usageCtx, &rows[idx])
		h.stampBudget(&rows[idx], session)
		h.stampBranch(branchCtx, &rows[idx], session)
		h.stampTurn(&rows[idx], session.Name)
		h.stampActivity(&rows[idx], session.Name)
		h.stampCoordination(&rows[idx], session.Name)
	}
}

func (h *Handler) stampCoordination(row *protocol.SessionRow, name string) {
	if h.coord == nil {
		return
	}
	if view, ok := h.coord.CoordinationView(name); ok {
		row.Coordination = &protocol.SessionCoordination{
			Role: protocol.SessionRole(view.Role), Lead: view.Lead, Reported: view.Reported,
			Expected: view.Expected, Complete: view.Complete,
		}
	}
}

func (h *Handler) sessionListText(sessions []state.Session) string {
	if len(sessions) == 0 {
		return h.text(clitext.SessionListEmpty, nil)
	}
	var out strings.Builder
	out.WriteString(h.text(clitext.SessionListHeader, nil) + "\n")
	for i := range sessions {
		h.writeSessionLine(&out, sessions[i])
	}
	return out.String()
}

func (h *Handler) stampTurn(row *protocol.SessionRow, name string) {
	if h.turns == nil {
		return
	}
	if at, ok := h.turns.TurnStartedAt(name); ok {
		row.TurnStartedAt = &at
	}
}

func (h *Handler) stampActivity(row *protocol.SessionRow, name string) {
	if h.turns == nil {
		return
	}
	if text, ok := h.turns.ActivityOf(name); ok {
		row.Activity = text
	}
}

func (h *Handler) stampBranch(ctx context.Context, row *protocol.SessionRow, session state.Session) {
	if session.Host != "" {
		return
	}
	row.Branch = worktree.CheckedOutBranch(ctx, h.wt, session.Worktree)
}

func (h *Handler) writeSessionLine(out *strings.Builder, session state.Session) {
	fmt.Fprintf(out, "• %s (%s) %s", session.Name, session.Type, channelRef(h.adminFor(session), session.ChannelID))
	if session.PullRequest != 0 {
		out.WriteString(" " + h.sessionPullRequestText(session))
	}
	out.WriteString("\n")
}

func (h *Handler) sessionWhoRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	sess, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	var roles state.SessionRoles
	if input.JSON {
		roles = h.st.ReadSessionRoles()
	}
	row := sessionRowOf(h.st, roles, sess)
	var ids []string
	if input.JSON {
		h.attachUsage(ctx, &row)
		h.stampTurn(&row, sess.Name)
	} else {
		ids = participants.Read(h.log, participants.Path(h.partDir, name))
	}
	return cli.Rendered(row, staticText(h.sessionWhoText(name, ids))), nil
}

func (h *Handler) sessionWhoText(name string, ids []string) string {
	if len(ids) == 0 {
		return h.text(clitext.SessionWhoEmpty, nil)
	}
	var out strings.Builder
	out.WriteString(h.text(clitext.SessionWhoHeader, clitext.Params{clitext.ParamName: name}) + "\n")
	for _, id := range ids {
		fmt.Fprintf(&out, "• <@%s>\n", id)
	}
	return out.String()
}

func (h *Handler) sessionLogRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	raw, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	name := slug.Of(raw)
	if name == "" || !sessionNameRe.MatchString(name) {
		return cli.Rendered([]transcripts.Entry{}, staticText(h.text(clitext.SessionLogEmpty, nil))), nil
	}
	entries := transcripts.Last(h.log, transcripts.Path(h.partDir, name), sessionLogLimit(input))
	if entries == nil {
		entries = []transcripts.Entry{}
	}
	rendered := renderShownTranscript(entries, clitext.CallerLanguage(ctx, h.currentLanguage))
	if rendered == "" {
		rendered = h.text(clitext.SessionLogEmpty, nil)
	}
	return cli.Rendered(entries, staticText(rendered)), nil
}

func sessionLogLimit(input contracts.Input) int {
	if lraw, ok := input.Lookup("limit"); ok {
		if n, err := strconv.Atoi(lraw); err == nil && n > 0 {
			return n
		}
	}
	return sessionLogTranscriptCap
}

func renderShownTranscript(entries []transcripts.Entry, lang i18n.Language) string {
	var out strings.Builder
	for idx := range entries {
		shown := shownLine(entries[idx], lang)
		if shown == "" {
			continue
		}
		fmt.Fprintf(&out, "%s %s\n", entries[idx].Role, shown)
	}
	return out.String()
}

func shownLine(entry transcripts.Entry, lang i18n.Language) string {
	if entry.Kind == transcripts.KindTurnInterrupted {
		return clitext.RenderNotice(lang, contracts.Notice{Code: contracts.CodeTurnInterrupted})
	}
	return entry.ShownText()
}
