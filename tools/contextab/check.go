package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type mismatchKind string

const (
	kindStillExists mismatchKind = "still-exists"
	kindMissing     mismatchKind = "missing"
	kindContent     mismatchKind = "content"
)

type mismatch struct {
	Kind    mismatchKind `json:"kind"`
	File    string       `json:"file"`
	Content string       `json:"content,omitempty"`
}

func checkExpectations(dir string, want []expectation) ([]mismatch, error) {
	var mismatches []mismatch
	for _, expected := range want {
		data, err := os.ReadFile(filepath.Join(dir, expected.file))
		switch {
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return nil, messageError{key: msgErrReadFile, params: params{paramFile: expected.file}, cause: err}
		case expected.absent && err == nil:
			mismatches = append(mismatches, mismatch{Kind: kindStillExists, File: expected.file})
		case expected.absent:
		case err != nil:
			mismatches = append(mismatches, mismatch{Kind: kindMissing, File: expected.file})
		case strings.TrimSpace(string(data)) != strings.TrimSpace(expected.content):
			mismatches = append(mismatches, mismatch{Kind: kindContent, File: expected.file, Content: strconv.Quote(string(data))})
		}
	}
	return mismatches, nil
}
