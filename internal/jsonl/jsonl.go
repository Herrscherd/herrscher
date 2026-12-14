// Package jsonl is the append-only JSON Lines journal that the stores share, rotating past a size into numbered generations.
package jsonl

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/Herrscherd/herrscher/internal/boundedlines"
)

// MaxRecordLine is the longest line, newline included, that the journal writes and reads back.
const MaxRecordLine = 2 << 20

var appendMu sync.Mutex

// Rotation says when a journal moves its file aside. A zero Bytes never rotates; otherwise a record that would take the file past Bytes starts a new file, and at least one generation is kept beside it.
type Rotation struct {
	Bytes       int64
	Generations int
}

// Journal is one journal file, opened for each append rather than held.
type Journal struct {
	path     string
	mode     os.FileMode
	rotation Rotation
}

// New configures the journal at path, whose files are created with mode and rotated as rotation says.
func New(path string, mode os.FileMode, rotation Rotation) Journal {
	return Journal{path: path, mode: mode, rotation: rotation}
}

// AppendLine writes line as one record of its own, ending it with a newline when it has none, and starts a new line first when the last record is torn. It returns the number of bytes written.
func (j Journal) AppendLine(line []byte) (int, error) {
	payload := terminated(line)
	appendMu.Lock()
	defer appendMu.Unlock()
	if err := j.rotateFor(len(payload)); err != nil {
		return 0, err
	}
	file, err := j.open()
	if err != nil {
		return 0, err
	}
	path := filepath.Clean(j.path)
	written, err := appendRecord(file, func() (*os.File, error) {
		return os.Open(path)
	}, payload)
	return written, errors.Join(err, file.Close())
}

// Writer is a journal file held open between appends, reopened after each rotation.
type Writer struct {
	journal Journal
	file    *os.File
}

// Hold opens the journal file for appending and keeps it open until the Writer is closed.
func (j Journal) Hold() (*Writer, error) {
	file, err := j.open()
	if err != nil {
		return nil, err
	}
	return &Writer{journal: j, file: file}, nil
}

// Append writes record as it is, with no newline added or repaired, rotating the journal first when the record would take it past the rotation size. It serves a byte stream whose chunks split lines, which a line-oriented append would corrupt.
func (w *Writer) Append(record []byte) error {
	info, err := w.file.Stat()
	if err != nil {
		return err
	}
	if !w.journal.rotates(info.Size(), len(record)) {
		_, err = w.file.Write(record)
		return err
	}
	if closeErr := errors.Join(w.file.Close(), w.journal.rotate()); closeErr != nil {
		return closeErr
	}
	file, openErr := w.journal.open()
	if openErr != nil {
		return openErr
	}
	w.file = file
	_, err = w.file.Write(record)
	return err
}

// Close closes the held file.
func (w *Writer) Close() error {
	return w.file.Close()
}

