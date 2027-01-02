// Package state persists the herrscher daemon state: sessions, roles, schedules and transcripts.
package state

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/localreview"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	privateDirMode  = 0o750
	privateFileMode = 0o600
)

var (
	errSessionExists = errors.New("session already exists")
	errNoSession     = errors.New("no such session")
)

// Session is one bridged channel/post supervised by the daemon.
type Session struct {
	ID       string `json:"id,omitempty"`
	Language string `json:"language,omitempty"`
	Title    string `json:"title,omitempty"`
	// Incarnation is an opaque identity for this specific persisted session
	// object. Closing and recreating the same Name generates a different value.
	Incarnation string `json:"incarnation,omitempty"`
	Name        string `json:"name"`
	ChannelID   string `json:"channelID"`
	Type        string `json:"type"`
	Cmd         string `json:"cmd"`
	Backend     string `json:"backend,omitempty"`
	Vendor      string `json:"vendor,omitempty"`
	// ModelID is the catalog identifier of the chosen model. Unlike Cmd, which is
	// an opaque invocation string, it lets a resume look up the model's ROUTE,
	// so we know whether gateway credentials need to be re-injected. Empty when
	// the session runs a --cmd string instead of a catalog model.
	ModelID         string `json:"modelId,omitempty"`
	Worktree        string `json:"worktree,omitempty"`
	Scratch         bool   `json:"scratch,omitempty"`
	Dir             string `json:"dir,omitempty"`
	Base            string `json:"base,omitempty"`
	Project         string `json:"project,omitempty"`
	Repo            string `json:"repo,omitempty"`
	ProjectID       string `json:"projectId,omitempty"`
	Agent           string `json:"agent,omitempty"`
	SoulFingerprint string `json:"soulFingerprint,omitempty"`
	Person          string `json:"person,omitempty"`
	Guest           bool   `json:"guest,omitempty"`
	Account         string `json:"account,omitempty"`
	Connection      string `json:"connection,omitempty"`
	// Host names the place this session's process runs, as registered by
	// `host add`. Empty means this machine.
	Host      string `json:"host,omitempty"`
	Approvals string `json:"approvals,omitempty"`
	// MemoryProject and MemoryAgent are the memory roots this session files what
	// it learns under. They are separate from Project and Agent on purpose: those
	// two place the session: a workspace sub-directory, a provisioned worktree,
	// while these only say where knowledge goes. Empty means the session
	// contributes to no root.
	MemoryProject   string `json:"memoryProject,omitempty"`
	MemoryProjectID string `json:"memoryProjectId,omitempty"`
	MemoryAgent     string `json:"memoryAgent,omitempty"`
	// ProjectPinned marks MemoryProject as a human's choice. A host guess is left
	// unpinned so the session's first prompt may revise it, once.
	ProjectPinned bool `json:"projectPinned,omitempty"`

	// ResumeToken is the backend's opaque resume id, folded in from each turn's
	// reply so a restart can resume the conversation with --resume. Empty =
	// start fresh.
	ResumeToken     string             `json:"resumeToken,omitempty"`
	InterruptedTurn string             `json:"interruptedTurn,omitempty"`
	ParkedTurns     []parkedturns.Turn `json:"parkedTurns,omitempty"`
	FinishedTurn    string             `json:"finishedTurn,omitempty"`
	TaskDone        bool               `json:"taskDone,omitempty"`

	// Archived marks a session closed-but-kept (session archive): its row,
	// transcript and ResumeToken are retained so /resume can revive it, but the
	// boot loop does not auto-supervise it. Absent/false = live as today.
	Archived bool `json:"archived,omitempty"`

	// Owned marks a channel this session created, and may therefore tidy away
	// when it closes. A session started in a conversation that already existed
	// binds to it instead, and that channel belongs to the people who were
	// already talking in it; closing the session must leave it alone. Absent is the
	// safe default: the worst outcome is a channel left behind.
	Owned bool `json:"owned,omitempty"`

	// Learning config (P1 write side, opt-in). Extractor names a registered
	// curation extractor; empty keeps the plain Curator (no learning). Journal
	// is the call-journal path Consolidate reads (worktree-relative is fine).
	// ConsolidateEvery runs Consolidate every N turns (0 = manual only).
	Extractor        string `json:"extractor,omitempty"`
	Journal          string `json:"journal,omitempty"`
	ConsolidateEvery int    `json:"consolidateEvery,omitempty"`

	Gateways []string `json:"gateways,omitempty"`

	NotifyLevels map[string]string `json:"notifyLevels,omitempty"`

	Salons          map[string]string `json:"salons,omitempty"`
	AdoptedSalons   []string          `json:"adoptedSalons,omitempty"`
	GatewayOpenedAt map[string]string `json:"gatewayOpenedAt,omitempty"`
	ReadCursors     []ReadCursor      `json:"readCursors,omitempty"`

	Participants []string `json:"participants,omitempty"`

	PullRequest             int                        `json:"pullRequest,omitempty"`
	ClosedAgents            []ClosedAgent              `json:"closedAgents,omitempty"`
	PreviousAgentsTotal     int                        `json:"previousAgentsTotal,omitempty"`
	PullRequestState        contracts.PullRequestState `json:"pullRequestState,omitempty"`
	PullRequestDraft        bool                       `json:"pullRequestDraft,omitempty"`
	PullRequestURL          string                     `json:"pullRequestUrl,omitempty"`
	PullRequestRevision     contractsforge.Revision    `json:"pullRequestRevision,omitempty"`
	PullRequestHeadSHA      string                     `json:"pullRequestHeadSha,omitempty"`
	PullRequestMerge        contractsforge.MergeState  `json:"pullRequestMerge,omitempty"`
	PullRequestChecks       contracts.ChecksState      `json:"pullRequestChecks,omitempty"`
	PullRequestLatestReview contractsforge.ReviewID    `json:"pullRequestLatestReview,omitempty"`
	PullRequestAuthor       string                     `json:"pullRequestAuthor,omitempty"`
	PullRequestAdded        *int                       `json:"pullRequestAdded,omitempty"`
	PullRequestRemoved      *int                       `json:"pullRequestRemoved,omitempty"`
	AgentReview             *forge.AgentReview         `json:"agentReview,omitempty"`
	PullRequestReviewers    forge.PullRequestReviewers `json:"pullRequestReviewers,omitzero"`
	CINudgePullRequest      int                        `json:"ciNudgePullRequest,omitempty"`
	CINudgeAttempts         int                        `json:"ciNudgeAttempts,omitempty"`
	CINudgeHead             string                     `json:"ciNudgeHead,omitempty"`
	ReviewNumber            int                        `json:"reviewNumber,omitempty"`
	ReviewMarks             map[string]reviewloop.Mark `json:"reviewMarks,omitempty"`
	ReviewOwn               []reviewloop.Own           `json:"reviewOwn,omitempty"`
	ReviewPending           []reviewloop.Pending       `json:"reviewPending,omitempty"`
	PullRequestEndNotified  int                        `json:"pullRequestEndNotified,omitempty"`
	LineComments            []localreview.Comment      `json:"lineComments,omitempty"`
	LineCommentSeq          int                        `json:"lineCommentSeq,omitempty"`
	PreReview               *localreview.PreReview     `json:"preReview,omitempty"`

	// ApprovalRules are the rules that bind this session alone, on top of the daemon's.
	ApprovalRules []string `json:"approvalRules,omitempty"`

	// Parent names the lead session that delegated this one (result-back P3).
	// Empty = no parent. The coordinator reads it to find the delivery target
	// of this session's completion report (Report).
	Parent string   `json:"parent,omitempty"`
	MCPOff []string `json:"mcpOff,omitempty"`

	// Budget caps (0 = uncapped), persisted from gateway.CreateSession.
	CostCap        float64      `json:"cost_cap,omitempty"`
	TokenCap       uint64       `json:"token_cap,omitempty"`
	CompactPercent *int         `json:"compact_percent,omitempty"`
	CohortCostCap  float64      `json:"cohort_cost_cap,omitempty"`
	CohortTokenCap uint64       `json:"cohort_token_cap,omitempty"`
	PausedReason   pause.Reason `json:"paused_reason,omitempty"`
}

