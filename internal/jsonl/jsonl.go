// Package jsonl is the append-only JSON Lines journal that the stores share, rotating past a size into numbered generations.
package jsonl

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

// Rotation says when a journal moves its file aside. A zero Bytes never rotates; otherwise a record that would take the file past Bytes starts a new file, and at least one generation is kept beside it.
type Rotation struct {
	Bytes       int64
	Generations int
}

// Journal is one journal file, opened for each append rather than held. Its callers serialize the appends that rotate; concurrent appends that do not rotate are safe, since each record is one write to a file opened for appending.
type Journal struct {
	path     string
	mode     os.FileMode
	rotation Rotation
}

// New configures the journal at path, whose files are created with mode and rotated as rotation says.
func New(path string, mode os.FileMode, rotation Rotation) Journal {
	return Journal{path: path, mode: mode, rotation: rotation}
}

// Append writes record as it is, rotating the journal first when the record would take its file past the rotation size.
func (j Journal) Append(record []byte) error {
	_, err := j.write(record, false)
	return err
}

// AppendLine writes line as one record of its own, ending it with a newline when it has none. It returns the number of bytes written.
func (j Journal) AppendLine(line []byte) (int, error) {
	return j.write(line, true)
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

// Append writes record as one record of the held file, rotating the journal first when the record would take it past the rotation size.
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

// Records returns the records of every file of the journal, oldest first, each as its line without the newline.
func (j Journal) Records() ([][]byte, error) {
	var records [][]byte
	for _, file := range j.Files() {
		lines, err := Lines(file)
		if err != nil {
			return nil, err
		}
		records = append(records, lines...)
	}
	return records, nil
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

func (j Journal) generations() int {
	return max(j.rotation.Generations, 1)
}

func (j Journal) write(record []byte, line bool) (int, error) {
	payload := record
	if line {
		payload = terminated(record)
	}
	if err := j.rotateFor(len(payload)); err != nil {
		return 0, err
	}
	file, err := j.open()
	if err != nil {
		return 0, err
	}
	written, err := file.Write(payload)
	return written, errors.Join(err, file.Close())
}

func (j Journal) open() (*os.File, error) {
	return os.OpenFile(filepath.Clean(j.path), os.O_APPEND|os.O_CREATE|os.O_WRONLY, j.mode)
}

// AppendLineIn is AppendLine for the file name inside root, confined to root and created with mode when it is missing. It repairs a torn last line first, and does not rotate.
func AppendLineIn(root *os.Root, name string, line []byte, mode os.FileMode) (int, error) {
	file, err := root.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_RDWR, mode)
	if err != nil {
		return 0, err
	}
	written, err := WriteLine(file, line)
	return written, errors.Join(err, file.Close())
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

// WriteLine appends line to an open journal file as one record, starting a new line first when the file's last record is unterminated. The caller holds the lock that serializes the writers of the file.
func WriteLine(file *os.File, line []byte) (int, error) {
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	var payload []byte
	if info.Size() > 0 {
		terminatedLast, err := endsWithNewline(file, info.Size())
		if err != nil {
			return 0, err
		}
		if !terminatedLast {
			payload = append(payload, '\n')
		}
	}
	return file.Write(append(payload, terminated(line)...))
}

func terminated(line []byte) []byte {
	payload := make([]byte, 0, len(line)+1)
	payload = append(payload, bytes.TrimSuffix(line, []byte("\n"))...)
	return append(payload, '\n')
}

func endsWithNewline(file *os.File, size int64) (bool, error) {
	var last [1]byte
	if _, err := file.ReadAt(last[:], size-1); err != nil {
		return false, err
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
