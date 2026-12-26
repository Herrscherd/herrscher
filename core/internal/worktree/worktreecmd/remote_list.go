package worktreecmd

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	remoteListParallelism = 4
	remoteListBound       = 30 * time.Second
)

type remoteListing struct {
	host      string
	worktrees []worktreeView
	err       error
}

type remoteWorktrees struct {
	Worktrees []worktreeView `json:"worktrees"`
}

func (c commands) withHosts(ctx context.Context, local worktreesView) worktreesView {
	names := c.remotes.Names()
	if len(names) == 0 {
		return local
	}
	projects := c.inventory.ProjectNames()
	listings := make([]remoteListing, len(names))
	slots := make(chan struct{}, remoteListParallelism)
	var wait sync.WaitGroup
	for index, name := range names {
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			listings[index] = c.listHost(ctx, name, projects)
		})
	}
	wait.Wait()
	return c.merge(local, listings)
}

func (c commands) listHost(ctx context.Context, host string, projects []string) remoteListing {
	bounded, cancel := context.WithTimeout(ctx, remoteListBound)
	defer cancel()
	raw, listErr := c.remotes.List(bounded, host, projects)
	if listErr != nil {
		return remoteListing{host: host, err: listErr}
	}
	var listed remoteWorktrees
	if decodeErr := json.Unmarshal(raw, &listed); decodeErr != nil {
		return remoteListing{host: host, err: decodeErr}
	}
	for index := range listed.Worktrees {
		listed.Worktrees[index].Host = host
		listed.Worktrees[index].Session = c.sessionOn(host, listed.Worktrees[index].Path)
	}
	return remoteListing{host: host, worktrees: listed.Worktrees}
}

func (c commands) sessionOn(host, path string) *string {
	session, held := c.inventory.SessionOn(host, path)
	if !held {
		return nil
	}
	return sessionOrNone(session)
}

func (c commands) merge(local worktreesView, listings []remoteListing) worktreesView {
	for _, listing := range listings {
		if listing.err != nil {
			local.Unreachable = append(local.Unreachable, listing.host)
			continue
		}
		local.Worktrees = append(local.Worktrees, listing.worktrees...)
	}
	return local
}

func renderList(messages *clitext.Messages, lang i18n.Language, view worktreesView) (string, error) {
	lines := make([]string, 0, len(view.Worktrees)+1)
	for _, found := range view.Worktrees {
		line, err := listLine(messages, lang, found)
		if err != nil {
			return "", err
		}
		lines = append(lines, line)
	}
	if len(view.Unreachable) > 0 {
		line, err := messages.Text(lang, clitext.WorktreeListUnreachable, clitext.Params{
			clitext.ParamNames: strings.Join(view.Unreachable, ", "),
		})
		if err != nil {
			return "", err
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), nil
}

func listLine(messages *clitext.Messages, lang i18n.Language, found worktreeView) (string, error) {
	host := found.Host
	if host == "" {
		local, err := messages.Text(lang, clitext.WorktreeListLocal, nil)
		if err != nil {
			return "", err
		}
		host = local
	}
	return messages.Text(lang, clitext.WorktreeListLine, clitext.Params{
		clitext.ParamHost:   host,
		clitext.ParamPath:   found.Path,
		clitext.ParamBranch: found.Branch,
	})
}