// BoundGateways returns the gateway kinds this session is bound to.
func (s Session) BoundGateways() []string {
	return append([]string(nil), s.Gateways...)
}

// OpenedSalons returns the salons this session opened itself, leaving out the ones adopted from an existing channel.
func (s Session) OpenedSalons() map[string]string {
	opened := make(map[string]string, len(s.Salons))
	for kind, salon := range s.Salons {
		if !slices.Contains(s.AdoptedSalons, kind) {
			opened[kind] = salon
		}
	}
	return opened
}

// ReachesSurface reports whether the session has a conversation on the surface, opened by itself or adopted from an existing channel.
func (s Session) ReachesSurface(surface string) bool {
	return s.Salons[surface] != "" || (slices.Contains(s.Gateways, surface) && s.ChannelID != "")
}

// Conversation tells where the session talks, and which conversations were opened for it.
func (s Session) Conversation() home.Conversation {
	return home.Conversation{Channel: s.ChannelID, Owned: s.Owned, Gateways: s.Gateways, Salons: s.OpenedSalons()}
}

// State is the daemon's persisted configuration. All access is mutex-guarded.
type State struct {
	mu              sync.Mutex                                             `json:"-"`
	path            string                                                 `json:"-"`
	write           func(name string, data []byte, perm os.FileMode) error `json:"-"`
	log             *slog.Logger                                           `json:"-"`
	gen             uint64                                                 `json:"-"`
	snapshotMu      sync.Mutex                                             `json:"-"`
	snapshot        []byte                                                 `json:"-"`
	snapshotGen     uint64                                                 `json:"-"`
	writeMu         sync.Mutex                                             `json:"-"`
	lastWritten     []byte                                                 `json:"-"`
	lastWrittenInfo os.FileInfo                                            `json:"-"`
	flushedGen      uint64                                                 `json:"-"`
	flushedErr      error                                                  `json:"-"`
	checks          map[string]localreview.Check                           `json:"-"`
	openingPR       map[string]bool                                        `json:"-"`
	hostSlots       map[string]int                                         `json:"-"`
	sessionGone     []func(name string)                                    `json:"-"`
	hostTokens      map[string]uint64                                      `json:"-"`
	hostTokenSeq    uint64                                                 `json:"-"`
	sessionRenamed  []func(oldName, newName string)                        `json:"-"`
	agentRenamed    []func(oldName, newName string)                        `json:"-"`
	sessionLive     func(name string) bool                                 `json:"-"`
	Home            home.Ref                                               `json:"home"`
	Workspace       string                                                 `json:"workspace,omitempty"`
	Source          string                                                 `json:"source,omitempty"`
	OperatorLang    string                                                 `json:"operator_lang,omitempty"`
	// Approvals is the daemon-wide rule set, stored rendered ("ask Bash(git
	// push*)") rather than structured: it is what the operator typed, it reads
	// back out of the file, and parsing is already the check that runs before a
	// rule is ever written.
	Approvals []string `json:"approvals,omitempty"`

	ApprovalRecords map[string]RuleRecord `json:"approvalRecords,omitempty"`
	// ApprovalTimeout bounds how long a pending request waits for a human.
	// Empty is five minutes.
	ApprovalTimeout     string                         `json:"approvalTimeout,omitempty"`
	DefaultApprovalMode string                         `json:"defaultApprovalMode,omitempty"`
	DefaultSessionCost  float64                        `json:"defaultSessionCost,omitempty"`
	DefaultDayCost      float64                        `json:"defaultDayCost,omitempty"`
	SubagentsOff        bool                           `json:"subagentsOff,omitempty"`
	SubscriptionsOff    bool                           `json:"subscriptionsOff,omitempty"`
	DevicesOff          bool                           `json:"devicesOff,omitempty"`
	LearnedSkills       string                         `json:"learnedSkills,omitempty"`
	QuietFrom           string                         `json:"quietFrom,omitempty"`
	QuietTo             string                         `json:"quietTo,omitempty"`
	ApprovalRemind      string                         `json:"approvalRemind,omitempty"`
	NoticeOff           map[noticeroute.Event][]string `json:"noticeOff,omitempty"`
	RouteAsk            string                         `json:"routeAsk,omitempty"`
	PlaceCuts           []placeCut                     `json:"placeCuts,omitempty"`
	DefaultSurfaces     *[]string                      `json:"defaultSurfaces,omitempty"`
	GatewaysOff         []string                       `json:"gatewaysOff,omitempty"`
	Sessions            []Session                      `json:"sessions"`
	StatusMessageID     string                         `json:"statusMessageID,omitempty"`
	InstanceID          string                         `json:"instanceID,omitempty"`
	// Schedules holds the proactive schedules. They live here rather than in a
	// store of their own because state.json is already rewritten on every turn
	// (each reply folds its resume token back in): putting them here does not
	// change the write profile, and they inherit the existing mutex and atomic
	// write. See schedules.go for the accessors.
	Schedules     []schedule.Schedule   `json:"schedules,omitempty"`
	IssueTriggers []issuetrigger.Record `json:"issueTriggers,omitempty"`
	// Hosts are the registered places a session can run. They live here for the
	// same reason schedules do: state.json is already rewritten on every turn, so
	// this changes no write profile and inherits the existing mutex and atomic
	// write. See hosts.go for the accessors.
	Hosts           []fleet.Host                         `json:"hosts,omitempty"`
	Projects        []projects.Project                   `json:"projects,omitempty"`
	MCPServers      []mcp.Record                         `json:"mcpServers,omitempty"`
	MCPAgentUse     map[string][]string                  `json:"mcpAgentUse,omitempty"`
	MCPDefaultUse   []string                             `json:"mcpDefaultUse,omitempty"`
	MCPAlwaysLoad   []string                             `json:"mcp_always_load,omitempty"`
	MCPPending      []string                             `json:"mcpPending,omitempty"`
	SkillAgentUse   map[string][]skilllibrary.Activation `json:"skillAgentUse,omitempty"`
	SkillDefaultUse []skilllibrary.Activation            `json:"skillDefaultUse,omitempty"`
	People          []organisation.Person                `json:"people,omitempty"`
	Orgs            []organisation.Org                   `json:"orgs,omitempty"`
	OrgInvites      []organisation.Invite                `json:"orgInvites,omitempty"`
	ProjectInvites  []projects.Invite                    `json:"projectInvites,omitempty"`
	ConnectionMarks []connection.Mark                    `json:"connectionMarks,omitempty"`
	Shares          []connection.Share                   `json:"shares,omitempty"`
	AccessGrants    []connection.Grant                   `json:"accessGrants,omitempty"`
	// Roles is who may run what, keyed by principal ("chat:1234"). Empty means
	// the daemon decides nothing about humans, which is what an install that
	// configured nothing gets. Role definitions are not here: they are in
	// core/internal/authz, so a fifth role is a code change and a review rather
	// than a file nobody reads.
	Roles        map[string]RoleAssignment `json:"roles,omitempty"`
	RoleMappings map[string]string         `json:"roleMappings,omitempty"`
	Devices      *devices.Registry         `json:"devices,omitempty"`
	// SelfRestarts is when each session last restarted the daemon, kept here so the next daemon still knows.
	SelfRestarts map[string]time.Time `json:"selfRestarts,omitempty"`
	// RestartResumes are the sessions whose turn asked for the restart, told to carry on once the daemon is back.
	RestartResumes []string `json:"restartResumes,omitempty"`
	ApprovalDay    string   `json:"approvalDay,omitempty"`
	ApprovalCount  int      `json:"approvalCount,omitempty"`
	ApprovalRemote int      `json:"approvalRemote,omitempty"`
}

