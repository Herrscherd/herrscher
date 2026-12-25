package skillrepo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

// Options are the choices of one synchronisation: who acts, whether new upstream skills are created, and whether it only previews.
type Options struct {
	Author       skilllibrary.Author
	Create       bool
	DryRun       bool
	CreatePermit skilllibrary.Permit
	Permit       skilllibrary.Permit
}

// Refusal names an upstream skill that was not taken, with the reason the library or the checks gave.
type Refusal struct {
	Name string
	Err  error
}

// Warning names an upstream skill that holds text a reader should look at before it is accepted, with where it was found.
type Warning struct {
	Name     string
	Findings []skills.Finding
}

// Report says what one synchronisation did, skill by skill.
type Report struct {
	Commit     string
	Created    []string
	Adopted    []string
	Announced  []string
	Proposed   []string
	Unchanged  []string
	Collisions []string
	Refused    []Refusal
	Warnings   []Warning
	Missing    []string
}

// Sync compares the skills of checkout, at commit, with the library and with what the follow handled before, and saves the follow after each change.
func Sync(ctx context.Context, lib *skilllibrary.Library, follow skilllibrary.Follow, checkout, commit string, opts Options) (skilllibrary.Follow, Report, error) {
	report := Report{Commit: commit}
	candidates, err := skilllibrary.ImportablesIn(checkout)
	if err != nil {
		return follow, report, err
	}
	if err := checkRoom(follow, candidates); err != nil {
		return follow, report, err
	}
	seen := make(map[string]bool)
	for _, candidate := range candidates {
		seen[candidate.Name] = true
		if err := syncCandidate(ctx, lib, &follow, candidate, commit, opts, &report); err != nil {
			return follow, report, err
		}
	}
	for index := range follow.Skills {
		if !seen[follow.Skills[index].Name] {
			report.Missing = append(report.Missing, follow.Skills[index].Name)
		}
	}
	follow.Commit = commit
	return follow, report, nil
}

func checkRoom(follow skilllibrary.Follow, candidates []skilllibrary.Importable) error {
	fresh := 0
	for _, candidate := range candidates {
		if !candidate.IsLink() && !follow.Follows(candidate.Name) {
			fresh++
		}
	}
	if len(follow.Skills)+fresh > skilllibrary.MaxFollowedSkills {
		return fmt.Errorf("%d skills at most: %w", skilllibrary.MaxFollowedSkills, skilllibrary.ErrTooManyFollowedSkills)
	}
	return nil
}

func syncCandidate(ctx context.Context, lib *skilllibrary.Library, follow *skilllibrary.Follow, candidate skilllibrary.Importable, commit string, opts Options, report *Report) error {
	if candidate.IsLink() {
		return refuse(report, candidate.Name, ErrLinkedSkill)
	}
	return WithContent(candidate.Dir, func(content fs.FS) error {
		inspection, err := skilllibrary.Inspect(candidate.Name, content)
		if err != nil {
			return refuse(report, candidate.Name, err)
		}
		warn(report, candidate.Name, inspection.Findings)
		return syncInspected(ctx, lib, follow, upstream{name: candidate.Name, content: content, digest: inspection.Digest, commit: commit}, opts, report)
	})
}

type upstream struct {
	name    string
	content fs.FS
	digest  string
	commit  string
}

func syncInspected(ctx context.Context, lib *skilllibrary.Library, follow *skilllibrary.Follow, remote upstream, opts Options, report *Report) error {
	skill, err := lib.Get(remote.name)
	switch {
	case errors.Is(err, skilllibrary.ErrUnknownSkill):
		return syncNew(ctx, lib, follow, remote, opts, report)
	case err != nil:
		return refuse(report, remote.name, err)
	case skill.Source() != skilllibrary.SourceRepo:
		return collide(follow, remote.name, report)
	case follow.Follows(remote.name):
		return syncKnown(ctx, lib, follow, skill, remote, opts, report)
	}
	held, err := heldElsewhere(lib, follow, remote.name)
	if err != nil {
		return err
	}
	if held {
		return collide(follow, remote.name, report)
	}
	return adopt(ctx, lib, follow, skill, remote, opts, report)
}

