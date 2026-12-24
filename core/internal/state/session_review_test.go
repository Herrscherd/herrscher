package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
)

func TestCompareAndSetReviewPositionClaimsOnlyFromTheHeldPosition(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	held := reviewloop.Position{}
	claimed := reviewloop.Position{Number: 7, Marks: map[string]reviewloop.Mark{"t1": {At: time.Unix(10, 0)}}}

	ok, err := s.CompareAndSetReviewPosition("main", held, claimed)
	must(t, err)
	if !ok {
		t.Fatal("first claim refused, want accepted")
	}
	ok, err = s.CompareAndSetReviewPosition("main", held, reviewloop.Position{Number: 7, Marks: map[string]reviewloop.Mark{"t1": {At: time.Unix(20, 0)}}})
	must(t, err)
	if ok {
		t.Fatal("second claim from a stale position accepted, want refused")
	}
	if got, _ := s.FindSession("main"); !got.ReviewPosition().Equal(claimed) {
		t.Fatalf("position = %+v, want %+v", got.ReviewPosition(), claimed)
	}
}

func TestReviewPositionSurvivesReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	at := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	position := reviewloop.Position{
		Number:  7,
		Marks:   map[string]reviewloop.Mark{"t1": {At: at, Digests: []string{"d1"}}},
		Own:     []reviewloop.Own{{Thread: "t1", Digest: "d2", CreatedAt: at}},
		Pending: []reviewloop.Pending{{Thread: "t1", Digest: "d3", Login: "herrscher", PostedAt: at}},
	}
	_, err := s.CompareAndSetReviewPosition("main", reviewloop.Position{}, position)
	must(t, err)

	reloaded, err := LoadState(path)
	must(t, err)
	got, _ := reloaded.FindSession("main")
	if !got.ReviewPosition().Equal(position) {
		t.Fatalf("reloaded position = %+v, want %+v", got.ReviewPosition(), position)
	}
}

func TestCompareAndSetReviewPositionRollsBackWhenSaveFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	s.write = failEveryWrite

	ok, err := s.CompareAndSetReviewPosition("main", reviewloop.Position{}, reviewloop.Position{Number: 7, Marks: map[string]reviewloop.Mark{"t1": {At: time.Unix(10, 0)}}})
	if !errors.Is(err, errInjectedSave) || ok {
		t.Fatalf("claim = %v, %v, want the save failure and no claim", ok, err)
	}
	if got, _ := s.FindSession("main"); !got.ReviewPosition().Equal(reviewloop.Position{}) {
		t.Fatalf("memory after a failed claim = %+v, want the empty position", got.ReviewPosition())
	}
}