// RoleAssignment is one principal's role, plus a name a human can read.
//
// The label decides nothing. It is there because a platform id is not something
// an operator knows by heart, and a table of opaque numbers is a table nobody
// audits. It is not refreshed on its own: keeping it current would mean writing
// this file on every inbound message, which is a disk write on the hottest path
// the daemon has, for a display convenience.
type RoleAssignment struct {
	Role  string `json:"role"`
	Label string `json:"label,omitempty"`
}

// Option configures a State at construction.
type Option func(*State)

// Logger returns an Option that sends the best-effort failures the State records itself to log. Without it they go to slog.Default. The journal and transcript functions take their logger as an argument instead.
func Logger(log *slog.Logger) Option {
	return func(s *State) { s.log = log }
}

// NewState returns an empty state of the current format bound to path (not yet written).
func NewState(path string, opts ...Option) *State {
	return NewStateWith(path, atomicfile.Write, opts...)
}

// NewStateWith returns an empty state of the current format bound to path whose file writes go through write.
func NewStateWith(path string, write func(name string, data []byte, perm os.FileMode) error, opts ...Option) *State {
	store := &State{path: path, write: write}
	for _, opt := range opts {
		opt(store)
	}
	return store
}

// Log returns the logger the State reports through, the one given to Logger or slog.Default.
func (s *State) Log() *slog.Logger {
	if s == nil {
		return slog.Default()
	}
	return s.logger()
}

