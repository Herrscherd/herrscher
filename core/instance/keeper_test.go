package instance

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const statePath = "/srv/state.json"

var errDiskFull = errors.New("disk full")

type memoryStore struct {
	record  Record
	kept    []string
	adopted []string
	keepErr error
}

func storeHolding(id string) *memoryStore {
	return &memoryStore{record: Record{ID: id, Path: statePath}}
}

func (s *memoryStore) Recorded() Record { return s.record }

func (s *memoryStore) Keep(id string) error {
	if s.keepErr != nil {
		return s.keepErr
	}
	s.kept = append(s.kept, id)
	return nil
}

func (s *memoryStore) Adopt(id string) { s.adopted = append(s.adopted, id) }

func containsAll(text string, parts ...string) bool {
	return !slices.ContainsFunc(parts, func(part string) bool { return !strings.Contains(text, part) })
}

func askingFor(id string) Request { return Request{Instance: Setting{Value: id, From: FromEnv}} }

func ignoreGenerated(string) {}

func TestTheOwnerOfTheStateWritesTheIDItsSettingsAskFor(t *testing.T) {
	store := storeHolding("")
	id, err := NewKeeper(store, ignoreGenerated).Register(askingFor("alice"))
	if err != nil || id != "alice" || !slices.Equal(store.kept, []string{"alice"}) {
		t.Fatalf("Register = %q, %v with %v written, want alice written once", id, err, store.kept)
	}
}

func TestARecordedIDIsKeptAndNeverWrittenAgain(t *testing.T) {
	for name, request := range map[string]Request{"nothing asked": {}, "same id asked": askingFor("alice")} {
		t.Run(name, func(t *testing.T) {
			store := storeHolding("alice")
			id, err := NewKeeper(store, ignoreGenerated).Register(request)
			if err != nil || id != "alice" || len(store.kept) != 0 {
				t.Fatalf("Register = %q, %v with %v written, want alice and nothing written", id, err, store.kept)
			}
		})
	}
}

func TestAnInventedIDIsValidWrittenAndTold(t *testing.T) {
	store := storeHolding("")
	var told []string
	id, err := NewKeeper(store, func(id string) { told = append(told, id) }).Register(Request{})
	if err != nil || !ValidID(id) {
		t.Fatalf("Register = %q, %v, want a valid id", id, err)
	}
	if !slices.Equal(store.kept, []string{id}) || !slices.Equal(told, []string{id}) {
		t.Fatalf("written %v and told %v, want %q once in both", store.kept, told, id)
	}
}

func TestAnIDThatCannotBeWrittenIsNeitherToldNorServed(t *testing.T) {
	store := storeHolding("")
	store.keepErr = errDiskFull
	keeper := NewKeeper(store, func(id string) { t.Errorf("told the id %q that was not written", id) })
	released := false
	_, release, err := keeper.Claim(Request{}, func(string) (func(), error) { return func() { released = true }, nil })
	if _, ok := errors.AsType[*RecordError](err); !ok || !errors.Is(err, errDiskFull) {
		t.Fatalf("Claim = %v, want a RecordError over the cause", err)
	}
	if release != nil || !released {
		t.Errorf("release returned = %t, claim released = %t, want the claim given back", release != nil, released)
	}
	if text, translated := clitext.NewMessages().ErrorText(i18n.English, err); !translated || !strings.Contains(text, errDiskFull.Error()) {
		t.Errorf("text = %q, want the cause", text)
	}
}

func TestARefusedClaimWritesNothing(t *testing.T) {
	store := storeHolding("")
	taken := errors.New("another daemon serves")
	_, release, err := NewKeeper(store, ignoreGenerated).Claim(askingFor("alice"), func(string) (func(), error) { return nil, taken })
	if !errors.Is(err, taken) || release != nil || len(store.kept) != 0 {
		t.Fatalf("Claim = %v with %v written, want the refusal and nothing written", err, store.kept)
	}
}

