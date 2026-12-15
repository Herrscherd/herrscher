package sessiondiff

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/redact"
)

const (
	maxRecordBytes = 1 << 20
	noExitCode     = -1
)

type gitStream struct {
	name   string
	cmd    *exec.Cmd
	cancel context.CancelFunc
	out    io.Reader
	stderr bytes.Buffer
}

func startStream(ctx context.Context, dir string, env []string, args ...string) (*gitStream, error) {
	runCtx, cancel := context.WithCancel(ctx)
	stream := &gitStream{name: args[0], cmd: gitCommand(runCtx, dir, env, args...), cancel: cancel}
	stream.cmd.Stderr = &stream.stderr
	out, err := stream.cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("open git %s output: %w", args[0], err)
	}
	stream.out = out
	err = stream.cmd.Start()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("%w: start git %s: %w", ErrGit, args[0], err)
	}
	return stream, nil
}

func (s *gitStream) finish(stopped bool, cause error) error {
	if stopped || cause != nil {
		s.cancel()
	}
	waitErr := s.cmd.Wait()
	s.cancel()
	if stopped || cause != nil {
		return cause
	}
	if waitErr != nil {
		return gitFailure(s.name, strings.TrimSpace(s.stderr.String()), waitErr)
	}
	return nil
}

func newNULScanner(out io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 0, readerBufferBytes), maxRecordBytes)
	scanner.Split(splitNUL)
	return scanner
}

func splitNUL(data []byte, atEOF bool) (int, []byte, error) {
	if idx := bytes.IndexByte(data, 0); idx >= 0 {
		return idx + 1, data[:idx], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func nextToken(scanner *bufio.Scanner) (string, bool) {
	if !scanner.Scan() {
		return "", false
	}
	return scanner.Text(), true
}

func collectRecords[T any](scanner *bufio.Scanner, maxRecords int, parse func(token string, scanner *bufio.Scanner) (T, error)) ([]T, bool, error) {
	var records []T
	for {
		token, ok := nextToken(scanner)
		if !ok {
			return records, false, scanError(scanner)
		}
		if token == "" {
			continue
		}
		if len(records) == maxRecords {
			return records, true, nil
		}
		record, err := parse(token, scanner)
		if err != nil {
			return nil, false, err
		}
		records = append(records, record)
	}
}

func scanError(scanner *bufio.Scanner) error {
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read git output: %w", err)
	}
	return nil
}

func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := gitRaw(ctx, dir, args...)
	return strings.TrimSpace(out), err
}

func gitRaw(ctx context.Context, dir string, args ...string) (string, error) {
	return gitRawAllowing(ctx, dir, noExitCode, args...)
}

func gitRawAllowing(ctx context.Context, dir string, benignExit int, args ...string) (string, error) {
	cmd := gitCommand(ctx, dir, nil, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && !isExitCode(err, benignExit) {
		return "", gitFailure(args[0], strings.TrimSpace(stderr.String()), err)
	}
	return string(out), nil
}

func isExitCode(err error, code int) bool {
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.ExitCode() == code
}

func gitFailure(name, stderr string, cause error) error {
	detail := redact.Output([]byte(stderr))
	if detail == "" {
		return fmt.Errorf("%w: git %s: %w", ErrGit, name, cause)
	}
	return fmt.Errorf("%w: git %s: %s: %w", ErrGit, name, detail, cause)
}

func gitCommand(ctx context.Context, dir string, env []string, args ...string) *exec.Cmd {
	cmd := gitenv.Command(ctx, append([]string{"-C", dir}, args...)...)
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", gitenv.NonInteractive)
	gitenv.Extend(cmd, env)
	return cmd
}
