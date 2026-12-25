package skillrepo

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

// Options are the choices the operator made for one synchronisation: who acts, whether new upstream skills are created, and the permits of the writes.
type Options struct {
	Author       skilllibrary.Author
	Create       bool
	CreatePermit skilllibrary.Permit
	Permit       skilllibrary.Permit
}

// Refusal names an upstream skill that was not taken, without the reason text of git or of the library.
type Refusal struct {
	Name string
	Err  error
}

// Report says what one synchronisation did, skill by skill.
type Report struct {
	Commit     string
	Created    []string
	Announced  []string
	Proposed   []string
	Unchanged  []string
	Collisions []string
	Refused    []Refusal
	Missing    []string
}

// Sync compares the skills found in checkout, at commit, with the library and with what the follow handled before. It creates new upstream skills only when Options.Create is set, proposes changed content as one replaceable proposal per skill, and never removes or changes a current version. It returns the follow updated with the digests it handled.
func Sync(ctx context.Context, lib *skilllibrary.Library, follow skilllibrary.Follow, checkout, commit string, opts Options) (skilllibrary.Follow, Report, error) {
	report := Report{Commit: commit}
	candidates, err := Discover(checkout)
	if err != nil {
		return follow, report, err
	}
	seen := map[string]bool{}
	for _, candidate := range candidates {
		seen[candidate.Name] = true
		if candidate.Refused != nil {
			report.Refused = append(report.Refused, Refusal{Name: candidate.Name, Err: candidate.Refused})
			continue
		}
		if err := syncOne(ctx, lib, &follow, candidate, commit, opts, &report); err != nil {
			return follow, report, err
		}
	}
	for _, handled := range follow.Skills {
		if !seen[handled.Name] {
			report.Missing = append(report.Missing, handled.Name)
		}
	}
	follow.Commit = commit
	return follow, report, nil
}

func syncOne(ctx context.Context, lib *skilllibrary.Library, follow *skilllibrary.Follow, candidate Candidate, commit string, opts Options, report *Report) error {
	content := os.DirFS(candidate.Dir)
	inspection, err := skilllibrary.Inspect(candidate.Name, content)
	if err != nil {
		report.Refused = append(report.Refused, Refusal{Name: candidate.Name, Err: err})
		return nil
	}
	skill, err := lib.Get(candidate.Name)
	switch {
	case errors.Is(err, skilllibrary.ErrUnknownSkill):
		return syncNew(ctx, lib, follow, candidate, content, inspection.Digest, opts, report)
	case err != nil:
		report.Refused = append(report.Refused, Refusal{Name: candidate.Name, Err: err})
		return nil
	case !follow.Follows(candidate.Name):
		report.Collisions = append(report.Collisions, candidate.Name)
		return nil
	}
	return syncKnown(ctx, lib, follow, candidate, skill, content, inspection.Digest, commit, opts, report)
}

func syncNew(ctx context.Context, lib *skilllibrary.Library, follow *skilllibrary.Follow, candidate Candidate, content fs.FS, digest string, opts Options, report *Report) error {
	if !opts.Create {
		report.Announced = append(report.Announced, candidate.Name)
		return nil
	}
	spec := skilllibrary.Spec{Name: candidate.Name, Owner: follow.Owner, Source: skilllibrary.SourceRepo}
	_, _, err := lib.Create(ctx, spec, opts.Author, content, "", opts.CreatePermit)
	if err != nil {
		report.Refused = append(report.Refused, Refusal{Name: candidate.Name, Err: err})
		return nil
	}
	report.Created = append(report.Created, candidate.Name)
	return follow.Remember(candidate.Name, digest)
}

func syncKnown(ctx context.Context, lib *skilllibrary.Library, follow *skilllibrary.Follow, candidate Candidate, skill skilllibrary.Skill, content fs.FS, digest, commit string, opts Options, report *Report) error {
	remembered, _ := follow.Digested(candidate.Name)
	if remembered == digest || skill.Current().Digest == digest {
		report.Unchanged = append(report.Unchanged, candidate.Name)
		return follow.Remember(candidate.Name, digest)
	}
	_, _, err := lib.ProposeFromRepo(ctx, candidate.Name, opts.Author, follow.ID, commit, content, "", opts.Permit)
	switch {
	case errors.Is(err, skilllibrary.ErrSameContent):
		report.Unchanged = append(report.Unchanged, candidate.Name)
	case err != nil:
		report.Refused = append(report.Refused, Refusal{Name: candidate.Name, Err: err})
		return nil
	default:
		report.Proposed = append(report.Proposed, candidate.Name)
	}
	return follow.Remember(candidate.Name, digest)
}