func (s *State) logger() *slog.Logger {
	if s.log != nil {
		return s.log
	}
	return slog.Default()
}

// ApplyDefaults seeds declarative config.json values into the in-memory state
// for any field not already set, WITHOUT persisting. This keeps config.json the
// source of truth for unset fields while a live /set (which persists to
// state.json) always wins: persisted state > config > empty. Because it never
// writes, removing a value from config.json takes effect on the next restart.
func (s *State) ApplyDefaults(seed *home.Ref, workspace, source string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Home.ID == "" && seed != nil && seed.ID != "" {
		s.Home = *seed
	}
	if s.Home.ID == "" {
		s.Home = home.TerminalRef()
	}
	if s.Workspace == "" {
		s.Workspace = workspace
	}
	if s.Source == "" {
		s.Source = source
	}
}

// LoadState reads state from path; a missing file yields an empty state.
func LoadState(path string, opts ...Option) (*State, error) {
	return readState(path, opts...)
}

// ReadState reads state from path as [LoadState] does, for a client that does not own the state.
func ReadState(path string, opts ...Option) (*State, error) {
	return readState(path, opts...)
}

func readState(path string, opts ...Option) (*State, error) {
	fresh := NewState(path, opts...)
	buf, err := os.ReadFile(filepath.Clean(path))
	if os.IsNotExist(err) {
		fresh.People = newPeople()
		return fresh, nil
	}
	if err != nil {
		return nil, err
	}
	if err := fresh.decode(buf); err != nil {
		return nil, err
	}
	fresh.issueLoadedHostTokens()
	fresh.revalidateExecutionDefaults()
	fresh.AccessGrants = liveGrants(fresh.AccessGrants, time.Now())
	if err := fresh.checkRolesLocked(path); err != nil {
		return nil, err
	}
	return fresh, nil
}

