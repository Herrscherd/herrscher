// Package manager runs the lifecycle of the sessions a chat channel hosts: creation,
// switching, budgets, renames and the commands that inspect them.
package manager

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

// Handler holds the dependencies the session/service/agent commands act on.
type Handler struct {
	log                   *slog.Logger
	clock                 func() time.Time
	homes                 *home.Desk
	notices               noticeRouter
	projects              projectChanges
	sup                   supervisor
	wt                    Worktrees
	fg                    forges
	agents                agentStore
	st                    *state.State
	folders               Folders
	messages              *clitext.Messages
	launch                *launch.Chooser
	defaultGateways       []string
	partDir               string
	folds                 *transcripts.Cache
	seed                  func(name, task string) bool
	refuseSeed            func(name, task string)
	sessionClaim          func(name string) (release func(), ok bool)
	sessionStart          func(name string) (release func(), ok bool)
	retireProjection      func(ctx context.Context, session string) ([]string, error)
	retirement            RetirementPlanner
	projectionRetireBound time.Duration
	approvals             Approvals
	hs                    Hosts
	language              func() i18n.Language
	writes                WriteTracker
}

// SetHosts wires the placement resolver. Without it every session is local,
// which is exactly what herrscher did before hosts existed.
func (h *Handler) SetHosts(hs Hosts) { h.hs = hs }

func (h *Handler) worktreesOn(hostName string) (Worktrees, string, error) {
	if hostName == "" || h.hs == nil {
		if hostName != "" {
			return nil, "", h.noHostRegistered(hostName)
		}
		return h.wt, h.st.WorkspaceRoot(), nil
	}
	worktrees, err := h.hs.Worktrees(hostName)
	if err != nil {
		return nil, "", err
	}
	workspaceRoot, err := h.hs.Workspace(hostName)
	if err != nil {
		return nil, "", err
	}
	return worktrees, workspaceRoot, nil
}

// SetLanguageSource wires where the operator language the messages of the session verbs render in is read. It falls back to English when undefined.
func (h *Handler) SetLanguageSource(source func() i18n.Language) { h.language = source }

func (h *Handler) currentLanguage() i18n.Language {
	if h.language == nil {
		return i18n.English
	}
	return i18n.Resolve(h.language())
}

func (h *Handler) text(key clitext.Key, params clitext.Params) string {
	return h.textIn(h.currentLanguage(), key, params)
}

func (h *Handler) textIn(lang i18n.Language, key clitext.Key, params clitext.Params) string {
	text, err := h.messages.Text(lang, key, params)
	if err != nil {
		h.log.Error("render operator text", "key", key, "err", err)
		return string(key)
	}
	return text
}

func (h *Handler) noticeLanguage(raw string) i18n.Language {
	lang, err := i18n.ParseLanguage(raw)
	if err != nil {
		return h.currentLanguage()
	}
	return lang
}

// SetSessionClaim wires the turn slot of a session: a runtime switch holds it from its check until the new runtime is started, and a refused claim means a turn or a queued message is waiting; nil skips the claim.
func (h *Handler) SetSessionClaim(fn func(name string) (release func(), ok bool)) {
	h.sessionClaim = fn
}

// SetSessionStart wires the start guard of a session: a start the operator asks for holds it while the session comes up, and a refused guard means an account change or a runtime switch holds the session; nil skips the guard.
func (h *Handler) SetSessionStart(fn func(name string) (release func(), ok bool)) {
	h.sessionStart = fn
}

// NewHandler builds a Handler. homes opens and tidies the conversations of the
// sessions. chooser decides what each session runs on. approvals knows which
// approval modes its backends hold. partDir is the directory under which
// per-session participant journals live (participants/<name>.log). agents owns the
// durable agent homes used to provision sessions. folders writes what the backend
// of a session reads in its folder. folds is the transcript reader it shares with
// every other view of the sessions.
func NewHandler(messages *clitext.Messages, homes *home.Desk, sup supervisor, wt Worktrees, fg forges, agents agentStore, st *state.State, chooser *launch.Chooser, approvals Approvals, partDir string, defaultGateways []string, folders Folders, folds *transcripts.Cache) *Handler {
	return &Handler{clock: time.Now, projectionRetireBound: SkillProjectionRetireBound, log: obs.NewLogger(os.Stderr, slog.LevelInfo), messages: messages, homes: homes, sup: sup, wt: wt, fg: fg, agents: agents, st: st, folders: folders, launch: chooser, approvals: approvals, partDir: partDir, defaultGateways: defaultGateways, folds: folds}
}

// SetProjectChanges wires the announcement of a session that changes its project, to its gateways and to the events socket.
func (h *Handler) SetProjectChanges(changes projectChanges) { h.projects = changes }

// SetForges gives the handler the forge connections that serve the forge commands.
func (h *Handler) SetForges(fg forges) { h.fg = fg }

// PartDir returns the participants journal directory (used by tests/wiring).
func (h *Handler) PartDir() string { return h.partDir }

// SetSeeder wires the live-session seed injector (host.Seed). The daemon calls
// this; the operator CLI leaves it nil (switch --handoff none still works).
func (h *Handler) SetSeeder(fn func(name, task string) bool) { h.seed = fn }

// SetSeedRefusal wires the announcement of a seed that no attempt delivered, called once after the last attempt.
func (h *Handler) SetSeedRefusal(fn func(name, task string)) { h.refuseSeed = fn }
