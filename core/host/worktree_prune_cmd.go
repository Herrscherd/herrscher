package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const verbWorktreePrune = "prune-merged"

type worktreePruneView struct {
	Project     string           `json:"project"`
	Repo        string           `json:"repo"`
	Base        string           `json:"base"`
	Fingerprint string           `json:"fingerprint"`
	Candidates  []pruneCandidate `json:"candidates"`
	Deleted     []string         `json:"deleted"`
}

type pruneCandidate struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
}

func worktreePruneLeaf(name contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		project, repo := input.Get(paramProject), input.Get(paramRepo)
		if err := repoOfProject(store, project, repo); err != nil {
			return contracts.Result{}, err
		}
		dir, refusal := worktreeBranchesDir(ctx, store, project, repo)
		if refusal.key != "" {
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: refusal.key}, refusal.key, clitext.Params{clitext.ParamName: escapeLine(refusal.name)})
		}
		view, key, err := pruneMerged(ctx, store, dir, strings.TrimSpace(input.Get(paramConfirm)))
		if err != nil {
			return contracts.Result{}, err
		}
		view.Project, view.Repo = project, repoName(project, repo)
		if key == clitext.WorktreePruneUnconfirmed {
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: key}, key, clitext.Params{clitext.ParamValue: view.Fingerprint})
		}
		if key != "" {
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: key}, key, clitext.Params{clitext.ParamName: escapeLine(project)})
		}
		b, err := json.Marshal(view)
		return contracts.DataResult(string(b)), err
	}).Access(contracts.ResourceFolder).Reach(contracts.UIReachAll()).
		Param(paramProject, clitext.CmdParamWorktreeBranchesProject, true).
		Param(paramRepo, clitext.CmdParamWorktreeBranchesRepo, false).
		ValueParam(paramConfirm, clitext.CmdParamWorktreePruneConfirm, false)
}

func pruneMerged(ctx context.Context, store *state.State, dir, confirm string) (worktreePruneView, clitext.Key, error) {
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
	candidates, err := mergedCandidates(ctx, store, dir, base)
	if err != nil {
		return worktreePruneView{}, "", err
	}
	view := worktreePruneView{Base: base, Fingerprint: fingerprintOf(base, candidates), Candidates: candidates, Deleted: []string{}}
	if confirm == "" {
		return view, "", nil
	}
	if confirm != view.Fingerprint {
		return view, clitext.WorktreePruneUnconfirmed, nil
	}
	for _, candidate := range candidates {
		err := sessiondiff.DeleteBranch(ctx, dir, candidate.Name, candidate.Commit)
		if errors.Is(err, sessiondiff.ErrBranchMoved) {
			continue
		}
		if err != nil {
			return view, "", err
		}
		view.Deleted = append(view.Deleted, candidate.Name)
	}
	return view, "", nil
}

func mergedCandidates(ctx context.Context, store *state.State, dir, base string) ([]pruneCandidate, error) {
	kept, err := keptBranches(ctx, store, dir, base)
	if err != nil {
		return nil, err
	}
	branches, _, err := sessiondiff.LocalBranches(ctx, dir, base)
	if err != nil {
		return nil, err
	}
	candidates := []pruneCandidate{}
	for _, branch := range branches {
		if !branch.IsMerged() || kept[branch.Name] {
			continue
		}
		measured, found, err := sessiondiff.BranchDistance(ctx, dir, base, branch.Name)
		if err != nil {
			return nil, err
		}
		if found {
			candidates = append(candidates, pruneCandidate{Name: branch.Name, Commit: measured.Commit})
		}
	}
	slices.SortFunc(candidates, func(a, b pruneCandidate) int { return strings.Compare(a.Name, b.Name) })
	return candidates, nil
}

func keptBranches(ctx context.Context, store *state.State, dir, base string) (map[string]bool, error) {
	kept := map[string]bool{strings.TrimPrefix(base, "origin/"): true}
	checkedOut, err := sessiondiff.CheckedOutBranches(ctx, dir)
	if err != nil {
		return nil, err
	}
	for _, branch := range checkedOut {
		kept[branch] = true
	}
	for branch := range sessionBranches(ctx, store) {
		kept[branch] = true
	}
	return kept, nil
}

func fingerprintOf(base string, candidates []pruneCandidate) string {
	var listing strings.Builder
	listing.WriteString("base " + base + "\n")
	for _, candidate := range candidates {
		listing.WriteString(candidate.Name + "\t" + candidate.Commit + "\n")
	}
	sum := sha256.Sum256([]byte(listing.String()))
	return hex.EncodeToString(sum[:])
}