func newSessionID(name string, existing map[string]bool) string {
	base := "s_" + name
	baseID := base
	for n := 1; existing[baseID]; n++ {
		baseID = fmt.Sprintf("%s_%d", base, n)
	}
	return baseID
}

func (s *State) freshSessionIncarnationLocked() string {
	existing := make(map[string]bool, len(s.Sessions))
	for idx := range s.Sessions {
		existing[s.Sessions[idx].Incarnation] = true
	}
	for {
		incarnationID := "inc_" + rand.Text()
		if !existing[incarnationID] {
			return incarnationID
		}
	}
}

// Save atomically writes state to its path.
func (s *State) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *State) compareAndSetSession(name string, holds func(*Session) bool, next, restore func(*Session)) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return false, fmt.Errorf("%w: %q", errNoSession, name)
	}
	if !holds(&s.Sessions[idx]) {
		return false, nil
	}
	next(&s.Sessions[idx])
	if err := s.saveLocked(); err != nil {
		restore(&s.Sessions[idx])
		return false, err
	}
	return true, nil
}

func (s *State) saveLocked() error {
	gen, err := s.stageLocked()
	if err != nil {
		return err
	}
	return s.flush(gen)
}

func setAndSaveLocked[T any](store *State, field *T, value T) error {
	previous := *field
	*field = value
	return store.saveOrRevertLocked(func() { *field = previous })
}

func (s *State) saveOrRevertLocked(revert func()) error {
	if err := s.saveLocked(); err != nil {
		revert()
		return err
	}
	return nil
}

func (s *State) commit(change func() (undo func(), changed bool)) error {
	s.mu.Lock()
	undo, changed := change()
	if !changed {
		s.mu.Unlock()
		return nil
	}
	gen, err := s.stageLocked()
	s.mu.Unlock()
	if err == nil {
		err = s.flush(gen)
	}
	if err == nil {
		return nil
	}
	if revertErr := s.revert(undo); revertErr != nil {
		return fmt.Errorf("%w; the change was undone in memory but the undo could not be saved: %w", err, revertErr)
	}
	return err
}

func (s *State) revert(undo func()) error {
	s.mu.Lock()
	undo()
	gen, err := s.stageLocked()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return s.flush(gen)
}

func (s *State) stageLocked() (uint64, error) {
	buf, err := s.encodeLocked()
	if err != nil {
		return 0, err
	}
	s.gen++
	s.snapshotMu.Lock()
	s.snapshot, s.snapshotGen = buf, s.gen
	s.snapshotMu.Unlock()
	return s.gen, nil
}

func (s *State) flush(gen uint64) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if gen <= s.flushedGen {
		return s.flushedErr
	}
	s.snapshotMu.Lock()
	buf, bufGen := s.snapshot, s.snapshotGen
	s.snapshotMu.Unlock()
	err := s.writeSnapshot(buf)
	s.flushedGen, s.flushedErr = bufGen, err
	return err
}

