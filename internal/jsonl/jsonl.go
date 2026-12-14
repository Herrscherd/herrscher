// Package jsonl is the append-only JSON Lines journal that the stores share. A journal is one file of records, each on a line of its own, that may rotate past a size into numbered generations, the newest of which is the file itself. Its callers serialize the appends that rotate: concurrent appends that do not rotate are safe on their own, since each record is one write to a file opened for appending.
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

// Append writes record as it is, rotating the journal first when the record would take its file past the rotation size.
func (j Journal) Append(record []byte) error {
	_, err := j.write(record, false)
	return err
}

// AppendLine writes line as one record of its own, ending it with a newline when it has none. It returns the number of bytes written.
func (j Journal) AppendLine(line []byte) (int, error) {
	return j.write(line, true)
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
	file, err := os.OpenFile(filepath.Clean(j.path), os.O_APPEND|os.O_CREATE|os.O_WRONLY, j.mode)
	if err != nil {
		return 0, err
	}
	written, err := file.Write(payload)
	return written, errors.Join(err, file.Close())
}

func (j Journal) rotateFor(size int) error {
	if j.rotation.Bytes <= 0 {
		return nil
	}
	current, err := j.Size()
	if err != nil {
		return err
	}
	if current == 0 || current+int64(size) <= j.rotation.Bytes {
		return nil
	}
	return j.rotate()
}

func (j Journal) rotate() error {
	for index := j.generations(); index > 0; index-- {
		if err := os.Rename(Generation(j.path, index-1), Generation(j.path, index)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// WriteLine appends line to an open journal file as one record, starting a new line first when the file's last record is unterminated, such as the tail a crash left behind. It returns the number of bytes written. The caller holds the lock that serializes the writers of the file, since the check of its last byte and the write are two steps.
func WriteLine(file *os.File, line []byte) (int, error) {
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	var payload []byte
	if info.Size() > 0 && !endsWithNewline(file, info.Size()) {
		payload = append(payload, '\n')
	}
	return file.Write(append(payload, terminated(line)...))
}

func terminated(line []byte) []byte {
	payload := make([]byte, 0, len(line)+1)
	payload = append(payload, bytes.TrimSuffix(line, []byte("\n"))...)
	return append(payload, '\n')
}

func endsWithNewline(file *os.File, size int64) bool {
	var last [1]byte
	if _, err := file.ReadAt(last[:], size-1); err != nil {
		return false
	}
	return last[0] == '\n'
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
