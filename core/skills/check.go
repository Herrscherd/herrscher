package skills

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/redact"
)

// ErrRefused reports that a skill check holds at least one blocking finding.
var ErrRefused = errors.New("skill refused on write")

// Kind is the closed genre of a finding a skill check reports.
type Kind uint8

// The genres of finding a skill check reports; PossibleSecret and Link are advisory, the others refuse the write.
const (
	FrontmatterAbsent Kind = iota + 1
	FrontmatterUnclosed
	NameMissing
	NameInvalid
	NameMismatch
	DescriptionMissing
	DescriptionEmpty
	Secret
	PossibleSecret
	SkillBinary
	SpecialFile
	Unreadable
	Bounded
	Link
)

// Blocks reports whether a finding of this genre refuses the write.
func (k Kind) Blocks() bool {
	return k != PossibleSecret && k != Link
}

// String returns the stable identifier of the genre.
func (k Kind) String() string {
	switch k {
	case FrontmatterAbsent:
		return "frontmatter-absent"
	case FrontmatterUnclosed:
		return "frontmatter-unclosed"
	case NameMissing:
		return "name-missing"
	case NameInvalid:
		return "name-invalid"
	case NameMismatch:
		return "name-mismatch"
	case DescriptionMissing:
		return "description-missing"
	case DescriptionEmpty:
		return "description-empty"
	case Secret:
		return "secret"
	case PossibleSecret:
		return "possible-secret"
	case SkillBinary:
		return "skill-binary"
	case SpecialFile:
		return "special-file"
	case Unreadable:
		return "unreadable"
	case Bounded:
		return "bounded"
	case Link:
		return "link"
	}
	return fmt.Sprintf("kind(%d)", uint8(k))
}

// Finding is one thing a skill check found, located by file and line; Host is set only for a link.
type Finding struct {
	Kind Kind
	File string
	Line int
	Host string
}

// Report is the outcome of checking one skill.
type Report struct {
	findings []Finding
}

// Findings returns every finding of the report, blocking and advisory alike.
func (r Report) Findings() []Finding {
	return slices.Clone(r.findings)
}

// Blocks reports whether the report refuses the write.
func (r Report) Blocks() bool {
	return slices.ContainsFunc(r.findings, func(finding Finding) bool { return finding.Kind.Blocks() })
}

// Err returns nil when the report does not block, otherwise an error wrapping ErrRefused that lists each blocking finding by genre, file and line.
func (r Report) Err() error {
	if !r.Blocks() {
		return nil
	}
	var parts []string
	for _, finding := range r.findings {
		if finding.Kind.Blocks() {
			parts = append(parts, fmt.Sprintf("%s %s:%d", finding.Kind, finding.File, finding.Line))
		}
	}
	return fmt.Errorf("%w: %s", ErrRefused, strings.Join(parts, ", "))
}

const (
	skillFile              = "SKILL.md"
	maxNameLen             = 64
	maxCheckedFiles        = 256
	maxCheckedFileBytes    = 1 << 20
	maxCheckedTotalBytes   = 4 << 20
	binarySniffBytes       = 8000
	minSecretLen           = 16
	secretPunctuation      = "_-+/=~"
	substitutionTrimCutset = "\"'`,;.)"
)

var (
	nameShape         = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	linkShape         = regexp.MustCompile(`(?i)https?://(?:[^\s/@<>"'\x60)\]]*@)?([^\s/:<>"'\x60)\]?#@]+)`)
	substitutionShape = regexp.MustCompile(`^(?:\$[A-Z_][A-Z0-9_]*|\$\{[A-Z_][A-Z0-9_]*\}|<[^<>]*>)$`)
)

// Check reads the skill held at the root of fsys and reports what would stop it from being written, or what a reader should look at.
func Check(fsys fs.FS, expectedName string) Report {
	scan := checker{fsys: fsys, expectedName: expectedName}
	scan.walk()
	return Report{findings: scan.findings}
}

type checker struct {
	fsys         fs.FS
	expectedName string
	findings     []Finding
	files        int
	totalBytes   int
	sawSkill     bool
}

func (c *checker) add(kind Kind, file string, line int) {
	c.findings = append(c.findings, Finding{Kind: kind, File: file, Line: line})
}

func (c *checker) report(finding Finding) {
	c.findings = append(c.findings, finding)
}

func (c *checker) walk() {
	err := fs.WalkDir(c.fsys, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if name == skillFile {
			c.sawSkill = true
		}
		c.files++
		if c.files > maxCheckedFiles {
			c.add(Bounded, name, 1)
			return fs.SkipAll
		}
		if !entry.Type().IsRegular() {
			c.add(SpecialFile, name, 1)
			return nil
		}
		c.checkFile(name)
		return nil
	})
	if err != nil {
		c.add(Unreadable, ".", 1)
	}
	if !c.sawSkill {
		c.add(FrontmatterAbsent, skillFile, 1)
	}
}

