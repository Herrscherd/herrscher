// Package envfile reads and edits the env file of the daemon: one KEY=value a line, comments and blank lines kept as they are.
package envfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

// LineMax is the longest line, in bytes, the daemon reads from its env file.
const LineMax = 1 << 20

const (
	fileMode      = 0o600
	quotedMinimum = 2
	quotable      = " \t#\"'$`\\"
	lineFraming   = 3
)

var (
	// ErrKey reports a name that cannot be an environment variable.
	ErrKey = localized.NewSentinel(clitext.HostFaultEnvKey, "not a variable name: letters, digits and _, not starting with a digit")
	// ErrValue reports a value that does not hold on one line.
	ErrValue = localized.NewSentinel(clitext.HostFaultEnvValue, "a value holds no line break and no NUL byte")
	// ErrValueTooLong reports a value whose line the daemon would refuse to read back.
	ErrValueTooLong = localized.NewSentinel(clitext.HostFaultEnvValueTooLong, "a value this long does not fit one line of the env file")
	// ErrQuote reports a value no quoting can carry.
	ErrQuote = localized.NewSentinel(clitext.HostFaultEnvQuote, "a value holding a single quote cannot also hold a double quote, a dollar, a backquote or a backslash")

	keyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// Entry is one variable an env file sets.
type Entry struct {
	Key   string
	Value string
}

type line struct {
	Entry

	raw string
}

// Document is an env file read whole, to be edited and written back. The first line of a key is the one the daemon applies.
type Document struct {
	lines []line
}

// Read reads the env file at path. A file that does not exist reads as an empty one.
func Read(path string) (Document, error) {
	buf, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return Document{}, nil
	}
	if err != nil {
		return Document{}, err
	}
	text := strings.TrimRight(string(buf), "\n")
	if text == "" {
		return Document{}, nil
	}
	var doc Document
	for _, raw := range strings.Split(text, "\n") {
		entry, _ := ParseLine(raw)
		doc.lines = append(doc.lines, line{raw: raw, Entry: entry})
	}
	return doc, nil
}

// ParseLine reads one line of an env file, and reports whether it sets a variable.
func ParseLine(raw string) (Entry, bool) {
	text := strings.TrimSpace(raw)
	if text == "" || strings.HasPrefix(text, "#") {
		return Entry{}, false
	}
	if rest, exported := strings.CutPrefix(text, "export"); exported && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
		text = strings.TrimSpace(rest)
	}
	key, value, found := strings.Cut(text, "=")
	key = strings.TrimSpace(key)
	if !found || key == "" {
		return Entry{}, false
	}
	return Entry{Key: key, Value: unquoted(strings.TrimSpace(value))}, true
}

// Entries returns the variables the file sets, line after line.
func (d *Document) Entries() []Entry {
	var entries []Entry
	for _, held := range d.lines {
		if held.Key != "" {
			entries = append(entries, held.Entry)
		}
	}
	return entries
}

// Value returns the value the daemon reads for key, or an empty string when the file does not set it.
func (d *Document) Value(key string) string {
	found := d.index(key)
	if found < 0 {
		return ""
	}
	return d.lines[found].Value
}

// Set gives key the value value on a single line, where the file already set it or at the end. It refuses what the daemon could not read back.
func (d *Document) Set(key, value string) error {
	written, err := newLine(key, value)
	if err != nil {
		return err
	}
	found := d.index(key)
	if found < 0 {
		d.lines = append(d.lines, written)
		return nil
	}
	d.lines[found] = written
	d.lines = slices.Concat(d.lines[:found+1], slices.DeleteFunc(slices.Clone(d.lines[found+1:]), func(later line) bool { return later.Key == key }))
	return nil
}

// Unset removes every line of key, and reports whether there was one.
func (d *Document) Unset(key string) bool {
	before := len(d.lines)
	d.lines = slices.DeleteFunc(d.lines, func(held line) bool { return held.Key == key })
	return len(d.lines) != before
}

// Write replaces the env file at path with the document, readable by its owner alone.
func (d *Document) Write(path string) error {
	var out strings.Builder
	for _, held := range d.lines {
		out.WriteString(held.raw)
		out.WriteByte('\n')
	}
	return atomicfile.Write(path, []byte(out.String()), fileMode)
}

// CheckKey refuses a name that cannot be an environment variable.
func CheckKey(key string) error {
	if !keyPattern.MatchString(key) {
		return ErrKey
	}
	return nil
}

// CheckValue refuses a value no environment variable can hold on one line.
func CheckValue(value string) error {
	if strings.ContainsAny(value, "\r\n\x00") {
		return ErrValue
	}
	return nil
}

func (d *Document) index(key string) int {
	return slices.IndexFunc(d.lines, func(held line) bool { return held.Key == key })
}

func newLine(key, value string) (line, error) {
	if err := CheckKey(key); err != nil {
		return line{}, err
	}
	if err := CheckValue(value); err != nil {
		return line{}, err
	}
	if len(key)+len(value)+lineFraming >= LineMax {
		return line{}, ErrValueTooLong
	}
	written, err := quoted(value)
	if err != nil {
		return line{}, err
	}
	return line{raw: key + "=" + written, Entry: Entry{Key: key, Value: value}}, nil
}

func quoted(value string) (string, error) {
	if !strings.ContainsAny(value, quotable) {
		return value, nil
	}
	if !strings.Contains(value, "'") {
		return "'" + value + "'", nil
	}
	if strings.ContainsAny(value, "\"$`\\") {
		return "", ErrQuote
	}
	return `"` + value + `"`, nil
}

func unquoted(raw string) string {
	if len(raw) >= quotedMinimum {
		if first := raw[0]; (first == '"' || first == '\'') && raw[len(raw)-1] == first {
			return raw[1 : len(raw)-1]
		}
	}
	return raw
}
