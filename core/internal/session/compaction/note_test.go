package compaction

import (
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func notesOf(runs []StageRun) map[string]string {
	notes := make(map[string]string, len(runs))
	for index := range runs {
		notes[runs[index].Stats.Stage] = runs[index].Note
	}
	return notes
}

func TestEachStageThatRanIsRecordedWithItsNote(t *testing.T) {
	doneBackend := measured(10)
	doneBackend.Stats = statsOf("backend", contracts.CompactDone)
	tests := []struct {
		name    string
		oak     fakeStage
		backend compactAnswer
		want    map[string]string
	}{
		{
			name:    "a stage that gave up without an error",
			oak:     fakeStage{result: backend.CompactResult{Stats: statsOf("", contracts.CompactFailed)}},
			backend: compactAnswer{result: doneBackend},
			want:    map[string]string{"oak": fellBackNote, "backend": ""},
		},
		{
			name:    "both stages failed",
			oak:     fakeStage{result: backend.CompactResult{Stats: statsOf("", contracts.CompactFailed)}},
			backend: compactAnswer{err: errors.New("boom")},
			want:    map[string]string{"oak": fellBackNote, "backend": unknownFailureNote},
		},
		{
			name:    "a known error",
			oak:     fakeStage{err: bridgelink.ErrGone},
			backend: compactAnswer{result: doneBackend},
			want:    map[string]string{"oak": "compaction.bridge_gone"},
		},
		{
			name:    "a raw error is never kept",
			oak:     fakeStage{err: errors.New(`Get "https://api.example.test/v1?api_key=XYZ": refused`)},
			backend: compactAnswer{result: doneBackend},
			want:    map[string]string{"oak": unknownFailureNote},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newRunnerFixture(t, settingsOf(80, oakPlugin(&tc.oak)), &fakeBridge{answers: []compactAnswer{tc.backend}})
			fixture.Manual(t.Context())
			got := notesOf(fixture.runs)
			if len(got) != len(tc.want) {
				t.Fatalf("notes = %v, want %v", got, tc.want)
			}
			for stage, note := range tc.want {
				if got[stage] != note {
					t.Fatalf("notes = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestAFailedStageWithoutFiguresLeavesATimedEntry(t *testing.T) {
	stage := &fakeStage{err: errors.New("boom")}
	fixture := newRunnerFixture(t, settingsOf(80, oakPlugin(stage)), &fakeBridge{})
	stage.takes = func() { fixture.now = fixture.now.Add(3 * time.Second) }
	fixture.Manual(t.Context())
	if len(fixture.runs) != 1 {
		t.Fatalf("runs = %+v, want one", fixture.runs)
	}
	got := fixture.runs[0].Stats
	if got.Stage != "oak" || got.Outcome != contracts.CompactFailed || got.Duration != 3*time.Second {
		t.Fatalf("figures = %+v, want oak failed after 3 s", got)
	}
}

func TestAStageIsRecordedUnderTheNameOfTheStack(t *testing.T) {
	stage := &fakeStage{result: backend.CompactResult{Done: true, Stats: statsOf("its own name", contracts.CompactDone)}}
	fixture := newRunnerFixture(t, settingsOf(80, oakPlugin(stage)), &fakeBridge{})
	fixture.Manual(t.Context())
	if len(fixture.runs) != 1 || fixture.runs[0].Stats.Stage != "oak" {
		t.Fatalf("runs = %+v, want one named oak", fixture.runs)
	}
	if stage.result.Stats.Stage != "its own name" {
		t.Fatalf("the figures of the stage were renamed to %q", stage.result.Stats.Stage)
	}
}

func TestAStageThatWasNeverWiredLeavesNoEntry(t *testing.T) {
	notes := make(stageNotes)
	stage := recordedStage{name: "oak", compactor: historyStage{}, notes: notes, now: time.Now}
	result, err := stage.Compact(t.Context(), backend.CompactRequest{}, nil)
	if !errors.Is(err, backend.ErrNilCompactor) || result.Stats != nil || len(notes) != 0 {
		t.Fatalf("Compact = %+v, %v with notes %v, want ErrNilCompactor and no entry", result, err, notes)
	}
}
