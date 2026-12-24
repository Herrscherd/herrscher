package skilllibrary

import (
	"errors"
	"fmt"
)

// Sentinel errors of the skill library, matched with errors.Is.
var (
	ErrUnknownSkill   = errors.New("no such skill in the library")
	ErrSkillExists    = errors.New("the library already holds a skill with this name")
	ErrUnknownVersion = errors.New("no such version of this skill")
	ErrDenied         = errors.New("the caller may not change this skill")
	ErrReadOnly       = errors.New("a skill delivered by a plugin is read-only")
	ErrSameContent    = errors.New("the content equals the current version, so no version was made")
	ErrNoAuthor       = errors.New("a version needs the person who wrote it")
	ErrInvalidName    = errors.New("the skill name must be one visible directory name")
	ErrInvalidOwner   = errors.New("the owner must name a person, a project or an organisation")
	ErrInvalidSource  = errors.New("the source must be created, imported, repo, plugin or learned")
	ErrNoSkillFile    = errors.New("the content has no SKILL.md at its root")
	ErrSymlink        = errors.New("a symbolic link is not allowed in skill content")
	ErrNotRegular     = errors.New("only regular files are allowed in skill content")
	ErrMissingVersion = errors.New("a version recorded in skill.json is missing from the library")
	ErrDigestMismatch = errors.New("a stored version no longer matches the digest its record holds")
	errRecordShape    = errors.New("skill.json does not describe its directory")
)

// VersionMovedError reports that a skill is no longer at the version the writer expected.
type VersionMovedError struct {
	Skill    string
	Expected int
	Current  int
}

func (e *VersionMovedError) Error() string {
	return fmt.Sprintf("skill %s: the expected version is %d, but the current one is %d", e.Skill, e.Expected, e.Current)
}

// LimitError reports content that exceeds one of the bounds of the library.
type LimitError struct {
	Measure string
	Limit   int64
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("skill content exceeds %s of %d", e.Measure, e.Limit)
}

// CorruptError reports a skill whose record cannot be read; the record is never replaced.
type CorruptError struct {
	Skill string
	Err   error
}

func (e *CorruptError) Error() string {
	return fmt.Sprintf("skill %s: its record is unreadable: %v", e.Skill, e.Err)
}

// Unwrap returns the read, decoding or shape error behind the corruption.
func (e *CorruptError) Unwrap() error {
	return e.Err
}
