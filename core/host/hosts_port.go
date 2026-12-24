package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const (
	defaultHostWaitLimit    = manager.HostRoomWait
	defaultHostPollInterval = 5 * time.Second
)

type hostPlacer struct {
	messages       *clitext.Messages
	lang           languageSource
	warn           io.Writer
	st             *state.State
	layout         RuntimeLayout
	sshVersion     *runner.SSHVersion
	local          *worktree.Worktreer
	sourceVersion  func() string
	newRemote      func(runner.SSH, string) *worktree.Remote
	binaryVerifier binaryVerifier

	waitLimit    time.Duration
	pollInterval time.Duration
	queue        *admissionQueue
	workspaces   agent.Workspaces
}

type admissionQueue struct {
	mu      sync.Mutex
	issued  uint64
	waiting map[string][]uint64
}

func newAdmissionQueue() *admissionQueue {
	return &admissionQueue{waiting: make(map[string][]uint64)}
}

func (q *admissionQueue) join(name string) uint64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.issued++
	q.waiting[name] = append(q.waiting[name], q.issued)
	return q.issued
}

func (q *admissionQueue) isNext(name string, ticket uint64) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	line := q.waiting[name]
	return len(line) > 0 && line[0] == ticket
}

func (q *admissionQueue) leave(name string, ticket uint64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	line := slices.DeleteFunc(q.waiting[name], func(queued uint64) bool { return queued == ticket })
	if len(line) == 0 {
		delete(q.waiting, name)
		return
	}
	q.waiting[name] = line
}

type binaryVerifier func(ctx context.Context, transport runner.SSH, bin, digest string) error

func newHostPlacer(messages *clitext.Messages, lang languageSource, warn io.Writer, hostState *state.State, layout RuntimeLayout, sshVersion *runner.SSHVersion, instanceID string, local *worktree.Worktreer, sourceVersion func() string, workspaces agent.Workspaces) hostPlacer {
	return hostPlacer{
		messages:      messages,
		lang:          lang,
		warn:          warn,
		st:            hostState,
		layout:        layout,
		sshVersion:    sshVersion,
		local:         local,
		sourceVersion: sourceVersion,
		newRemote: func(r runner.SSH, bin string) *worktree.Remote {
			return worktree.NewRemote(messages, r, bin, instanceID)
		},
		binaryVerifier: runner.VerifyBinaryOver,
		waitLimit:      defaultHostWaitLimit,
		pollInterval:   defaultHostPollInterval,
		queue:          newAdmissionQueue(),
		workspaces:     workspaces,
	}
}

func (p hostPlacer) resolve(name string) (fleet.Host, *worktree.Remote, error) {
	host, ok := p.st.FindHost(name)
	if !ok {
		return fleet.Host{}, nil, unknownHost(p.st, name, "")
	}
	if host.Bin == "" {
		return fleet.Host{}, nil, &hostNotProvisionedError{Name: name}
	}
	transport, err := sshRunner(p.messages, p.lang, p.warn, p.layout, p.sshVersion, host)
	if err != nil {
		return fleet.Host{}, nil, err
	}
	return host, p.newRemote(transport, host.Bin), nil
}

func (p hostPlacer) Ready(ctx context.Context, name string) (*state.HostSlot, error) {
	if name == "" {
		return state.NoHostSlot(), nil
	}
	host, _ := p.st.FindHost(name)
	if host.WhenFull != fleet.FullWait {
		return p.admit(ctx, name)
	}
	return p.awaitRoom(ctx, name)
}

func (p hostPlacer) awaitRoom(ctx context.Context, name string) (*state.HostSlot, error) {
	ticket := p.queue.join(name)
	defer p.queue.leave(name, ticket)
	limit := time.NewTimer(p.waitLimit)
	defer limit.Stop()
	poll := time.NewTicker(p.pollInterval)
	defer poll.Stop()
	var last error
	for {
		if p.queue.isNext(name, ticket) {
			slot, err := p.admitWithin(ctx, name)
			if err == nil || !retryableAdmission(err) {
				return slot, err
			}
			last = err
		}
		select {
		case <-ctx.Done():
			return nil, withLastAttempt(ctx.Err(), last)
		case <-limit.C:
			return nil, withLastAttempt(errHostWaitLimit, last)
		case <-poll.C:
		}
	}
}

