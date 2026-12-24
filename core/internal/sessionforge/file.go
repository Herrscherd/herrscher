package sessionforge

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const firstLine = 1

var (
	// ErrFileOutside refuses a path that leaves the work directory.
	ErrFileOutside = errors.New("path is outside the work directory")
	// ErrFileMissing refuses a path where there is nothing.
	ErrFileMissing = errors.New("no such file")
	// ErrFileDirectory refuses a path to a directory.
	ErrFileDirectory = errors.New("path is a directory")
	// ErrFileNotRegular refuses a path to something that holds no text.
	ErrFileNotRegular = errors.New("path is not a regular file")
	// ErrLinePastEnd refuses a line that the file does not have.
	ErrLinePastEnd = errors.New("line is past the end of the file")
)

// Place is a line of a file in the work directory of a session.
type Place struct {
	Host    string
	Session string
	Path    string
	Line    int
}

// File finds the line rawLine of the file path in the work directory of the session name. An empty
// line means the first one.
func (d *Desk) File(ctx context.Context, name, path, rawLine string) (Place, error) {
	sess, err := d.localSession(name)
	if err != nil {
		return Place{}, err
	}
	tree, err := d.workTree(sess)
	if err != nil {
		return Place{}, err
	}
	line, err := fileLine(rawLine)
	if err != nil {
		return Place{}, err
	}
	absolute, relative, err := resolveFile(tree.dir, path)
	if err != nil {
		return Place{}, missingFile(err, path)
	}
	if err := checkLine(ctx, absolute, line); err != nil {
		return Place{}, fileRefusal(missingFile(err, path), path, line)
	}
	return Place{Host: sess.Host, Session: name, Path: relative, Line: line}, nil
}

func fileLine(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return firstLine, nil
	}
	line, err := strconv.Atoi(trimmed)
	if err != nil || line < firstLine {
		return 0, refuse(contracts.ErrInvalidDiffLine, Facts{Value: raw})
	}
	return line, nil
}

func missingFile(err error, path string) error {
	if errors.Is(err, fs.ErrNotExist) {
		return refuse(ErrFileMissing, Facts{Path: path})
	}
	return err
}

func fileRefusal(err error, path string, line int) error {
	switch {
	case errors.Is(err, ErrLinePastEnd):
		return refuse(err, Facts{Path: path, Line: line})
	case errors.Is(err, ErrFileDirectory), errors.Is(err, ErrFileNotRegular):
		return refuse(err, Facts{Path: path})
	}
	return err
}

func resolveFile(dir, raw string) (string, string, error) {
	outside := refuse(ErrFileOutside, Facts{Path: raw})
	if !filepath.IsLocal(raw) {
		return "", "", outside
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", "", err
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(root, raw))
	if err != nil {
		return "", "", err
	}
	relative, err := filepath.Rel(root, resolved)
	if err != nil || !filepath.IsLocal(relative) {
		return "", "", outside
	}
	return resolved, filepath.ToSlash(relative), nil
}

func checkLine(ctx context.Context, absolute string, line int) error {
	file, err := openFile(absolute)
	if err != nil {
		return err
	}
	defer func() { obs.LogCleanup(file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.IsDir() {
		return ErrFileDirectory
	}
	if !info.Mode().IsRegular() {
		return ErrFileNotRegular
	}
	if line == firstLine {
		return nil
	}
	exists, err := lineExists(ctx, file, line)
	if err != nil {
		return err
	}
	if !exists {
		return ErrLinePastEnd
	}
	return nil
}

func openFile(absolute string) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Dir(absolute))
	if err != nil {
		return nil, err
	}
	defer func() { obs.LogCleanup(root.Close()) }()
	return checkout.OpenNonBlocking(root, filepath.Base(absolute))
}

func lineExists(ctx context.Context, content io.Reader, line int) (bool, error) {
	reader := bufio.NewReader(content)
	for range line - 1 {
		ended, skipErr := skipLine(ctx, reader)
		if skipErr != nil || !ended {
			return false, skipErr
		}
	}
	_, err := reader.Peek(1)
	if errors.Is(err, io.EOF) {
		return false, nil
	}
	return err == nil, err
}

func skipLine(ctx context.Context, reader *bufio.Reader) (bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		_, err := reader.ReadSlice('\n')
		switch {
		case err == nil:
			return true, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			return false, nil
		default:
			return false, err
		}
	}
}