// Size returns the size of the journal file, zero when it does not exist yet.
func (j Journal) Size() (int64, error) {
	info, err := os.Stat(j.path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// Files returns the paths of the journal from the oldest generation to the file that holds the newest records. A path that does not exist yet is listed as well.
func (j Journal) Files() []string {
	keep := j.generations()
	files := make([]string, 0, keep+1)
	for index := keep; index >= 1; index-- {
		files = append(files, Generation(j.path, index))
	}
	return append(files, j.path)
}

// Records returns the records of every file of the journal, oldest first, each as its line without the newline, and the number of lines longer than MaxRecordLine that it skipped. A record is a complete line that is valid JSON, so a line torn by a crash is not one.
func (j Journal) Records() ([][]byte, int, error) {
	var records [][]byte
	skipped := 0
	for _, file := range j.Files() {
		fileRecords, fileSkipped, err := recordsIn(file)
		if err != nil {
			return nil, 0, err
		}
		records = append(records, fileRecords...)
		skipped += fileSkipped
	}
	return records, skipped, nil
}

// HasRecord reports whether any file of the journal holds a record, reading each file only up to its first record. It applies the same definition of a record as Records.
func (j Journal) HasRecord() (bool, error) {
	for _, file := range j.Files() {
		found, err := hasRecord(file)
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

func hasRecord(path string) (bool, error) {
	file, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	found, scanErr := containsRecord(file)
	return found, errors.Join(scanErr, file.Close())
}

func containsRecord(source io.Reader) (bool, error) {
	found := false
	err := forEachLine(source, func(line boundedlines.Line) bool {
		found = !line.TooLong && isRecord(line.Data)
		return found
	})
	return found, err
}

func recordsIn(path string) ([][]byte, int, error) {
	file, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	records, skipped, scanErr := scanRecords(file)
	if err := errors.Join(scanErr, file.Close()); err != nil {
		return nil, 0, err
	}
	return records, skipped, nil
}

func scanRecords(source io.Reader) ([][]byte, int, error) {
	var records [][]byte
	skipped := 0
	err := forEachLine(source, func(line boundedlines.Line) bool {
		if line.TooLong {
			skipped++
		} else if isRecord(line.Data) {
			records = append(records, bytes.Clone(bytes.TrimSpace(line.Data)))
		}
		return false
	})
	if err != nil {
		return nil, 0, err
	}
	return records, skipped, nil
}

func forEachLine(source io.Reader, visit func(line boundedlines.Line) bool) error {
	lines := boundedlines.New(source, MaxRecordLine)
	for {
		line, err := lines.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read journal: %w", err)
		}
		if visit(line) {
			return nil
		}
	}
}

func isRecord(line []byte) bool {
	return json.Valid(bytes.TrimSpace(line))
}

// Lines returns the non-blank lines of the file at path, each without its surrounding white space. A missing file has no lines.
func Lines(path string) ([][]byte, error) {
	file, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines, readErr := readLines(file)
	return lines, errors.Join(readErr, file.Close())
}

// Generation returns the path of the journal at path rotated index times: zero is path itself, one the file just rotated away, and so on.
func Generation(path string, index int) string {
	if index == 0 {
		return path
	}
	return path + "." + strconv.Itoa(index)
}

// AppendLineIn is AppendLine for the file name inside root, confined to root and created with mode when it is missing. It repairs a torn last line as part of the append, and does not rotate.
func AppendLineIn(root *os.Root, name string, line []byte, mode os.FileMode) (int, error) {
	appendMu.Lock()
	defer appendMu.Unlock()
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_APPEND|os.O_CREATE, mode)
	if err != nil {
		return 0, err
	}
	written, err := appendRecord(file, func() (*os.File, error) {
		return root.Open(name)
	}, terminated(line))
	return written, errors.Join(err, file.Close())
}

func (j Journal) generations() int {
	return max(j.rotation.Generations, 1)
}

func (j Journal) open() (*os.File, error) {
	return os.OpenFile(filepath.Clean(j.path), os.O_WRONLY|os.O_APPEND|os.O_CREATE, j.mode)
}

func (j Journal) rotateFor(size int) error {
	current, err := j.Size()
	if err != nil {
		return err
	}
	if !j.rotates(current, size) {
		return nil
	}
	return j.rotate()
}

func (j Journal) rotates(current int64, size int) bool {
	if j.rotation.Bytes <= 0 || current == 0 {
		return false
	}
	return current+int64(size) > j.rotation.Bytes
}

func (j Journal) rotate() error {
	for index := j.generations(); index > 0; index-- {
		if err := os.Rename(Generation(j.path, index-1), Generation(j.path, index)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func appendRecord(file *os.File, reopen func() (*os.File, error), payload []byte) (int, error) {
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	if info.Mode().IsRegular() && info.Size() > 0 {
		newlineEnded, probeErr := endsWithNewline(reopen, info.Size())
		if probeErr != nil {
			return 0, probeErr
		}
		if !newlineEnded {
			payload = append([]byte{'\n'}, payload...)
		}
	}
	return file.Write(payload)
}

func terminated(line []byte) []byte {
	payload := make([]byte, 0, len(line)+1)
	payload = append(payload, bytes.TrimSuffix(line, []byte("\n"))...)
	return append(payload, '\n')
}

func endsWithNewline(reopen func() (*os.File, error), size int64) (bool, error) {
	file, err := reopen()
	if err != nil {
		return false, err
	}
	var last [1]byte
	_, readErr := file.ReadAt(last[:], size-1)
	if closeErr := errors.Join(readErr, file.Close()); closeErr != nil {
		return false, closeErr
	}
	return last[0] == '\n', nil
}

func readLines(file *os.File) ([][]byte, error) {
	var lines [][]byte
	reader := bufio.NewReader(file)
	for {
		raw, err := reader.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 {
			lines = append(lines, bytes.Clone(trimmed))
		}
		if errors.Is(err, io.EOF) {
			return lines, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
