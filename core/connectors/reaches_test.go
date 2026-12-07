package connectors

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestReachesFollowsTheAccessOfEachInstance(t *testing.T) {
	karamon := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t,
		Instance{Name: "reader", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessRead}},
		Instance{Name: "writer", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessWrite}},
		Instance{Name: "sender", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessSend}},
		Instance{Name: "hidden", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessNone}},
	)
	cases := []struct {
		name  string
		level contracts.Level
		want  bool
	}{
		{"reader", contracts.LevelRead, true},
		{"reader", contracts.LevelWrite, false},
		{"reader", contracts.LevelSend, false},
		{"reader", contracts.LevelAdmin, false},
		{"writer", contracts.LevelRead, true},
		{"writer", contracts.LevelWrite, true},
		{"writer", contracts.LevelSend, false},
		{"writer", contracts.LevelAdmin, false},
		{"sender", contracts.LevelRead, true},
		{"sender", contracts.LevelWrite, true},
		{"sender", contracts.LevelSend, true},
		{"sender", contracts.LevelAdmin, false},
		{"hidden", contracts.LevelRead, false},
		{"missing", contracts.LevelRead, false},
	}
	for _, tc := range cases {
		if got := service.Reaches(karamon, tc.name, tc.level); got != tc.want {
			t.Errorf("Reaches(%s, %v) = %v, want %v", tc.name, tc.level, got, tc.want)
		}
	}
}

func TestReachesFolderByFolderNeedsOneInstancePerLevel(t *testing.T) {
	karamon := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t,
		Instance{Name: "neublox", Kind: connectorstest.KindLinked, Folders: []string{"Neublox"}, Agents: map[string]Access{"karamon": AccessRead}},
		Instance{Name: "karamon-docs", Kind: connectorstest.KindLinked, Folders: []string{"Karamon/docs"}, Agents: map[string]Access{"karamon": AccessWrite}},
	)
	if !service.Reaches(karamon, "neublox", contracts.LevelRead) {
		t.Fatal("the read folder is not reached for a read")
	}
	if service.Reaches(karamon, "neublox", contracts.LevelWrite) {
		t.Fatal("a read folder is reached for a write")
	}
	if !service.Reaches(karamon, "karamon-docs", contracts.LevelWrite) {
		t.Fatal("the write folder is not reached for a write")
	}
}

func TestTheOperatorReachesEveryInstance(t *testing.T) {
	_, service := fakeService(t, Instance{Name: "hidden", Kind: connectorstest.KindLinked, Default: AccessNone})
	for _, level := range []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend, contracts.LevelAdmin} {
		if !service.Reaches(Caller{}, "hidden", level) {
			t.Fatalf("the operator is refused an instance at level %v", level)
		}
	}
}
