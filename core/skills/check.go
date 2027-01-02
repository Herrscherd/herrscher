package skills

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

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
	opaque   bool
}

// Findings returns every finding of the report, blocking and advisory alike.
func (r Report) Findings() []Finding {
	return slices.Clone(r.findings)
}

// Complete reports whether every file was read in full as text, so that the secret and link checks saw all of it.
func (r Report) Complete() bool {
	return !r.opaque && !slices.ContainsFunc(r.findings, partialRead)
}

func partialRead(finding Finding) bool {
	return finding.Kind == Unreadable || finding.Kind == Bounded || finding.Kind == SpecialFile || finding.Kind == SkillBinary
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
	utf16UnitBytes         = 2
	minSecretLen           = 16
	minSecretAlternations  = 3
	secretPunctuation      = "_-+/=~"
	substitutionTrimCutset = "\"'`,;.)"
	wordShape              = `(?:[0-9]{0,4}[A-Za-z]+[0-9]{0,4}|[0-9]{1,4})`
)

var (
	nameShape         = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	linkShape         = regexp.MustCompile(`(?i)https?://(?:[^\s/@<>"'\x60)\]]*@)?([^\s/:<>"'\x60)\]?#@]+)`)
	substitutionShape = regexp.MustCompile(`^(?:\$[A-Z_][A-Z0-9_]*|\$\{[A-Za-z_][A-Za-z0-9_]*\}|<[^<>]*>)$`)
	templateShape     = regexp.MustCompile("\\{\\{[^{}\"'`]*(?:\\}\\})?")
	wordsShape        = regexp.MustCompile(`^[-_/+=~]*` + wordShape + `(?:[-_/+=~]+` + wordShape + `)*[-_/+=~]*$`)
)

// Check reads the skill held at the root of fsys and reports what would stop it from being written, or what a reader should look at.
func Check(fsys fs.FS, expectedName string) Report {
	scan := checker{fsys: fsys, expectedName: expectedName}
	scan.walk()
	return Report{findings: scan.findings, opaque: scan.opaque}
}