func collide(follow *skilllibrary.Follow, name string, report *Report) error {
	follow.Forget(name)
	report.Collisions = append(report.Collisions, name)
	return nil
}

func heldElsewhere(lib *skilllibrary.Library, follow *skilllibrary.Follow, name string) (bool, error) {
	follows, err := lib.Follows()
	if err != nil {
		return false, err
	}
	for index := range follows {
		if follows[index].ID != follow.ID && follows[index].Follows(name) {
			return true, nil
		}
	}
	return false, nil
}

func syncNew(ctx context.Context, lib *skilllibrary.Library, follow *skilllibrary.Follow, remote upstream, opts Options, report *Report) error {
	if !opts.Create || opts.DryRun {
		report.Announced = append(report.Announced, remote.name)
		return nil
	}
	spec := skilllibrary.Spec{Name: remote.name, Owner: follow.Owner, Source: skilllibrary.SourceRepo}
	if _, _, err := lib.Create(ctx, spec, opts.Author, remote.content, "", opts.CreatePermit); err != nil {
		return refuse(report, remote.name, err)
	}
	report.Created = append(report.Created, remote.name)
	return remember(ctx, lib, follow, remote.name, remote.digest, opts)
}

func adopt(ctx context.Context, lib *skilllibrary.Library, follow *skilllibrary.Follow, skill skilllibrary.Skill, remote upstream, opts Options, report *Report) error {
	if opts.DryRun {
		report.Adopted = append(report.Adopted, remote.name)
		return nil
	}
	if err := remember(ctx, lib, follow, remote.name, skill.Current().Digest, opts); err != nil {
		return err
	}
	report.Adopted = append(report.Adopted, remote.name)
	return syncKnown(ctx, lib, follow, skill, remote, opts, report)
}

func syncKnown(ctx context.Context, lib *skilllibrary.Library, follow *skilllibrary.Follow, skill skilllibrary.Skill, remote upstream, opts Options, report *Report) error {
	remembered, _ := follow.Digested(remote.name)
	if skill.Current().Digest == remote.digest {
		if err := withdrawProposals(ctx, lib, remote.name, opts); err != nil {
			return refuse(report, remote.name, err)
		}
	}
	if remembered == remote.digest || skill.Current().Digest == remote.digest {
		report.Unchanged = append(report.Unchanged, remote.name)
		return remember(ctx, lib, follow, remote.name, remote.digest, opts)
	}
	_, _, err := lib.ProposeFromRepo(ctx, remote.name, opts.Author, follow.ID, remote.commit, remote.content, "", opts.Permit)
	switch {
	case errors.Is(err, skilllibrary.ErrSameContent):
		report.Unchanged = append(report.Unchanged, remote.name)
	case err != nil:
		return refuse(report, remote.name, err)
	default:
		report.Proposed = append(report.Proposed, remote.name)
	}
	return remember(ctx, lib, follow, remote.name, remote.digest, opts)
}

func withdrawProposals(ctx context.Context, lib *skilllibrary.Library, name string, opts Options) error {
	if opts.DryRun {
		return nil
	}
	return lib.WithdrawRepoProposals(ctx, name, opts.Permit)
}

func remember(ctx context.Context, lib *skilllibrary.Library, follow *skilllibrary.Follow, name, digest string, opts Options) error {
	if err := follow.Remember(name, digest); err != nil {
		return err
	}
	if opts.DryRun {
		return nil
	}
	return lib.SaveFollow(ctx, *follow)
}

func warn(report *Report, name string, findings []skills.Finding) {
	var secrets []skills.Finding
	for index := range findings {
		if findings[index].Kind == skills.PossibleSecret {
			secrets = append(secrets, findings[index])
		}
	}
	if len(secrets) > 0 {
		report.Warnings = append(report.Warnings, Warning{Name: name, Findings: secrets})
	}
}

func refuse(report *Report, name string, cause error) error {
	report.Refused = append(report.Refused, Refusal{Name: name, Err: cause})
	return nil
}
