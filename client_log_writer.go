//go:build linux

package main

import (
	"errors"

	"github.com/Herrscherd/herrscher/internal/jsonl"
)

var errNonPositiveLimit = errors.New("client log cap must be positive")

type rotatingWriter struct {
	journal *jsonl.Writer
	limit   int64
}

func openRotatingWriter(path string, limit int64) (*rotatingWriter, error) {
	if limit <= 0 {
		return nil, errNonPositiveLimit
	}
	journal, err := jsonl.New(path, modeSecret, jsonl.Rotation{Bytes: limit, Generations: 1}).Hold()
	if err != nil {
		return nil, err
	}
	return &rotatingWriter{journal: journal, limit: limit}, nil
}

func (w *rotatingWriter) Write(data []byte) (int, error) {
	written := 0
	for len(data) > 0 {
		chunk := data[:min(int64(len(data)), w.limit)]
		if _, err := w.journal.Append(chunk); err != nil {
			return written, err
		}
		written += len(chunk)
		data = data[len(chunk):]
	}
	return written, nil
}

func (w *rotatingWriter) Close() error {
	return w.journal.Close()
}
