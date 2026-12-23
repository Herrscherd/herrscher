package manager

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type sessionJSON struct {
	ID              string              `json:"id"`
	Incarnation     string              `json:"incarnation"`
	Name            string              `json:"name"`
	Agent           string              `json:"agent"`
	Host            string              `json:"host"`
	Branch          string              `json:"branch"`
	Account         string              `json:"account"`
	Project         string              `json:"project"`
	Repo            string              `json:"repo"`
	Status          string              `json:"status"`
	Worktree        string              `json:"worktree"`
	Gateways        []string            `json:"gateways"`
	Parent          string              `json:"parent,omitempty"`
	LaunchedAt      string              `json:"launchedAt,omitempty"`
	ToolAccess      string              `json:"toolAccess,omitempty"`
	Coordination    *coordinationJSON   `json:"coordination,omitempty"`
	Resumable       bool                `json:"resumable"`
	Usage           *usageJSON          `json:"usage,omitempty"`
	UsageIncomplete bool                `json:"usage_incomplete,omitempty"`
	Title           string              `json:"title,omitempty"`
	Task            string              `json:"task,omitempty"`
	Brief           string              `json:"brief,omitempty"`
	PreviousAgents  []previousAgentJSON `json:"previousAgents,omitempty"`
	PullRequest     *pullRequestJSON    `json:"pullRequest,omitempty"`
	Issue           *issueJSON          `json:"issue,omitempty"`
	TurnStartedAt   *time.Time          `json:"turnStartedAt,omitempty"`
}

type previousAgentJSON struct {
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	EndedAt    string  `json:"ended_at"`
	DurationMs int     `json:"duration_ms,omitempty"`
	Cost       float64 `json:"cost,omitempty"`
}

func previousAgentsJSON(agents []state.ClosedAgent) []previousAgentJSON {
	views := make([]previousAgentJSON, 0, len(agents))
	floor := max(len(agents)-state.ClosedAgentsLimit, 0)
	for idx := len(agents) - 1; idx >= floor; idx-- {
		agent := agents[idx]
		views = append(views, previousAgentJSON{Name: agent.Name, Status: string(agent.Status), EndedAt: agent.EndedAt, DurationMs: agent.BusyMs, Cost: agent.Cost})
	}
	return views
}

type pullRequestJSON struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Draft  bool   `json:"draft"`
	URL    string `json:"url,omitempty"`
	Checks string `json:"checks,omitempty"`
}

func pullRequestJSONView(record state.PullRequestRecord) *pullRequestJSON {
	view := &pullRequestJSON{Number: record.Number, State: clitext.PullRequestStateID(record.State), Draft: record.Draft, URL: record.URL}
	if record.Checks != contracts.ChecksUnknown {
		view.Checks = record.Checks.String()
	}
	return view
}

type issueJSON struct {
	Number  int  `json:"number"`
	Checked *int `json:"checked,omitempty"`
	Total   *int `json:"total,omitempty"`
}

func issueJSONView(claim state.IssueClaim) *issueJSON {
	if !claim.Read {
		return nil
	}
	return &issueJSON{Number: claim.Number, Checked: &claim.Checked, Total: &claim.Total}
}

func (h *Handler) sessionPullRequestText(session state.Session) string {
	record := session.PullRequestRecord()
	return h.text(clitext.SessionListPullRequest, clitext.Params{
		clitext.ParamNumber: record.Number,
		clitext.ParamState:  h.text(clitext.PullRequestStateKey(record.State, record.Draft), nil),
	})
}

type usageJSON struct {
	Cost           float64           `json:"cost,omitempty"`
	TokensIn       int               `json:"tokens_in,omitempty"`
	TokensOut      int               `json:"tokens_out,omitempty"`
	CacheRead      int               `json:"cache_read,omitempty"`
	CacheCreate    int               `json:"cache_create,omitempty"`
	Turns          int               `json:"turns,omitempty"`
	StartedAt      string            `json:"started_at,omitempty"`
	CostCap        float64           `json:"cost_cap,omitempty"`
	TokenCap       uint64            `json:"token_cap,omitempty"`
	CohortCostCap  float64           `json:"cohort_cost_cap,omitempty"`
	CohortTokenCap uint64            `json:"cohort_token_cap,omitempty"`
	PausedReason   state.PauseReason `json:"paused_reason,omitempty"`
	ToolCalls      int               `json:"tool_calls,omitempty"`
	Messages       int               `json:"messages,omitempty"`
	LastTurnMs     int               `json:"last_turn_ms,omitempty"`
	LastReply      string            `json:"last_reply,omitempty"`
}

