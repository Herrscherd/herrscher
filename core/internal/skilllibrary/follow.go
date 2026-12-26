package skilllibrary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const followsFile = "follows.json"

// MaxFollows and MaxFollowedSkills bound the followed repositories, and the skills one of them may hold.
const (
	MaxFollows        = 16
	MaxFollowedSkills = 200
)

// The errors of the followed repositories name the limit or the record that refused, never the content of a repository.
var (
	ErrUnknownFollow         = errors.New("no such followed repository")
	ErrDuplicateFollow       = errors.New("this repository is already followed at this reference and path")
	ErrTooManyFollows        = errors.New("too many followed repositories")
	ErrTooManyFollowedSkills = errors.New("too many skills followed in one repository")
	ErrOriginMissing         = errors.New("the origin of the followed repository is missing")
	errFollowsShape          = errors.New("follows.json does not describe the followed repositories")
)

// FollowedSkill is a skill a followed repository created or proposed, with the digest of the upstream content it last handled, so that the same content is never proposed twice.
type FollowedSkill struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

// Follow is a git repository of skills that the library follows: its origin, an optional branch or tag and sub-folder, the owner of the skills it creates, the person who set it up, and what was last seen.
type Follow struct {
	ID      int             `json:"id"`
	Origin  string          `json:"origin"`
	Ref     string          `json:"ref,omitempty"`
	Path    string          `json:"path,omitempty"`
	Owner   Owner           `json:"owner"`
	By      Author          `json:"by"`
	Commit  string          `json:"commit,omitempty"`
	Error   string          `json:"error,omitempty"`
	Checked time.Time       `json:"checked,omitzero"`
	Skills  []FollowedSkill `json:"skills,omitempty"`
}

// Digested returns the digest the follow last handled for the skill called name, and whether it handled one.
func (f *Follow) Digested(name string) (string, bool) {
	for _, skill := range f.Skills {
		if skill.Name == name {
			return skill.Digest, true
		}
	}
	return "", false
}

// Follows reports whether the skill called name was created or proposed by this follow.
func (f *Follow) Follows(name string) bool {
	_, ok := f.Digested(name)
	return ok
}

// Forget drops the skill called name from the skills this follow handled, so that a later check treats it as a stranger.
func (f *Follow) Forget(name string) {
	f.Skills = slices.DeleteFunc(f.Skills, func(skill FollowedSkill) bool { return skill.Name == name })
}

// Remember records that the follow handled digest for the skill called name, and refuses a follow that would hold too many skills.
func (f *Follow) Remember(name, digest string) error {
	for index := range f.Skills {
		if f.Skills[index].Name == name {
			f.Skills[index].Digest = digest
			return nil
		}
	}
	if len(f.Skills) >= MaxFollowedSkills {
		return fmt.Errorf("%d skills at most: %w", MaxFollowedSkills, ErrTooManyFollowedSkills)
	}
	f.Skills = append(f.Skills, FollowedSkill{Name: name, Digest: digest})
	return nil
}

type followsRecord struct {
	Next    int      `json:"next"`
	Follows []Follow `json:"follows"`
}

func readFollowsIn(root *os.Root) (followsRecord, error) {
	payload, err := root.ReadFile(followsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return followsRecord{Next: 1}, nil
	}
	if err != nil {
		return followsRecord{}, err
	}
	var rec followsRecord
	if err := json.Unmarshal(payload, &rec); err != nil {
		return followsRecord{}, fmt.Errorf("%w: %w", errFollowsShape, err)
	}
	if rec.Next < 1 || len(rec.Follows) > MaxFollows {
		return followsRecord{}, errFollowsShape
	}
	return rec, nil
}

func writeFollowsIn(root *os.Root, rec followsRecord) error {
	payload, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteIn(root, followsFile, append(payload, '\n'), fileMode)
}

func (l *Library) mutateFollows(ctx context.Context, change func(rec *followsRecord) error) error {
	return l.mutate(ctx, func(root *os.Root) error {
		rec, err := readFollowsIn(root)
		if err != nil {
			return err
		}
		if err := change(&rec); err != nil {
			return err
		}
		return writeFollowsIn(root, rec)
	})
}

// Follows returns the followed repositories sorted by id, or none when the library follows none.
func (l *Library) Follows() ([]Follow, error) {
	var rec followsRecord
	err := withRoot(l.dir, func(root *os.Root) error {
		var readErr error
		rec, readErr = readFollowsIn(root)
		return readErr
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return rec.Follows, err
}

// Follow returns the followed repository id, or an error wrapping ErrUnknownFollow.
func (l *Library) Follow(followID int) (Follow, error) {
	follows, err := l.Follows()
	if err != nil {
		return Follow{}, err
	}
	for index := range follows {
		if follows[index].ID == followID {
			return follows[index], nil
		}
	}
	return Follow{}, fmt.Errorf("%d: %w", followID, ErrUnknownFollow)
}

// AddFollow records a new followed repository, numbering it, and refuses one that duplicates a recorded origin, reference and path or that would exceed MaxFollows.
func (l *Library) AddFollow(ctx context.Context, follow Follow) (Follow, error) {
	if err := checkFollow(follow); err != nil {
		return Follow{}, err
	}
	err := l.mutateFollows(ctx, func(rec *followsRecord) error {
		if len(rec.Follows) >= MaxFollows {
			return fmt.Errorf("%d followed repositories at most: %w", MaxFollows, ErrTooManyFollows)
		}
		for index := range rec.Follows {
			if rec.Follows[index].Origin == follow.Origin && rec.Follows[index].Ref == follow.Ref && rec.Follows[index].Path == follow.Path {
				return ErrDuplicateFollow
			}
		}
		follow.ID = rec.Next
		rec.Next++
		rec.Follows = append(rec.Follows, follow)
		return nil
	})
	return follow, err
}

func checkFollow(follow Follow) error {
	if follow.Origin == "" {
		return ErrOriginMissing
	}
	if _, err := NewOwner(follow.Owner.Kind(), follow.Owner.ID()); err != nil {
		return err
	}
	return follow.By.check()
}

// SaveFollow replaces the recorded followed repository that has the id of follow.
func (l *Library) SaveFollow(ctx context.Context, follow Follow) error {
	return l.mutateFollows(ctx, func(rec *followsRecord) error {
		for index := range rec.Follows {
			if rec.Follows[index].ID == follow.ID {
				rec.Follows[index] = follow
				return nil
			}
		}
		return fmt.Errorf("%d: %w", follow.ID, ErrUnknownFollow)
	})
}

// RemoveFollow forgets the followed repository id. Its skills, versions and proposals stay in the library.
func (l *Library) RemoveFollow(ctx context.Context, followID int) error {
	return l.mutateFollows(ctx, func(rec *followsRecord) error {
		for index := range rec.Follows {
			if rec.Follows[index].ID == followID {
				rec.Follows = append(rec.Follows[:index], rec.Follows[index+1:]...)
				return nil
			}
		}
		return fmt.Errorf("%d: %w", followID, ErrUnknownFollow)
	})
}
