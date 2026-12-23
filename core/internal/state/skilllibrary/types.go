package skilllibrary

import (
	"encoding/json"
	"strings"
)

// Author is the person who wrote a version; the zero value is refused wherever a version is written.
type Author struct {
	person string
}

// NewAuthor returns the author named person, or ErrNoAuthor when the name is blank.
func NewAuthor(person string) (Author, error) {
	if strings.TrimSpace(person) == "" {
		return Author{}, ErrNoAuthor
	}
	return Author{person: person}, nil
}

// Person returns the name of the author.
func (a Author) Person() string {
	return a.person
}

func (a Author) check() error {
	_, err := NewAuthor(a.person)
	return err
}

// MarshalText writes the author as the bare name of the person.
func (a Author) MarshalText() ([]byte, error) {
	if err := a.check(); err != nil {
		return nil, err
	}
	return []byte(a.person), nil
}

// UnmarshalText reads an author from a bare name, refusing a blank one.
func (a *Author) UnmarshalText(text []byte) error {
	parsed, err := NewAuthor(string(text))
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

// OwnerKind is the closed set of things a skill can belong to.
type OwnerKind uint8

// The owner kinds of a skill.
const (
	OwnerPerson OwnerKind = iota + 1
	OwnerProject
	OwnerOrg
)

func ownerKindWord(kind OwnerKind) (string, bool) {
	switch kind {
	case OwnerPerson:
		return "person", true
	case OwnerProject:
		return "project", true
	case OwnerOrg:
		return "org", true
	}
	return "", false
}

// ParseOwnerKind returns the owner kind spelled text, or ErrInvalidOwner.
func ParseOwnerKind(text string) (OwnerKind, error) {
	for kind := OwnerPerson; kind <= OwnerOrg; kind++ {
		if word, _ := ownerKindWord(kind); word == text {
			return kind, nil
		}
	}
	return 0, ErrInvalidOwner
}

// Visibility says who can see a skill.
type Visibility uint8

// The visibilities of a skill.
const (
	VisibilityPrivate Visibility = iota + 1
	VisibilityProject
	VisibilityOrg
)

// Owner names the person, project or organisation a skill belongs to.
type Owner struct {
	kind OwnerKind
	id   string
}

// NewOwner returns the owner of the given kind and id, or ErrInvalidOwner when either is missing.
func NewOwner(kind OwnerKind, value string) (Owner, error) {
	if _, ok := ownerKindWord(kind); !ok || strings.TrimSpace(value) == "" {
		return Owner{}, ErrInvalidOwner
	}
	return Owner{kind: kind, id: value}, nil
}

// Kind returns the kind of the owner.
func (o Owner) Kind() OwnerKind {
	return o.kind
}

// ID returns the identifier of the owner within its kind.
func (o Owner) ID() string {
	return o.id
}

// Visibility returns who can see a skill of this owner.
func (o Owner) Visibility() Visibility {
	switch o.kind {
	case OwnerProject:
		return VisibilityProject
	case OwnerOrg:
		return VisibilityOrg
	case OwnerPerson:
		return VisibilityPrivate
	}
	return VisibilityPrivate
}

type ownerJSON struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// MarshalJSON writes the owner as its kind word and its id.
func (o Owner) MarshalJSON() ([]byte, error) {
	word, ok := ownerKindWord(o.kind)
	if !ok {
		return nil, ErrInvalidOwner
	}
	return json.Marshal(ownerJSON{Kind: word, ID: o.id})
}

// UnmarshalJSON reads an owner written by MarshalJSON, refusing an unknown kind or a missing id.
func (o *Owner) UnmarshalJSON(data []byte) error {
	var raw ownerJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	kind, err := ParseOwnerKind(raw.Kind)
	if err != nil {
		return err
	}
	owner, err := NewOwner(kind, raw.ID)
	if err != nil {
		return err
	}
	*o = owner
	return nil
}

// Source is the closed set of ways a skill entered the library.
type Source uint8

// The sources of a skill.
const (
	SourceCreated Source = iota + 1
	SourceImported
	SourceRepo
	SourcePlugin
	SourceLearned
)

func sourceWord(source Source) (string, bool) {
	switch source {
	case SourceCreated:
		return "created", true
	case SourceImported:
		return "imported", true
	case SourceRepo:
		return "repo", true
	case SourcePlugin:
		return "plugin", true
	case SourceLearned:
		return "learned", true
	}
	return "", false
}

// ParseSource returns the source spelled text, or ErrInvalidSource.
func ParseSource(text string) (Source, error) {
	for source := SourceCreated; source <= SourceLearned; source++ {
		if word, _ := sourceWord(source); word == text {
			return source, nil
		}
	}
	return 0, ErrInvalidSource
}

func (s Source) valid() bool {
	_, ok := sourceWord(s)
	return ok
}

// MarshalText writes the source as its word.
func (s Source) MarshalText() ([]byte, error) {
	word, ok := sourceWord(s)
	if !ok {
		return nil, ErrInvalidSource
	}
	return []byte(word), nil
}

// UnmarshalText reads a source from its word, refusing an unknown one.
func (s *Source) UnmarshalText(text []byte) error {
	parsed, err := ParseSource(string(text))
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}
