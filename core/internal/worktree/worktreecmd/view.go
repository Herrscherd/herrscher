package worktreecmd

import (
	"encoding/json"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type worktreesView struct {
	Worktrees   []worktreeView `json:"worktrees"`
	Unreachable []string       `json:"unreachable,omitempty"`
}

type worktreeView struct {
	Host         string  `json:"host"`
	Path         string  `json:"path"`
	Repo         string  `json:"repo"`
	Session      *string `json:"session"`
	Missing      bool    `json:"missing"`
	Broken       bool    `json:"broken"`
	Branch       string  `json:"branch"`
	Base         string  `json:"base"`
	Head         string  `json:"head"`
	Dirty        bool    `json:"dirty"`
	Merged       *bool   `json:"merged"`
	BaseStale    bool    `json:"baseStale"`
	Ahead        *int    `json:"ahead"`
	Behind       *int    `json:"behind"`
	Size         *int64  `json:"size"`
	SizeComplete *bool   `json:"sizeComplete"`
	FreeSince    *int64  `json:"freeSince"`
	Unpushed     *int    `json:"unpushed"`
}

// EncodeWorktrees returns the JSON a host answers for its worktrees.
func EncodeWorktrees(worktrees []worktree.Worktree) ([]byte, error) {
	return json.Marshal(viewOfWorktrees(worktrees))
}

func viewOfWorktrees(worktrees []worktree.Worktree) worktreesView {
	views := make([]worktreeView, 0, len(worktrees))
	for index := range worktrees {
		views = append(views, viewOfWorktree(&worktrees[index]))
	}
	return worktreesView{Worktrees: views}
}

func viewOfWorktree(found *worktree.Worktree) worktreeView {
	view := worktreeView{
		Path:      found.Path,
		Repo:      found.Repository,
		Session:   sessionOrNone(found.Session),
		Missing:   found.Condition == worktree.Missing,
		Broken:    found.Condition == worktree.Broken,
		Branch:    found.Branch,
		Head:      found.Head,
		Dirty:     found.Dirty,
		BaseStale: found.StaleBase,
		FreeSince: found.FreeSince,
		Unpushed:  found.Unpushed,
	}
	if found.Condition == worktree.Readable {
		view.Size, view.SizeComplete = &found.Usage.Bytes, &found.Usage.Complete
	}
	if comparison := found.Comparison; comparison != nil {
		view.Base, view.Merged = comparison.Base, &comparison.Merged
		view.Ahead, view.Behind = &comparison.Ahead, &comparison.Behind
	}
	return view
}

func sessionOrNone(session string) *string {
	if session == "" {
		return nil
	}
	return &session
}

type branchesView struct {
	Project           string             `json:"project"`
	Repo              string             `json:"repo"`
	Current           string             `json:"current"`
	Default           string             `json:"default"`
	CheckedOut        []string           `json:"checkedOut"`
	Local             []localBranchView  `json:"local"`
	LocalTruncated    bool               `json:"localTruncated"`
	Remote            []remoteBranchView `json:"remote"`
	RemoteTruncated   bool               `json:"remoteTruncated"`
	FetchedAt         *string            `json:"fetchedAt,omitempty"`
	AcceptsBranchName bool               `json:"acceptsBranchName"`
}

type localBranchView struct {
	Name       string  `json:"name"`
	LastCommit int64   `json:"lastCommit"`
	CheckedOut bool    `json:"checkedOut"`
	Session    *string `json:"session"`
	Ahead      *int    `json:"ahead"`
	Behind     *int    `json:"behind"`
	Merged     *bool   `json:"merged"`
}

type remoteBranchView struct {
	Name       string `json:"name"`
	LastCommit int64  `json:"lastCommit"`
	Ahead      *int   `json:"ahead"`
	Behind     *int   `json:"behind"`
	Merged     *bool  `json:"merged"`
}

func viewOfBranches(target worktree.Target, branches worktree.Branches) branchesView {
	view := branchesView{
		Project:           target.Project,
		Repo:              target.Name(),
		Current:           branches.Current,
		Default:           branches.Default,
		CheckedOut:        append([]string{}, branches.CheckedOut...),
		Local:             make([]localBranchView, 0, len(branches.Local)),
		LocalTruncated:    branches.LocalTruncated,
		Remote:            make([]remoteBranchView, 0, len(branches.Remote)),
		RemoteTruncated:   branches.RemoteTruncated,
		AcceptsBranchName: true,
	}
	if !branches.FetchedAt.IsZero() {
		fetched := branches.FetchedAt.UTC().Format(time.RFC3339)
		view.FetchedAt = &fetched
	}
	for _, branch := range branches.Local {
		ahead, behind, merged := distanceOf(branch.Local)
		view.Local = append(view.Local, localBranchView{
			Name:       branch.Local.Name,
			LastCommit: branch.Local.LastCommit,
			CheckedOut: branch.CheckedOut,
			Session:    sessionOrNone(branch.Session),
			Ahead:      ahead,
			Behind:     behind,
			Merged:     merged,
		})
	}
	for _, branch := range branches.Remote {
		ahead, behind, merged := distanceOf(branch)
		view.Remote = append(view.Remote, remoteBranchView{Name: branch.Name, LastCommit: branch.LastCommit, Ahead: ahead, Behind: behind, Merged: merged})
	}
	return view
}

func distanceOf(branch sessiondiff.LocalBranch) (*int, *int, *bool) {
	if !branch.Compared {
		return nil, nil, nil
	}
	merged := branch.IsMerged()
	return &branch.Ahead, &branch.Behind, &merged
}

type deletedView struct {
	Branch  string `json:"branch"`
	Deleted bool   `json:"deleted"`
}

type deletedWorktreeView struct {
	Path    string `json:"path"`
	Deleted bool   `json:"deleted"`
}

type attachedView struct {
	Branch string `json:"branch"`
	Path   string `json:"path"`
}

type pruningView struct {
	Project     string             `json:"project"`
	Repo        string             `json:"repo"`
	Base        string             `json:"base"`
	Fingerprint string             `json:"fingerprint"`
	Truncated   bool               `json:"truncated"`
	Candidates  []mergedBranchView `json:"candidates"`
	Deleted     []string           `json:"deleted"`
	Kept        []keptBranchView   `json:"kept"`
}

type mergedBranchView struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
}

type keptBranchView struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

func viewOfPruning(target worktree.Target, pruning worktree.Pruning) pruningView {
	view := pruningView{
		Project:     target.Project,
		Repo:        target.Name(),
		Base:        pruning.Review.Base,
		Fingerprint: pruning.Review.Fingerprint,
		Truncated:   pruning.Review.Truncated,
		Candidates:  make([]mergedBranchView, 0, len(pruning.Review.Branches)),
		Deleted:     append([]string{}, pruning.Deleted...),
		Kept:        make([]keptBranchView, 0, len(pruning.Kept)),
	}
	for _, branch := range pruning.Review.Branches {
		view.Candidates = append(view.Candidates, mergedBranchView(branch))
	}
	for _, branch := range pruning.Kept {
		view.Kept = append(view.Kept, keptBranchView{Name: branch.Name, Reason: wordOf(branch.Reason)})
	}
	return view
}

func wordOf(reason worktree.KeptReason) string {
	switch reason {
	case worktree.KeptMoved:
		return "moved"
	case worktree.KeptCheckedOut:
		return "checked_out"
	case worktree.KeptNotRestored:
		return "not_restored"
	}
	return ""
}