func TestAClaimComesBeforeTheWriteAndStaysHeld(t *testing.T) {
	store := storeHolding("")
	released := false
	id, release, err := NewKeeper(store, ignoreGenerated).Claim(askingFor("alice"), func(id string) (func(), error) {
		if id != "alice" || len(store.kept) != 0 {
			t.Errorf("claiming %q with %v already written, want alice before any write", id, store.kept)
		}
		return func() { released = true }, nil
	})
	if err != nil || id != "alice" || !slices.Equal(store.kept, []string{"alice"}) || released {
		t.Fatalf("Claim = %q, %v with %v written, released = %t, want alice held", id, err, store.kept, released)
	}
	release()
	if !released {
		t.Error("the returned release did not give the claim back")
	}
}

func TestABorrowerAdoptsTheIDItsSettingsAskForWithoutWritingIt(t *testing.T) {
	store := storeHolding("")
	id, err := NewKeeper(store, ignoreGenerated).Borrow(askingFor("alice"))
	if err != nil || id != "alice" || !slices.Equal(store.adopted, []string{"alice"}) || len(store.kept) != 0 {
		t.Fatalf("Borrow = %q, %v, adopted %v, written %v, want alice adopted only", id, err, store.adopted, store.kept)
	}
}

func TestABorrowerRefusesToInventAnID(t *testing.T) {
	store := storeHolding("")
	_, err := NewKeeper(store, ignoreGenerated).Borrow(Request{})
	unset, ok := errors.AsType[*UnsetError](err)
	if !ok || unset.Path != statePath || len(store.kept)+len(store.adopted) != 0 {
		t.Fatalf("Borrow = %v, want an UnsetError on %s and nothing recorded", err, statePath)
	}
}

func TestAnotherIDThanTheRecordedOneIsRefusedWithItsRemedy(t *testing.T) {
	messages := clitext.NewMessages()
	for name, tt := range map[string]struct {
		inUse, byFlag bool
		remedy        clitext.Key
	}{
		"with sessions, by the flag": {inUse: true, byFlag: true, remedy: clitext.ServeInstanceIDRemedyFlag},
		"without a session":          {remedy: clitext.ServeInstanceIDRemedyEnv},
	} {
		t.Run(name, func(t *testing.T) {
			store := &memoryStore{record: Record{ID: "alice", Path: statePath, InUse: tt.inUse}}
			request := askingFor("bob")
			request.ByFlag = tt.byFlag
			_, err := NewKeeper(store, ignoreGenerated).Register(request)
			mismatch, ok := errors.AsType[*MismatchError](err)
			if !ok || mismatch.Have != "alice" || mismatch.Want != "bob" || mismatch.InUse != tt.inUse {
				t.Fatalf("Register = %v, want a MismatchError from alice to bob", err)
			}
			for _, lang := range []i18n.Language{i18n.English, i18n.French} {
				remedy := messages.Line(lang, tt.remedy, clitext.Params{"Have": "alice"})
				source := messages.Line(lang, clitext.ServeIDSourceInstanceEnv, nil)
				if text := mismatch.Phrase(messages, lang); !containsAll(text, "alice", "bob", source, remedy) {
					t.Errorf("%s text = %q, want both ids, the setting and the remedy", lang, text)
				}
			}
		})
	}
}

func TestAMalformedRecordedIDIsRefusedWhateverIsAsked(t *testing.T) {
	for name, request := range map[string]Request{"nothing asked": {}, "a valid id asked": askingFor("alice")} {
		t.Run(name, func(t *testing.T) {
			_, err := NewKeeper(storeHolding("Bad!"), ignoreGenerated).Register(request)
			invalid, ok := errors.AsType[*InvalidRecordError](err)
			if !ok || *invalid != (InvalidRecordError{Path: statePath, Value: "Bad!"}) {
				t.Fatalf("Register = %v, want an InvalidRecordError on %s", err, statePath)
			}
		})
	}
}