func (c *checker) checkFile(name string) {
	content, err := readBounded(c.fsys, name)
	if err != nil {
		c.add(Unreadable, name, 1)
		return
	}
	if len(content) > maxCheckedFileBytes {
		c.add(Bounded, name, 1)
		return
	}
	c.totalBytes += len(content)
	if c.totalBytes > maxCheckedTotalBytes {
		c.add(Bounded, name, 1)
		return
	}
	if name == skillFile {
		c.checkSkill(content)
		return
	}
	c.checkLines(name, content, isBinary(content))
}

func (c *checker) checkSkill(content []byte) {
	if containsNUL(content) {
		c.add(SkillBinary, skillFile, 1)
		c.checkLines(skillFile, content, true)
		return
	}
	c.checkFrontmatter(content)
	c.checkLines(skillFile, content, false)
}

func readBounded(fsys fs.FS, name string) ([]byte, error) {
	file, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	content, readErr := io.ReadAll(io.LimitReader(file, maxCheckedFileBytes+1))
	return content, errors.Join(readErr, file.Close())
}

func containsNUL(content []byte) bool {
	return bytes.IndexByte(content, 0) >= 0
}

func isBinary(content []byte) bool {
	sniff := content
	if len(sniff) > binarySniffBytes {
		sniff = sniff[:binarySniffBytes]
	}
	return containsNUL(sniff)
}

func (c *checker) checkFrontmatter(content []byte) {
	front, state := parseFrontmatter(content)
	switch state {
	case frontmatterAbsent:
		c.add(FrontmatterAbsent, skillFile, 1)
	case frontmatterUnclosed:
		c.add(FrontmatterUnclosed, skillFile, 1)
	case frontmatterClosed:
		c.checkName(front)
		c.checkDescription(front)
	}
}

func (c *checker) checkName(front frontmatter) {
	switch {
	case front.name == "":
		c.add(NameMissing, skillFile, 1)
	case len(front.name) > maxNameLen || !nameShape.MatchString(front.name):
		c.add(NameInvalid, skillFile, front.nameLine)
	case front.name != c.expectedName:
		c.add(NameMismatch, skillFile, front.nameLine)
	}
}

func (c *checker) checkDescription(front frontmatter) {
	switch {
	case front.descriptionLine == 0:
		c.add(DescriptionMissing, skillFile, 1)
	case NormalizeDescription(front.description) == "":
		c.add(DescriptionEmpty, skillFile, front.descriptionLine)
	}
}

func (c *checker) checkLines(name string, content []byte, binary bool) {
	for idx, line := range bytes.Split(content, []byte{'\n'}) {
		number := idx + 1
		if kind, found := lineSecretKind(line, binary); found {
			c.add(kind, name, number)
		}
		if !binary {
			c.checkLinks(name, number, line)
		}
	}
}

func (c *checker) checkLinks(name string, number int, line []byte) {
	for _, match := range linkShape.FindAllSubmatch(line, -1) {
		c.report(Finding{Kind: Link, File: name, Line: number, Host: string(match[1])})
	}
}

func lineSecretKind(line []byte, binary bool) (Kind, bool) {
	var kind Kind
	found := false
	for _, credential := range redact.Credentials(line) {
		if binary && credential.Class != redact.ShapedToken {
			continue
		}
		credentialKind, ok := kindOfCredential(credential)
		if !ok {
			continue
		}
		if credentialKind == Secret {
			return Secret, true
		}
		kind, found = credentialKind, true
	}
	return kind, found
}

func kindOfCredential(credential redact.Credential) (Kind, bool) {
	value := strings.Trim(credential.Value, substitutionTrimCutset)
	if credential.Class == redact.URLUserinfo {
		_, value, _ = strings.Cut(value, ":")
		value = strings.Trim(value, substitutionTrimCutset)
	}
	fields := strings.Fields(value)
	switch {
	case len(fields) == 0 || isSubstitution(fields[0]):
		return 0, false
	case credential.Class != redact.KeyedValue:
		return Secret, true
	case slices.ContainsFunc(fields, looksLikeSecret):
		return Secret, true
	}
	return PossibleSecret, true
}

func isSubstitution(word string) bool {
	return strings.HasPrefix(word, "$(") || strings.HasPrefix(word, "{{") || substitutionShape.MatchString(word)
}

func looksLikeSecret(value string) bool {
	if len(value) < minSecretLen {
		return false
	}
	letters, digits := false, false
	for idx := range len(value) {
		char := value[idx]
		switch {
		case 'a' <= char && char <= 'z', 'A' <= char && char <= 'Z':
			letters = true
		case '0' <= char && char <= '9':
			digits = true
		case strings.IndexByte(secretPunctuation, char) >= 0:
		default:
			return false
		}
	}
	return letters && digits
}
