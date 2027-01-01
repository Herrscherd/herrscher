package outfiles_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
)

const (
	mostFiles = 10
	mostBytes = 9 << 20
)

type recordingSender struct {
	failing string
	batches [][]string
}

func (s *recordingSender) SendFiles(_ context.Context, _ contracts.Conversation, _ contracts.MessageID, _ string, files []contracts.OutboundFile) (contracts.MessageID, error) {
	names := namesOf(files)
	s.batches = append(s.batches, names)
	if slices.Contains(names, s.failing) {
		return "", errors.New("gateway down")
	}
	return "", nil
}

func send(ctx context.Context, sender gateway.FileSender, files []contracts.OutboundFile) [][]string {
	var unsent [][]string
	parcel := outfiles.Parcel{
		Sender: sender,
		Files:  files,
		Unsent: func(files []contracts.OutboundFile) { unsent = append(unsent, namesOf(files)) },
		Log:    slog.New(slog.DiscardHandler),
	}
	parcel.Send(ctx)
	return unsent
}

func numbered(count int) []string {
	names := make([]string, 0, count)
	for index := range count {
		names = append(names, fmt.Sprintf("a%d.png", index))
	}
	return names
}

func sameBatches(got, want [][]string) bool {
	return slices.EqualFunc(got, want, slices.Equal[[]string])
}

func TestFilesLeaveInBatchesAGatewayCanCarry(t *testing.T) {
	tests := []struct {
		name  string
		sizes []int64
		want  []int
	}{
		{name: "no file makes no batch", want: []int{}},
		{name: "ten small files stay in one batch", sizes: slices.Repeat([]int64{1}, mostFiles), want: []int{10}},
		{name: "exactly nine MiB stays in one batch", sizes: []int64{mostBytes - 1, 1}, want: []int{2}},
		{name: "an eleventh file opens a second batch", sizes: slices.Repeat([]int64{1}, mostFiles+1), want: []int{10, 1}},
		{name: "bytes past nine MiB open a second batch", sizes: []int64{mostBytes - 1, 2, 1}, want: []int{1, 2}},
		{name: "a file over nine MiB travels alone", sizes: []int64{1, mostBytes + 1, 1}, want: []int{1, 1, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sender := &recordingSender{}
			send(t.Context(), sender, sizedFiles(t, tt.sizes))

			got := make([]int, 0, len(sender.batches))
			for _, batch := range sender.batches {
				got = append(got, len(batch))
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("batch sizes = %v, want %v", got, tt.want)
			}
		})
	}
}

func sizedFiles(t *testing.T, sizes []int64) []contracts.OutboundFile {
	t.Helper()
	dir := t.TempDir()
	files := make([]contracts.OutboundFile, 0, len(sizes))
	for index, size := range sizes {
		name := fmt.Sprintf("f%d.png", index)
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
		files = append(files, contracts.OutboundFile{Path: path, Name: name})
	}
	return files
}

func TestAFailedBatchIsReportedAloneAndStopsNoOther(t *testing.T) {
	names := numbered(mostFiles + 1)
	whole := [][]string{names[:mostFiles], names[mostFiles:]}
	for position, failing := range []string{"a0.png", "a10.png"} {
		t.Run(failing, func(t *testing.T) {
			sender := &recordingSender{failing: failing}

			unsent := send(t.Context(), sender, writeFiles(t, t.TempDir(), names...))

			if !sameBatches(sender.batches, whole) {
				t.Fatalf("batches = %q, want %q", sender.batches, whole)
			}
			if want := whole[position : position+1]; !sameBatches(unsent, want) {
				t.Fatalf("unsent = %q, want only the failed batch %q", unsent, want)
			}
		})
	}
}

func TestACancelledSendReportsEverythingLeftAtOnce(t *testing.T) {
	names := numbered(mostFiles + 1)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	sender := &recordingSender{}

	unsent := send(ctx, sender, writeFiles(t, t.TempDir(), names...))

	if len(sender.batches) != 0 {
		t.Fatalf("batches = %q, want nothing sent", sender.batches)
	}
	if want := [][]string{names}; !sameBatches(unsent, want) {
		t.Fatalf("unsent = %q, want %q", unsent, want)
	}
}

func TestAFileThatCannotBeMeasuredTravelsAlone(t *testing.T) {
	files := writeFiles(t, t.TempDir(), "a.png", "b.png", "c.png")
	if err := os.Remove(files[1].Path); err != nil {
		t.Fatal(err)
	}
	sender := &recordingSender{}

	send(t.Context(), sender, files)

	if want := [][]string{{"a.png"}, {"b.png"}, {"c.png"}}; !sameBatches(sender.batches, want) {
		t.Fatalf("batches = %q, want %q", sender.batches, want)
	}
}
