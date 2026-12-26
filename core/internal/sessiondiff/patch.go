package sessiondiff

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
)

const patchHeader = "diff --git "

const readerBufferBytes = 64 << 10

type patchBudget struct {
	limits      Limits
	used        int
	withPatches bool
}

type patchStream struct {
	files   []File
	budget  *patchBudget
	index   int
	current []byte
	skip    bool
}

func newPatchBudget(limits Limits, withPatches bool) *patchBudget {
	return &patchBudget{limits: limits, withPatches: withPatches}
}

func (b *patchBudget) allowance(fileUsed int) int {
	return max(0, min(b.limits.FilePatchBytes-fileUsed, b.limits.TotalPatchBytes-b.used))
}

func (b *patchBudget) assign(file *File, patch string) {
	if allowed := b.allowance(0); len(patch) > allowed {
		patch = patch[:allowed]
		if hasContent(*file) {
			file.Truncated = true
		}
	}
	file.Patch = patch
	b.used += len(patch)
}

func readTrackedPatches(ctx context.Context, dir string, compared comparison, files []File, budget *patchBudget, env []string) error {
	if len(files) == 0 || !budget.withPatches {
		return nil
	}
	stream, err := startStream(ctx, dir, env, trackedDiffArgs(compared)...)
	if err != nil {
		return err
	}
	patches := &patchStream{files: files, budget: budget, index: -1}
	stopped, err := patches.consume(bufio.NewReaderSize(stream.out, readerBufferBytes))
	if err == nil && !stopped && patches.index != len(files)-1 {
		err = fmt.Errorf("%w: %d patches for %d files", ErrDiffShape, patches.index+1, len(files))
	}
	return stream.finish(stopped, err)
}

func (p *patchStream) consume(reader *bufio.Reader) (bool, error) {
	atLineStart := true
	for {
		chunk, err := reader.ReadSlice('\n')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) && !errors.Is(err, io.EOF) {
			return false, fmt.Errorf("read git diff output: %w", err)
		}
		if len(chunk) > 0 {
			if p.consumeChunk(chunk, atLineStart) {
				return true, nil
			}
			atLineStart = bytes.HasSuffix(chunk, []byte("\n"))
		}
		if errors.Is(err, io.EOF) {
			p.finishFile()
			return false, nil
		}
	}
}

func (p *patchStream) consumeChunk(chunk []byte, atLineStart bool) bool {
	if atLineStart && bytes.HasPrefix(chunk, []byte(patchHeader)) && p.startFile() {
		return true
	}
	if p.index >= 0 {
		p.appendChunk(chunk)
	}
	return false
}

func (p *patchStream) startFile() bool {
	p.finishFile()
	next := p.index + 1
	if next >= len(p.files) {
		return true
	}
	if p.budget.used >= p.budget.limits.TotalPatchBytes {
		p.markRemaining(next)
		return true
	}
	p.index = next
	p.current = nil
	p.skip = false
	return false
}

func (p *patchStream) finishFile() {
	if p.index < 0 || p.index >= len(p.files) {
		return
	}
	p.files[p.index].Patch = string(p.current)
	p.current = nil
}

func (p *patchStream) markRemaining(from int) {
	for idx := from; idx < len(p.files); idx++ {
		if hasContent(p.files[idx]) {
			p.files[idx].Truncated = true
		}
	}
}

func (p *patchStream) appendChunk(chunk []byte) {
	if p.skip {
		return
	}
	allowed := p.budget.allowance(len(p.current))
	if len(chunk) <= allowed {
		p.current = append(p.current, chunk...)
		p.budget.used += len(chunk)
		return
	}
	p.current = append(p.current, chunk[:allowed]...)
	p.budget.used += allowed
	p.skip = true
	if hasContent(p.files[p.index]) {
		p.files[p.index].Truncated = true
	}
}

func hasContent(file File) bool {
	return !file.Binary && file.Added+file.Removed > 0
}
