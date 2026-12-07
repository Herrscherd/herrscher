package sessiondiff

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

const patchHeader = "diff --git "

const readerBufferBytes = 64 << 10

type patchBudget struct {
	files   []File
	limits  Limits
	index   int
	used    int
	current []byte
	skip    bool
}

func readPatches(ctx context.Context, dir string, env []string, mergeBase string, files []File, limits Limits) error {
	if len(files) == 0 {
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := gitCommand(runCtx, dir, env, "diff", "--cached", "-M", mergeBase)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open git diff output: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%w: start git diff: %w", ErrGit, err)
	}
	budget := &patchBudget{files: files, limits: limits, index: -1}
	stopped, readErr := budget.consume(bufio.NewReaderSize(stdout, readerBufferBytes))
	if stopped {
		cancel()
	}
	waitErr := cmd.Wait()
	if readErr != nil {
		return readErr
	}
	if stopped {
		return nil
	}
	if waitErr != nil {
		return fmt.Errorf("%w: git diff: %s", ErrGit, strings.TrimSpace(stderr.String()))
	}
	if budget.index != len(files)-1 {
		return fmt.Errorf("%w: %d patches for %d files", ErrDiffShape, budget.index+1, len(files))
	}
	return nil
}

func (b *patchBudget) consume(reader *bufio.Reader) (bool, error) {
	atLineStart := true
	for {
		chunk, err := reader.ReadSlice('\n')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) && !errors.Is(err, io.EOF) {
			return false, fmt.Errorf("read git diff output: %w", err)
		}
		if len(chunk) > 0 {
			if b.consumeChunk(chunk, atLineStart) {
				return true, nil
			}
			atLineStart = bytes.HasSuffix(chunk, []byte("\n"))
		}
		if errors.Is(err, io.EOF) {
			b.finishFile()
			return false, nil
		}
	}
}

func (b *patchBudget) consumeChunk(chunk []byte, atLineStart bool) bool {
	if atLineStart && bytes.HasPrefix(chunk, []byte(patchHeader)) {
		return b.startFile()
	}
	if b.index >= 0 {
		b.appendChunk(chunk)
	}
	return false
}

func (b *patchBudget) startFile() bool {
	b.finishFile()
	next := b.index + 1
	if next >= len(b.files) {
		return false
	}
	if b.used >= b.limits.TotalPatchBytes {
		b.markRemaining(next)
		return true
	}
	b.index = next
	b.current = nil
	b.skip = false
	return false
}

func (b *patchBudget) finishFile() {
	if b.index < 0 || b.index >= len(b.files) {
		return
	}
	b.files[b.index].Patch = string(b.current)
	b.current = nil
}

func (b *patchBudget) markRemaining(from int) {
	for idx := from; idx < len(b.files); idx++ {
		if hasContent(b.files[idx]) {
			b.files[idx].Truncated = true
		}
	}
	b.index = len(b.files) - 1
}

func (b *patchBudget) appendChunk(chunk []byte) {
	if b.skip {
		return
	}
	allowed := min(b.limits.FilePatchBytes-len(b.current), b.limits.TotalPatchBytes-b.used)
	if allowed < 0 {
		allowed = 0
	}
	if len(chunk) <= allowed {
		b.current = append(b.current, chunk...)
		b.used += len(chunk)
		return
	}
	b.current = append(b.current, chunk[:allowed]...)
	b.used += allowed
	b.skip = true
	if hasContent(b.files[b.index]) {
		b.files[b.index].Truncated = true
	}
}

func hasContent(file File) bool {
	return !file.Binary && file.Added+file.Removed > 0
}