func (s *State) writeSnapshot(buf []byte) error {
	if s.sameAsDisk(buf) {
		return nil
	}
	s.lastWritten, s.lastWrittenInfo = nil, nil
	if err := os.MkdirAll(filepath.Dir(s.path), privateDirMode); err != nil {
		return err
	}
	if err := s.writeFile(s.path, buf, privateFileMode); err != nil {
		return err
	}
	info, err := os.Stat(s.path)
	if err != nil {
		s.logger().Warn("state: snapshot written but could not be checked, the next save rewrites it", "path", s.path, "err", err)
		return nil
	}
	s.lastWritten, s.lastWrittenInfo = buf, info
	return nil
}

func (s *State) sameAsDisk(buf []byte) bool {
	if s.lastWritten == nil || !bytes.Equal(buf, s.lastWritten) {
		return false
	}
	info, err := os.Stat(s.path)
	return err == nil && os.SameFile(info, s.lastWrittenInfo) &&
		info.Size() == s.lastWrittenInfo.Size() && info.ModTime().Equal(s.lastWrittenInfo.ModTime())
}

func (s *State) writeFile(name string, data []byte, perm os.FileMode) error {
	if s.write == nil {
		return atomicfile.Write(name, data, perm)
	}
	return s.write(name, data, perm)
}

// FindSession returns the session with name (and whether it exists).
func (s *State) FindSession(name string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name == name {
			return cloneSession(s.Sessions[idx]), true
		}
	}
	return Session{}, false
}

func (s *State) addSessionLocked(sess Session) error {
	for i := range s.Sessions {
		if s.Sessions[i].Name == sess.Name {
			return fmt.Errorf("%w: %q", errSessionExists, sess.Name)
		}
	}
	if sess.ID == "" {
		seen := make(map[string]bool)
		for i := range s.Sessions {
			seen[s.Sessions[i].ID] = true
		}
		sess.ID = newSessionID(sess.Name, seen)
	}
	sess.Incarnation = s.freshSessionIncarnationLocked()
	previousProjects := s.cloneProjectsLocked()
	if sess.Project != "" {
		s.ensureMonoProjectLocked(sess.Project)
		if sess.ProjectID == "" {
			sess.ProjectID = s.projectIDOfLocked(sess.Project)
		}
	}
	if sess.MemoryProject != "" && sess.MemoryProjectID == "" {
		sess.MemoryProjectID = s.projectIDOfLocked(sess.MemoryProject)
	}
	previous := s.Sessions
	s.Sessions = append(s.Sessions, sess)
	if err := s.saveLocked(); err != nil {
		s.Sessions = previous
		s.Projects = previousProjects
		return err
	}
	return nil
}

// RemoveSession drops name and persists it; observers hear of it only once saved. It returns the archived transcripts that only the dropped session named as closed sub-agents, once the save is written.
func (s *State) RemoveSession(name string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.Sessions
	kept := make([]Session, 0, len(previous))
	for idx := range previous {
		if previous[idx].Name != name {
			kept = append(kept, previous[idx])
		}
	}
	if err := setAndSaveLocked(s, &s.Sessions, kept); err != nil {
		return nil, err
	}
	delete(s.checks, name)
	for _, observe := range s.sessionGone {
		observe(name)
	}
	return releasedTranscripts(previous, kept), nil
}

