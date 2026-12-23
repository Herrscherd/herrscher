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

// The genres of finding a skill check reports; all but Link refuse the write.
const (
	FrontmatterAbsent Kind = iota + 1
	FrontmatterUnclosed
	NameMissing
	NameInvalid
	NameMismatch
	DescriptionMissing
	DescriptionEmpty
	Secret
	SpecialFile
	Unreadable
	Bounded
	Link
)

// Blocks reports whether a finding of this genre refuses the write.
func (k Kind) Blocks() bool {
	return k != Link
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
	substitutionTrimCutset = "\"'`,;.)"
)

var (
	nameShape = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	linkShape = regexp.MustCompile(`https?://(?:[^\s/@<>"'\x60)\]]*@)?([^\s/:<>"'\x60)\]?#@]+)`)
)

// Check reads the skill held at the root of fsys and reports what would stop it from being written: a frontmatter that is missing, unclosed or incomplete, a name that is not the expected one, an empty description, a credential in any text file, or a file the check cannot read or must not follow. Outbound links are reported without blocking.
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
	c.report(Finding{Kind: kind, File: file, Line: line})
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
	if isBinary(content) {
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
		c.checkFrontmatter(content)
	}
	c.checkLines(name, content)
}

func readBounded(fsys fs.FS, name string) ([]byte, error) {
	file, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	content, readErr := io.ReadAll(io.LimitReader(file, maxCheckedFileBytes+1))
	return content, errors.Join(readErr, file.Close())
}

func isBinary(content []byte) bool {
	sniff := content
	if len(sniff) > binarySniffBytes {
		sniff = sniff[:binarySniffBytes]
	}
	return bytes.IndexByte(sniff, 0) >= 0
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

func (c *checker) checkLines(name string, content []byte) {
	for idx, line := range bytes.Split(content, []byte{'\n'}) {
		number := idx + 1
		if slices.ContainsFunc(redact.Values(line), isCredential) {
			c.add(Secret, name, number)
		}
		for _, match := range linkShape.FindAllSubmatch(line, -1) {
			c.report(Finding{Kind: Link, File: name, Line: number, Host: string(match[1])})
		}
	}
}

func isCredential(value string) bool {
	trimmed := strings.Trim(value, substitutionTrimCutset)
	if strings.HasPrefix(trimmed, "$") || strings.HasPrefix(trimmed, "{{") {
		return false
	}
	return !strings.HasPrefix(trimmed, "<") || !strings.HasSuffix(trimmed, ">")
}
