package host

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/instanceid"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

// RunWorktree is the machine-facing façade over the worktree manager. It exists
// so a daemon can drive worktree lifecycle on another machine: the manager's
// work is filesystem work (Lstat, ReadDir, symlink resolution), so it belongs
// where the filesystem is, and the herrscher binary is already over there.
//
// Answered locally rather than forwarded to a daemon, for the same reason
// whoami is: there is no daemon on the far side, and the caller of this verb is
// a daemon on another machine that reads its JSON.
func RunWorktree(ctx context.Context, cliMessages *clitext.Messages, hostMessages *Messages, args []string) error {
	if len(args) == 0 {
		return errWorktreeSubcommand
	}
	flags, err := parseWorktreeFlags(args[0], args[1:])
	if err != nil {
		return err
	}
	if flags.sub == worktreeSubMove {
		return runWorktreeMove(ctx, cliMessages, hostMessages.owner, flags)
	}
	if flags.sub != worktreeSubMaterialize && (flags.repo == "" || flags.name == "") {
		return &worktreeFlagsError{Sub: flags.sub}
	}
	if namespacedWorktreeSub(flags.sub) && !instanceid.Validate(flags.instance) {
		text := renderText(cliMessages, clitext.ClientLanguage(), clitext.WorktreeInstanceInvalid, clitext.Params{clitext.ParamValue: strconv.Quote(flags.instance)})
		return &worktreeInstanceError{text: text}
	}
	return runWorktreeSub(ctx, cliMessages, hostMessages, flags)
}

const (
	worktreeSubCreate      = "create"
	worktreeSubPreExisting = "pre-existing"
	worktreeSubRemove      = "remove"
	worktreeSubMove        = "move"
	worktreeSubMaterialize = "materialize"
)

func namespacedWorktreeSub(sub string) bool {
	return sub == worktreeSubCreate || sub == worktreeSubPreExisting || sub == worktreeSubRemove
}

type worktreeFlags struct {
	sub          string
	repo         string
	name         string
	instance     string
	base         string
	force        bool
	worktreePath string
	op           string
	backend      string
	token        string
	profile      string
	target       string
	manifest     string
	mcp          bool
}

func parseWorktreeFlags(sub string, rest []string) (worktreeFlags, error) {
	flags := flag.NewFlagSet("worktree "+sub, flag.ContinueOnError)
	repo := flags.String("repo", "", "repository root")
	name := flags.String(paramName, "", "logical session name")
	instance := flags.String("instance", "", "daemon instance id (namespaces the layout)")
	base := flags.String("base", "", "ref the new branch starts at (create only)")
	force := flags.Bool("force", false, "remove even with local changes (remove only)")
	worktreePath := flags.String("worktree", "", "worktree to extract into (materialize only), or the session worktree to move")
	step := flags.String("op", "", "session move step (move only)")
	backend := flags.String("backend", "", "backend the conversation of the session belongs to (move only)")
	token := flags.String("token", "", "conversation token of the session (move only)")
	profile := flags.String("profile", "", "account profile the conversation is read from (move only)")
	target := flags.String("target", "", "account profile the conversation is copied to (move only)")
	manifest := flags.String("manifest", "", "captured manifest as JSON (move apply only)")
	mcp := flags.Bool("mcp", false, "regenerate the provider files of the MCP servers read as JSON on stdin (materialize only)")
	if err := flags.Parse(rest); err != nil {
		return worktreeFlags{}, err
	}
	return worktreeFlags{
		sub:          sub,
		repo:         *repo,
		name:         *name,
		instance:     *instance,
		base:         *base,
		force:        *force,
		worktreePath: *worktreePath,
		op:           *step,
		backend:      *backend,
		token:        *token,
		profile:      *profile,
		target:       *target,
		manifest:     *manifest,
		mcp:          *mcp,
	}, nil
}

func runWorktreeSub(ctx context.Context, cliMessages *clitext.Messages, hostMessages *Messages, file worktreeFlags) error {
	worktrees := worktree.NewWorktreer(cliMessages, file.instance)
	switch file.sub {
	case worktreeSubCreate:
		return createWorktree(ctx, worktrees, file)
	case worktreeSubPreExisting:
		return emitJSON(map[string]bool{"preExisting": worktrees.PreExisting(ctx, file.repo, file.name)})
	case worktreeSubRemove:
		return removeWorktree(ctx, worktrees, file)
	case worktreeSubMaterialize:
		if file.mcp {
			return provisionWorktreeMCP(ctx, cliMessages, clitext.ClientLanguage(), file.worktreePath, os.Stdin)
		}
		return materializeWorktree(ctx, hostMessages, cliMessages, clitext.ClientLanguage(), file.worktreePath, os.Stdin)
	default:
		return &unknownWorktreeSubcommandError{Sub: file.sub}
	}
}

func createWorktree(ctx context.Context, wt *worktree.Worktreer, f worktreeFlags) error {
	checkout, err := wt.Checkout(ctx, f.repo, f.name, f.base)
	if err != nil {
		return err
	}
	return emitJSON(map[string]string{"path": checkout.Path, "base": checkout.Base})
}

func removeWorktree(ctx context.Context, wt *worktree.Worktreer, f worktreeFlags) error {
	if err := wt.Remove(ctx, f.repo, f.name, f.force); err != nil {
		return err
	}
	return emitJSON(map[string]bool{"removed": true})
}

func materializeWorktree(ctx context.Context, messages *Messages, cliMessages *clitext.Messages, lang i18n.Language, worktreePath string, src io.Reader) error {
	if worktreePath == "" {
		return errWorktreeMaterializeRequired
	}
	if err := agent.CheckProviderFiles(ctx, worktreePath); err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", err)
	}
	archive, err := readArchive(messages.owner, src, worktreePath)
	if err != nil {
		return messages.Localize(cliMessages, lang, err)
	}
	settings, err := agent.PlanStagedSettings(worktreePath, archive.settings)
	if err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", err)
	}
	if err := extractTar(messages.owner, bytes.NewReader(archive.files), worktreePath); err != nil {
		return messages.Localize(cliMessages, lang, err)
	}
	if err := settings.Apply(); err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", err)
	}
	if err := agent.RecordProviderFiles(worktreePath); err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", err)
	}
	if err := agent.EnsureGitExcludes(ctx, worktreePath); err != nil {
		return err
	}
	return emitJSON(map[string]bool{"materialized": true})
}

func provisionWorktreeMCP(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, worktreePath string, src io.Reader) error {
	if worktreePath == "" {
		return errWorktreeMaterializeRequired
	}
	var payload mcpPayload
	if err := json.NewDecoder(src).Decode(&payload); err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", agent.RedactJSONError(err))
	}
	if err := (agent.Workspaces{SelfToolsOff: payload.SelfToolsOff}).ProvisionMCP(ctx, agent.SessionWorkspace{Worktree: worktreePath, Kind: payload.Kind, Selection: agent.MCPSelection{Servers: payload.Servers}}); err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", err)
	}
	return emitJSON(map[string]bool{"provisioned": true})
}

func emitJSON(v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	logWriteFailure(fmt.Fprintln(os.Stdout, string(payload)))
	return nil
}
