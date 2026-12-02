package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
)

const (
	lineageFile      = "lineage.json"
	goneParentPrefix = "gone:"
)

type lineageRecord struct {
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
}

type lineage struct {
	records map[string]lineageRecord
	live    map[string]bool
}

func (l lineage) parents() map[string]string {
	parents := make(map[string]string, len(l.records))
	for incarnation, record := range l.records {
		parents[incarnation] = record.Parent
	}
	return parents
}

func (l lineage) sessionName(incarnation string) string {
	record, known := l.records[incarnation]
	if !known {
		return unknownSession
	}
	if !l.live[incarnation] {
		return unknownSession + " (last named " + record.Name + ")"
	}
	return record.Name
}

func (l lineage) treeName(root string) string {
	if gone, isGone := strings.CutPrefix(root, goneParentPrefix); isGone {
		return gone + goneTreeSuffix
	}
	record, known := l.records[root]
	if !known {
		return unknownSession
	}
	if !l.live[root] {
		return record.Name + goneTreeSuffix
	}
	return record.Name
}

func (s Service) lineage(ctx context.Context) (lineage, error) {
	journal := s.catalog.Journal()
	release, err := journal.lock(ctx)
	if err != nil {
		return lineage{}, err
	}
	defer release()
	records, err := journal.loadLineage()
	if err != nil {
		return lineage{}, err
	}
	held := s.directory.Held()
	byName := make(map[string]string, len(held))
	live := make(map[string]bool, len(held))
	for _, session := range held {
		byName[session.Name] = session.Incarnation
		live[session.Incarnation] = true
	}
	changed := false
	for _, session := range held {
		record, known := records[session.Incarnation]
		if !known {
			record = lineageRecord{Parent: parentIdentity(session.Parent, byName)}
		}
		if !known || record.Name != session.Name {
			record.Name = session.Name
			records[session.Incarnation] = record
			changed = true
		}
	}
	if changed {
		if err := journal.saveLineage(records); err != nil {
			return lineage{}, err
		}
	}
	return lineage{records: records, live: live}, nil
}

func parentIdentity(parent string, byName map[string]string) string {
	if parent == "" {
		return ""
	}
	if incarnation, held := byName[parent]; held {
		return incarnation
	}
	return goneParentPrefix + parent
}

func (j Journal) loadLineage() (map[string]lineageRecord, error) {
	records := make(map[string]lineageRecord)
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(j.dir, lineageFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return records, nil
	}
	if err != nil {
		return nil, err
	}
	if decodeErr := json.Unmarshal(raw, &records); decodeErr != nil {
		slog.Warn("connector lineage unreadable, starting it again", "family", j.family, "err", decodeErr)
		return make(map[string]lineageRecord), nil
	}
	return records, nil
}

func (j Journal) saveLineage(records map[string]lineageRecord) error {
	raw, err := json.Marshal(records)
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(j.dir, lineageFile), raw, fileMode)
}
