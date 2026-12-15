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
	"sync"

	"github.com/Herrscherd/herrscher/internal/localname"
)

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
	root     *os.Root
	name     string
	mode     os.FileMode
	rotation Rotation
	file     *os.File
}

// Hold opens the journal file for appending and keeps it open until the Writer is closed.
func (j Journal) Hold() (*Writer, error) {
	path := filepath.Clean(j.path)
	name := filepath.Base(path)
	if err := localname.Check(name); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	file, err := openAppend(root, name, j.mode)
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return &Writer{root: root, name: name, mode: j.mode, rotation: j.rotation, file: file}, nil
}

// Append writes record as it is, with no newline added or repaired, rotating the journal first when the record would take it past the rotation size. It serves a byte stream whose chunks split lines, which a line-oriented append would corrupt.
func (w *Writer) Append(record []byte) error {
	appendMu.Lock()
	defer appendMu.Unlock()
	info, err := w.file.Stat()
	if err != nil {
		return err
	}
	rotated, err := rotateIfFull(w.root, w.name, w.rotation, info.Size(), len(record), w.file.Close)
	if err != nil {
		return err
	}
	if rotated {
		if w.file, err = openAppend(w.root, w.name, w.mode); err != nil {
			return err
		}
	}
	_, err = w.file.Write(record)
	return err
}

// Close closes the held file and the directory it was opened in.
func (w *Writer) Close() error {
	return errors.Join(w.file.Close(), w.root.Close())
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
	keep := keptGenerations(j.rotation)
	files := make([]string, 0, keep+1)
	for index := keep; index >= 1; index-- {
		files = append(files, Generation(j.path, index))
	}
	return append(files, j.path)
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
	return AppendRotatedIn(root, name, line, mode, Rotation{})
}

// AppendRotatedIn is AppendLine for the file name inside root, confined to root: it rotates the file as rotation says, creates it with mode when it is missing, and repairs a torn last line as part of the append.
func AppendRotatedIn(root *os.Root, name string, line []byte, mode os.FileMode, rotation Rotation) (int, error) {
	if err := localname.Check(name); err != nil {
		return 0, err
	}
	payload := terminated(line)
	appendMu.Lock()
	defer appendMu.Unlock()
	current, err := sizeIn(root, name)
	if err != nil {
		return 0, err
	}
	if _, err := rotateIfFull(root, name, rotation, current, len(payload), noRelease); err != nil {
		return 0, err
	}
	file, err := openAppend(root, name, mode)
	if err != nil {
		return 0, err
	}
	written, err := appendRecord(file, func() (*os.File, error) {
		return root.Open(name)
	}, payload)
	return written, errors.Join(err, file.Close())
}

func keptGenerations(rotation Rotation) int {
	return max(rotation.Generations, 1)
}

func (j Journal) open() (*os.File, error) {
	return os.OpenFile(filepath.Clean(j.path), os.O_WRONLY|os.O_APPEND|os.O_CREATE, j.mode)
}

func openAppend(root *os.Root, name string, mode os.FileMode) (*os.File, error) {
	return root.OpenFile(name, os.O_WRONLY|os.O_APPEND|os.O_CREATE, mode)
}

func sizeIn(root *os.Root, name string) (int64, error) {
	info, err := root.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func exceeds(rotation Rotation, current int64, size int) bool {
	if rotation.Bytes <= 0 || current == 0 {
		return false
	}
	return current+int64(size) > rotation.Bytes
}

func noRelease() error {
	return nil
}

func rotateIfFull(root *os.Root, name string, rotation Rotation, current int64, size int, release func() error) (bool, error) {
	if !exceeds(rotation, current, size) {
		return false, nil
	}
	if err := release(); err != nil {
		return false, err
	}
	return true, rotateGenerations(root, name, rotation)
}

func rotateGenerations(root *os.Root, name string, rotation Rotation) error {
	for index := keptGenerations(rotation); index > 0; index-- {
		if err := root.Rename(Generation(name, index-1), Generation(name, index)); err != nil && !errors.Is(err, fs.ErrNotExist) {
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
