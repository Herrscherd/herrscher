package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const verbWorktreePrune = "prune-merged"

const (
	keptMoved       = "moved"
	keptCheckedOut  = "checked_out"
	keptNotRestored = "not_restored"
)

type worktreePruneView struct {
	Project     string           `json:"project"`
	Repo        string           `json:"repo"`
	Base        string           `json:"base"`
	Fingerprint string           `json:"fingerprint"`
	Truncated   bool             `json:"truncated"`
	Candidates  []pruneCandidate `json:"candidates"`
	Deleted     []string         `json:"deleted"`
	Kept        []prunedBranch   `json:"kept"`
}

type pruneCandidate struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
}

type prunedBranch struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

func worktreePruneLeaf(name contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State, log *slog.Logger) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		project, repo := input.Get(paramProject), input.Get(paramRepo)
		if err := repoOfProject(store, project, repo); err != nil {
			return contracts.Result{}, err
		}
		dir, refusal := worktreeBranchesDir(ctx, store, project, repo)
		if refusal.key != "" {
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: refusal.key}, refusal.key, clitext.Params{clitext.ParamName: escapeLine(refusal.name)})
		}
		view, key, err := pruneMerged(ctx, dir, strings.TrimSpace(input.Get(paramConfirm)), log)
		if err != nil {
			return contracts.Result{}, err
		}
		view.Project, view.Repo = project, repoName(project, repo)
		switch key {
		case "":
		case clitext.WorktreePruneUnconfirmed:
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: key}, key, clitext.Params{clitext.ParamValue: view.Fingerprint})
		case clitext.WorktreePruneTruncated:
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: key}, key, nil)
		default:
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: key}, key, clitext.Params{clitext.ParamName: escapeLine(project)})
		}
		b, err := json.Marshal(view)
		return contracts.DataResult(string(b)), err
	}).Access(contracts.ResourceFolder).Reach(contracts.UIReachAll()).
		Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
		Param(paramProject, clitext.CmdParamWorktreeBranchesProject, true).
		Param(paramRepo, clitext.CmdParamWorktreeBranchesRepo, false).
		ValueParam(paramConfirm, clitext.CmdParamWorktreePruneConfirm, false)
}

func pruneMerged(ctx context.Context, dir, confirm string, log *slog.Logger) (worktreePruneView, clitext.Key, error) {
	base, err := sessiondiff.ResolveBase(ctx, dir)
	if errors.Is(err, sessiondiff.ErrNoBase) {
		return worktreePruneView{}, clitext.WorktreeDeleteBranchNoBase, nil
	}
	if errors.Is(err, sessiondiff.ErrStaleBase) {
		return worktreePruneView{}, clitext.WorktreeBaseStale, nil
	}
	if err != nil {
		return worktreePruneView{}, "", err
	}
	candidates, truncated, err := mergedCandidates(ctx, dir, base)
	if err != nil {
		return worktreePruneView{}, "", err
	}
	view := worktreePruneView{
		Base:        base,
		Fingerprint: fingerprintOf(base, candidates),
		Truncated:   truncated,
		Candidates:  candidates,
		Deleted:     []string{},
		Kept:        []prunedBranch{},
	}
	if confirm == "" {
		return view, "", nil
	}
	if truncated {
		return view, clitext.WorktreePruneTruncated, nil
	}
	if confirm != view.Fingerprint {
		return view, clitext.WorktreePruneUnconfirmed, nil
	}
	if err := deleteCandidates(ctx, dir, candidates, &view, log); err != nil {
		return view, "", err
	}
	return view, "", nil
}

func mergedCandidates(ctx context.Context, dir, base string) ([]pruneCandidate, bool, error) {
	kept, err := keptBranches(ctx, dir, base)
	if err != nil {
		return nil, false, err
	}
	branches, truncated, err := sessiondiff.LocalBranches(ctx, dir, base)
	if err != nil {
		return nil, false, err
	}
	candidates := []pruneCandidate{}
	for _, branch := range branches {
		if !branch.IsMerged() || kept[branch.Name] {
			continue
		}
		measured, found, err := sessiondiff.BranchDistance(ctx, dir, base, branch.Name)
		if err != nil {
			return nil, false, err
		}
		if found {
			candidates = append(candidates, pruneCandidate{Name: branch.Name, Commit: measured.Commit})
		}
	}
	slices.SortFunc(candidates, func(a, b pruneCandidate) int { return strings.Compare(a.Name, b.Name) })
	return candidates, truncated, nil
}

func keptBranches(ctx context.Context, dir, base string) (map[string]bool, error) {
	kept := map[string]bool{strings.TrimPrefix(base, "origin/"): true}
	checkedOut, err := sessiondiff.CheckedOutBranches(ctx, dir)
	if err != nil {
		return nil, err
	}
	for _, branch := range checkedOut {
		kept[branch] = true
	}
	return kept, nil
}

func deleteCandidates(ctx context.Context, dir string, candidates []pruneCandidate, view *worktreePruneView, log *slog.Logger) error {
	for _, candidate := range candidates {
		reason, err := deleteCandidate(ctx, dir, candidate, log)
		if err != nil {
			return err
		}
		if reason != "" {
			view.Kept = append(view.Kept, prunedBranch{Name: candidate.Name, Reason: reason})
			continue
		}
		view.Deleted = append(view.Deleted, candidate.Name)
	}
	return nil
}

func deleteCandidate(ctx context.Context, dir string, candidate pruneCandidate, log *slog.Logger) (string, error) {
	moved, err := pruneDelete(ctx, dir, candidate)
	if err != nil {
		return "", err
	}
	if moved {
		return keptMoved, nil
	}
	return pruneSettle(ctx, dir, candidate, log)
}

func pruneDelete(ctx context.Context, dir string, candidate pruneCandidate) (bool, error) {
	err := sessiondiff.DeleteBranch(ctx, dir, candidate.Name, candidate.Commit)
	if errors.Is(err, sessiondiff.ErrBranchMoved) {
		return true, nil
	}
	return false, err
}

func pruneSettle(ctx context.Context, dir string, candidate pruneCandidate, log *slog.Logger) (string, error) {
	checked, err := checkedOutAt(ctx, dir, candidate.Name)
	if err != nil || !checked {
		return "", err
	}
	err = sessiondiff.RestoreBranch(ctx, dir, candidate.Name, candidate.Commit)
	if errors.Is(err, sessiondiff.ErrBranchExists) {
		return keptCheckedOut, nil
	}
	if errors.Is(err, sessiondiff.ErrBranchNotRestored) {
		log.Warn("worktree prune: a branch checked out in a worktree could not be restored, kept as not_restored", "ref", "refs/heads/"+candidate.Name, "err", err)
		return keptNotRestored, nil
	}
	return keptCheckedOut, err
}

func checkedOutAt(ctx context.Context, dir, name string) (bool, error) {
	checked, err := sessiondiff.CheckedOutBranches(ctx, dir)
	if err != nil {
		return false, err
	}
	return slices.Contains(checked, name), nil
}

func fingerprintOf(base string, candidates []pruneCandidate) string {
	var listing strings.Builder
	listing.WriteString(base + "\n")
	for _, candidate := range candidates {
		listing.WriteString(candidate.Name + "\t" + candidate.Commit + "\n")
	}
	sum := sha256.Sum256([]byte(listing.String()))
	return hex.EncodeToString(sum[:])
}