// OnSessionRemoved registers observe to run with the name of each session
// RemoveSession drops. It runs under the state lock, so it must not call back
// into the State.
func (s *State) OnSessionRemoved(observe func(name string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessionGone = append(s.sessionGone, observe)
}

// OnSessionRenamed registers observe, run under the state lock with each old and new name.
func (s *State) OnSessionRenamed(observe func(oldName, newName string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessionRenamed = append(s.sessionRenamed, observe)
}

// OnAgentRenamed registers observe, called under the state lock with the old and the new name once RenameAgent has saved.
func (s *State) OnAgentRenamed(observe func(oldName, newName string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.agentRenamed = append(s.agentRenamed, observe)
}

// WhileSessionPresent runs critical under the state lock when the session with
// the given incarnation is in memory, and reports whether it did. The
// incarnation is the identity of one persisted session: it survives a rename,
// and a session created again under the same name gets a new one. critical
// receives the session's current name. Work done in critical is therefore
// ordered against RemoveSession and RenameSession: it either lands before the
// session leaves, and the observers then clean it up, or it finds the session
// gone and does nothing. critical must not call back into the State.
func (s *State) WhileSessionPresent(incarnation string, critical func(name string)) bool {
	if incarnation == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Incarnation == incarnation {
			critical(s.Sessions[idx].Name)
			return true
		}
	}
	return false
}

// RenameSession moves a session to a new name, keeping its ID and Incarnation:
// it is the same persisted object under another label, not a new session. It
// errors when the old name is unknown or the new one is taken, so a rename can
// never silently merge two sessions into one.
//
// Schedules that name the session as their target follow it. They are the only
// other place in state.json that holds a session name, and a schedule left
// pointing at a name nobody carries skips its window in silence on every tick.
func (s *State) RenameSession(oldName, newName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := -1
	for idx := range s.Sessions {
		if s.Sessions[idx].Name == newName && newName != oldName {
			return fmt.Errorf("%w: %q", errSessionExists, newName)
		}
		if s.Sessions[idx].Name == oldName {
			found = idx
		}
	}
	if found < 0 {
		return fmt.Errorf("%w: %q", errNoSession, oldName)
	}
	if oldName == newName {
		return nil
	}
	schedules := slices.Clone(s.Schedules)
	s.Sessions[found].Name = newName
	for idx := range s.Schedules {
		if s.Schedules[idx].Session == oldName {
			s.Schedules[idx].Session = newName
		}
	}
	err := s.saveOrRevertLocked(func() {
		s.Sessions[found].Name = oldName
		s.Schedules = schedules
	})
	if err != nil {
		return err
	}
	if run, ok := s.checks[oldName]; ok {
		delete(s.checks, oldName)
		s.checks[newName] = run
	}
	for _, observe := range s.sessionRenamed {
		observe(oldName, newName)
	}
	return nil
}

// SetHome records the home ref and persists.
func (s *State) SetHome(ref home.Ref) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return setAndSaveLocked(s, &s.Home, ref)
}

// SetWorkspace records the workspace root and persists.
func (s *State) SetWorkspace(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return setAndSaveLocked(s, &s.Workspace, path)
}

// WorkspaceRoot returns the configured workspace, else "".
func (s *State) WorkspaceRoot() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Workspace
}

// SetSource records the herrscher source-checkout path and persists.
func (s *State) SetSource(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return setAndSaveLocked(s, &s.Source, path)
}

// SetOperatorLang records the operator language chosen with /set lang, "" to fall back to the configured one, and persists.
func (s *State) SetOperatorLang(lang string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return setAndSaveLocked(s, &s.OperatorLang, lang)
}

// SourceDir returns the configured herrscher source checkout, else "".
func (s *State) SourceDir() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Source
}

// SetStatusMessageID caches the status embed's message id and persists.
func (s *State) SetStatusMessageID(messageID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return setAndSaveLocked(s, &s.StatusMessageID, messageID)
}

// SnapshotSessions returns a copy of the current sessions.
func (s *State) SnapshotSessions() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := make([]Session, 0, len(s.Sessions))
	for idx := range s.Sessions {
		snapshot = append(snapshot, cloneSession(s.Sessions[idx]))
	}
	return snapshot
}

func cloneSession(sess Session) Session {
	sess.Gateways = slices.Clone(sess.Gateways)
	sess.NotifyLevels = maps.Clone(sess.NotifyLevels)
	return sess
}

// QualifiedName maps a logical session name to the name used on global resources
// (channel title): "<InstanceID>__<name>".
func (s *State) QualifiedName(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.InstanceID + "__" + name
}

// AdoptInstanceID records the instance id in memory only: the next save writes it, and a state nobody saves stays without it.
func (s *State) AdoptInstanceID(instanceID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.InstanceID = instanceID
}

// ErrInstanceIDRecorded reports a SetInstanceID that would replace the instance id the state already records.
var ErrInstanceIDRecorded = errors.New("state already records a different instance id")

// SetInstanceID records the per-daemon instance id and persists it. A state that already records another id refuses
// the change with [ErrInstanceIDRecorded], since the id is frozen once resolved.
func (s *State) SetInstanceID(instanceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.InstanceID != "" && s.InstanceID != instanceID {
		return ErrInstanceIDRecorded
	}
	return setAndSaveLocked(s, &s.InstanceID, instanceID)
}