func withLastAttempt(cause, last error) error {
	if last == nil {
		return cause
	}
	return fmt.Errorf("%w: %w", cause, last)
}

func retryableAdmission(err error) bool {
	return errors.Is(err, fleet.ErrFull) || errors.Is(err, errHostUnreachable)
}

func (p hostPlacer) admitWithin(ctx context.Context, name string) (*state.HostSlot, error) {
	admitCtx, cancel := context.WithTimeout(ctx, p.waitLimit)
	defer cancel()
	slot, err := p.admit(admitCtx, name)
	if err != nil && ctx.Err() == nil && admitCtx.Err() != nil {
		return nil, errHostWaitLimit
	}
	return slot, err
}

func (p hostPlacer) admit(ctx context.Context, name string) (*state.HostSlot, error) {
	host, _, err := p.resolve(name)
	if err != nil {
		return nil, err
	}
	transport, err := sshRunner(p.messages, p.lang, p.warn, p.layout, p.sshVersion, host)
	if err != nil {
		return nil, err
	}
	if host.KeyChanged != "" {
		return nil, withDetail(errHostKeyChanged, fmt.Sprintf("host %q, pinned %s, now %s", name, host.HostKey, host.KeyChanged))
	}
	if verifyErr := p.verifyBinary(ctx, host, transport); verifyErr != nil {
		return nil, verifyErr
	}
	if p.sourceVersion != nil {
		if want := p.sourceVersion(); want != "" && host.Version != want {
			return nil, &hostVersionMismatchError{Name: name, Have: host.Version, Want: want}
		}
	}
	slot, err := p.st.ReserveHostSlot(name, host.MaxSessions)
	if errors.Is(err, fleet.ErrFull) {
		return nil, withDetail(fleet.ErrFull, fmt.Sprintf("host %q holds its %d sessions", name, host.MaxSessions))
	}
	return slot, err
}

func (p hostPlacer) verifyBinary(ctx context.Context, host fleet.Host, transport runner.SSH) error {
	err := p.binaryVerifier(ctx, transport, host.Bin, host.BinSHA256)
	if err == nil || !runner.IsTransportFailure(err) {
		return err
	}
	return fmt.Errorf("%w: %w", errHostUnreachable, err)
}

func (p hostPlacer) Worktrees(name string) (manager.Worktrees, error) {
	if name == "" {
		return p.local, nil
	}
	_, rem, err := p.resolve(name)
	if err != nil {
		return nil, err
	}
	return rem, nil
}

func (p hostPlacer) Workspace(name string) (string, error) {
	if name == "" {
		return p.st.WorkspaceRoot(), nil
	}
	host, _, err := p.resolve(name)
	if err != nil {
		return "", err
	}
	return host.Workspace, nil
}

func (p hostPlacer) Materialize(ctx context.Context, name string, assigned agent.Agent, worktreePath string) error {
	if name == "" {
		return p.workspaces.Materialize(ctx, assigned, worktreePath, agent.SelfBin())
	}
	host, rem, err := p.resolve(name)
	if err != nil {
		return err
	}
	payload, err := stageAgentTar(ctx, p.messages, p.workspaces, assigned, worktreePath, host.Bin)
	if err != nil {
		return err
	}
	return rem.Materialize(ctx, worktreePath, payload)
}

func (p hostPlacer) MaterializeMCP(ctx context.Context, name, kind string, selection agent.MCPSelection, worktreePath string) error {
	if name == "" {
		return p.workspaces.ProvisionMCP(ctx, agent.SessionWorkspace{Worktree: worktreePath, Kind: kind, Selection: selection})
	}
	_, rem, err := p.resolve(name)
	if err != nil {
		return err
	}
	payload, err := mcpServersPayload(kind, selection, p.workspaces.SelfToolsOff)
	if err != nil {
		return err
	}
	return rem.ProvisionMCP(ctx, worktreePath, payload)
}

type mcpPayload struct {
	Kind         string            `json:"kind"`
	Servers      []agent.MCPServer `json:"servers"`
	SelfToolsOff bool              `json:"selfToolsOff,omitempty"`
}