type checker struct {
	fsys         fs.FS
	expectedName string
	findings     []Finding
	files        int
	totalBytes   int
	sawSkill     bool
	opaque       bool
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
		if c.files > MaxSkillFiles {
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
	if len(content) > MaxSkillFileBytes {
		c.add(Bounded, name, 1)
		return
	}
	c.totalBytes += len(content)
	if c.totalBytes > MaxSkillBytes {
		c.add(Bounded, name, 1)
		return
	}
	if name == skillFile {
		c.checkSkill(content)
		return
	}
	c.checkText(name, content)
}

func (c *checker) checkSkill(content []byte) {
	if containsNUL(content) {
		c.add(SkillBinary, skillFile, 1)
	} else {
		c.checkFrontmatter(content)
	}
	c.checkText(skillFile, content)
}

func readBounded(fsys fs.FS, name string) ([]byte, error) {
	file, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	content, readErr := io.ReadAll(io.LimitReader(file, MaxSkillFileBytes+1))
	return content, errors.Join(readErr, file.Close())
}

func containsNUL(content []byte) bool {
	return bytes.IndexByte(content, 0) >= 0
}

func readableText(content []byte) ([]byte, bool) {
	if !containsNUL(content) {
		return content, false
	}
	if order := utf16Order(content); order != nil {
		return decodeUTF16(content, order), false
	}
	text := bytes.ReplaceAll(content, []byte{0}, nil)
	if bytes.ContainsFunc(text, isBinaryControl) {
		return text, true
	}
	return text, false
}

func utf16Order(content []byte) binary.ByteOrder {
	switch {
	case bytes.HasPrefix(content, []byte{0xff, 0xfe}):
		return binary.LittleEndian
	case bytes.HasPrefix(content, []byte{0xfe, 0xff}):
		return binary.BigEndian
	}
	return guessedUTF16Order(content)
}

func guessedUTF16Order(content []byte) binary.ByteOrder {
	var zeros [utf16UnitBytes]int
	for idx, char := range content {
		if char == 0 {
			zeros[idx%utf16UnitBytes]++
		}
	}
	mostUnits := len(content) / utf16UnitBytes / utf16UnitBytes
	switch {
	case zeros[0] == 0 && zeros[1] > mostUnits:
		return binary.LittleEndian
	case zeros[1] == 0 && zeros[0] > mostUnits:
		return binary.BigEndian
	}
	return nil
}

func decodeUTF16(content []byte, order binary.ByteOrder) []byte {
	units := make([]uint16, len(content)/utf16UnitBytes)
	for idx := range units {
		units[idx] = order.Uint16(content[idx*utf16UnitBytes:])
	}
	return []byte(string(utf16.Decode(units)))
}

func isBinaryControl(char rune) bool {
	return char < ' ' && !strings.ContainsRune("\t\n\v\f\r\x1b", char)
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

func (c *checker) checkText(name string, content []byte) {
	reported := make(map[int]bool)
	text, opaque := readableText(content)
	c.opaque = c.opaque || opaque
	c.checkLines(name, text, opaque, reported)
	if containsNUL(content) {
		c.checkLines(name, content, true, reported)
	}
}

func (c *checker) checkLines(name string, content []byte, opaque bool, reported map[int]bool) {
	for idx, line := range bytes.Split(content, []byte{'\n'}) {
		number := idx + 1
		if kind, found := lineSecretKind(line, opaque); found && !reported[number] {
			reported[number] = true
			c.add(kind, name, number)
		}
		if !opaque {
			c.checkLinks(name, number, line)
		}
	}
}

func (c *checker) checkLinks(name string, number int, line []byte) {
	for _, match := range linkShape.FindAllSubmatch(line, -1) {
		c.report(Finding{Kind: Link, File: name, Line: number, Host: string(match[1])})
	}
}

func lineSecretKind(line []byte, opaque bool) (Kind, bool) {
	var kind Kind
	found := false
	for _, credential := range redact.Credentials(line) {
		credentialKind, ok := kindOfCredential(credential)
		if ok && opaque && credential.Class != redact.ShapedToken {
			ok, credentialKind = credentialKind == Secret, PossibleSecret
		}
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
	case len(fields) == 0 || substitutionShape.MatchString(fields[0]):
		return 0, false
	case opensSubstitution(value):
		return PossibleSecret, slices.ContainsFunc(literalsAround(value), looksLikeSecret)
	case credential.Class == redact.ShapedToken, credential.Class == redact.URLUserinfo, slices.ContainsFunc(fields, looksLikeSecret):
		return Secret, true
	}
	return PossibleSecret, credential.Class == redact.KeyedValue
}

func opensSubstitution(value string) bool {
	return strings.HasPrefix(value, "$(") || strings.HasPrefix(value, "{{")
}

func literalsAround(value string) []string {
	return strings.FieldsFunc(templateShape.ReplaceAllString(value, " "), func(char rune) bool {
		return unicode.IsSpace(char) || strings.ContainsRune("\"'`(){};|<>", char)
	})
}

func looksLikeSecret(value string) bool {
	if len(value) < minSecretLen || wordsShape.MatchString(value) {
		return false
	}
	alternations, inDigits, started := 0, false, false
	for idx := range len(value) {
		char := value[idx]
		digit := '0' <= char && char <= '9'
		letter := 'a' <= char && char <= 'z' || 'A' <= char && char <= 'Z'
		switch {
		case !digit && !letter && strings.IndexByte(secretPunctuation, char) < 0:
			return false
		case !digit && !letter:
			continue
		case started && digit != inDigits:
			alternations++
		}
		inDigits, started = digit, true
	}
	return alternations >= minSecretAlternations
}