func (h *Handler) stampBudget(row *sessionJSON, session state.Session) {
	if session.CostCap == 0 && session.TokenCap == 0 && session.CohortCostCap == 0 &&
		session.CohortTokenCap == 0 && session.PausedReason == 0 {
		return
	}
	if row.Usage == nil {
		row.Usage = &usageJSON{}
	}
	row.Usage.CostCap = session.CostCap
	row.Usage.TokenCap = session.TokenCap
	row.Usage.CohortCostCap = session.CohortCostCap
	row.Usage.CohortTokenCap = session.CohortTokenCap
	row.Usage.PausedReason = session.PausedReason
}

type coordinationJSON struct {
	Role     string `json:"role"`
	Lead     string `json:"lead"`
	Reported int    `json:"reported"`
	Expected int    `json:"expected"`
	Complete bool   `json:"complete"`
}

func sessionJSONRow(store *state.State, session state.Session) sessionJSON {
	gateways := session.BoundGateways()
	if gateways == nil {
		gateways = []string{}
	}
	status := "running"
	if session.PausedReason != 0 {
		status = "paused"
	}
	if session.Archived {
		status = "archived"
	}
	row := sessionJSON{
		ID: session.Name, Incarnation: session.Incarnation, Name: session.Name, Agent: session.Agent, Project: session.Project, Repo: session.RepoName(), Status: status,
		Worktree: session.Worktree, Gateways: gateways, Parent: session.Parent,
		Host: session.Host, Account: session.Account,
		Title: session.Title, Resumable: session.ResumeToken != "",
	}
	if len(session.ClosedAgents) > 0 {
		row.PreviousAgents = previousAgentsJSON(session.ClosedAgents)
	}
	if session.PullRequest != 0 {
		row.PullRequest = pullRequestJSONView(session.PullRequestRecord())
	}
	if claim, ok := store.IssueClaimOf(session.Name); ok {
		row.Issue = issueJSONView(claim)
	}
	if level := approval.ToolAccessOf(session.Approvals); level != 0 {
		row.ToolAccess = level.String()
	}
	return row
}

func (h *Handler) sessionListRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	sessions := h.st.SnapshotSessions()
	rows := h.sessionBaseRows(sessions)
	if input.JSON {
		h.enrichSessionRows(ctx, sessions, rows)
	}
	return cli.Rendered(cli.Rows(rows), staticText(h.sessionListText(sessions))), nil
}

func (h *Handler) sessionBaseRows(sessions []state.Session) []sessionJSON {
	rows := make([]sessionJSON, 0, len(sessions))
	for i := range sessions {
		rows = append(rows, sessionJSONRow(h.st, sessions[i]))
	}
	return rows
}

func (h *Handler) enrichSessionRows(ctx context.Context, sessions []state.Session, rows []sessionJSON) {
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
		h.stampCoordination(&rows[idx], session.Name)
	}
}

func (h *Handler) stampCoordination(row *sessionJSON, name string) {
	if h.coord == nil {
		return
	}
	if view, ok := h.coord.CoordinationView(name); ok {
		row.Coordination = &coordinationJSON{
			Role: view.Role, Lead: view.Lead, Reported: view.Reported,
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

func (h *Handler) stampTurn(row *sessionJSON, name string) {
	if h.turns == nil {
		return
	}
	if at, ok := h.turns.TurnStartedAt(name); ok {
		row.TurnStartedAt = &at
	}
}

func (h *Handler) stampBranch(ctx context.Context, row *sessionJSON, session state.Session) {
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
		return contracts.Result{}, &SessionNotFoundError{Name: name}
	}
	row := sessionJSONRow(h.st, sess)
	var ids []string
	if input.JSON {
		h.attachUsage(ctx, &row)
		h.stampTurn(&row, sess.Name)
	} else {
		ids = state.ReadParticipants(h.log, state.ParticipantsPath(h.partDir, name))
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
	name := slugify(raw)
	if name == "" || !sessionNameRe.MatchString(name) {
		return cli.Rendered([]state.TranscriptEntry{}, staticText(h.text(clitext.SessionLogEmpty, nil))), nil
	}
	entries := transcripts.Last(h.log, state.TranscriptPath(h.partDir, name), sessionLogLimit(input))
	if entries == nil {
		entries = []state.TranscriptEntry{}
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

func renderShownTranscript(entries []state.TranscriptEntry, lang i18n.Language) string {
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

func shownLine(entry state.TranscriptEntry, lang i18n.Language) string {
	if entry.Kind == state.KindTurnInterrupted {
		return clitext.RenderNotice(lang, contracts.Notice{Code: contracts.CodeTurnInterrupted})
	}
	return entry.ShownText()
}