func mcpServersPayload(kind string, selection agent.MCPSelection, selfToolsOff bool) (io.Reader, error) {
	payload, err := json.Marshal(mcpPayload{Kind: kind, Servers: selection.Servers, SelfToolsOff: selfToolsOff})
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(payload), nil
}

func (p hostPlacer) CheckProject(name, project string) error {
	if name == "" {
		return nil
	}
	host, ok := p.st.FindHost(name)
	if !ok {
		return unknownHost(p.st, name, "")
	}
	return checkProject(host, project)
}

func (p hostPlacer) CheckAccount(ctx context.Context, name, vendor, profile string) error {
	remote, err := p.remoteWorktreeOn(name, "", "", vendor)
	if err != nil {
		return err
	}
	return checkAccountChoice(ctx, remoteAccounts{remote: remote}, profile)
}

func (p hostPlacer) accountEndFor(sess state.Session) (accountEnd, error) {
	if sess.Host == "" {
		return localAccounts{messages: p.messages, vendor: sess.Vendor, dir: backendDir(sess)}, nil
	}
	remote, err := p.remoteWorktreeOn(sess.Host, sess.RepoName(), sess.RemoteDir(), sess.Vendor)
	if err != nil {
		return nil, err
	}
	return remoteAccounts{remote: remote, bounds: defaultAccountBounds()}, nil
}

func (p hostPlacer) remoteWorktreeOn(hostName, project, dir, backend string) (sessionmove.RemoteWorktree, error) {
	host, _, err := p.resolve(hostName)
	if err != nil {
		return sessionmove.RemoteWorktree{}, err
	}
	transport, err := sshRunner(p.messages, p.lang, p.warn, p.layout, p.sshVersion, host)
	if err != nil {
		return sessionmove.RemoteWorktree{}, err
	}
	return sessionmove.RemoteWorktree{Run: transport, Bin: host.Bin, Repo: projects.RepoDirectory(host.Workspace, project), Instance: p.local.InstanceID(), Dir: dir, Backend: backend}, nil
}

func (p hostPlacer) EnsureProject(ctx context.Context, name, project, repo string) error {
	if name == "" {
		return nil
	}
	host, _, err := p.resolve(name)
	if err != nil {
		return err
	}
	if projectErr := checkProject(host, project); projectErr != nil {
		return projectErr
	}
	if project == "" {
		return nil
	}
	run, err := runnerFor(p.messages, p.lang, p.warn, p.layout, p.sshVersion, host)
	if err != nil {
		return err
	}
	if _, captureErr := capture(ctx, run, "test", "-d", repo+"/.git"); captureErr == nil {
		return nil
	}
	origin, err := originOf(ctx, filepath.Join(p.st.WorkspaceRoot(), filepath.Base(repo)))
	if err != nil {
		return p.messages.CausedFailure(i18n.English, err, clitext.HostsClone, map[string]any{"Project": project, "Host": name})
	}
	if refuseErr := gitenv.RefuseCloneOrigin(origin); refuseErr != nil {
		return p.messages.CausedFailure(i18n.English, refuseErr, clitext.HostsClone, map[string]any{"Project": project, clitext.ParamHost: name})
	}
	if _, cloneErr := capture(ctx, run, "git", "clone", "--", origin, repo); cloneErr != nil {
		return cloneErr
	}
	return nil
}

func originOf(ctx context.Context, dir string) (string, error) {
	cmd := gitenv.CommandIn(ctx, dir, "remote", "get-url", "origin")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", &originReadError{Dir: dir, Msg: msg}
	}
	url := strings.TrimSpace(stdout.String())
	if url == "" {
		return "", &noOriginError{Dir: dir}
	}
	return url, nil
}

func checkProject(host fleet.Host, project string) error {
	if host.AllProjects {
		return nil
	}
	if project == "" {
		return withDetail(errProjectMissing, fmt.Sprintf("host %q", host.Name))
	}
	if !slices.Contains(host.Projects, project) {
		return withDetail(errProjectNotAllowed, fmt.Sprintf("%q on host %q", project, host.Name))
	}
	return nil
}
