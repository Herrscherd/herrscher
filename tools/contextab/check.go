package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func checkExpectations(dir string, want []expectation) ([]string, error) {
	var mismatches []string
	for _, expected := range want {
		data, err := os.ReadFile(filepath.Join(dir, expected.file))
		switch {
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return nil, fmt.Errorf("read %s: %w", expected.file, err)
		case expected.absent && err == nil:
			mismatches = append(mismatches, expected.file+" still exists")
		case expected.absent:
		case err != nil:
			mismatches = append(mismatches, expected.file+" is missing")
		case strings.TrimSpace(string(data)) != strings.TrimSpace(expected.content):
			mismatches = append(mismatches, fmt.Sprintf("%s holds %q", expected.file, string(data)))
		}
	}
	return mismatches, nil
}
