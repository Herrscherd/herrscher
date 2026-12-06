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
		Instance{Name: "hidden", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessNone}},
	)
	cases := []struct {
		name   string
		effect contracts.Effect
		want   bool
	}{
		{"reader", contracts.EffectRead, true},
		{"reader", contracts.EffectWrite, false},
		{"writer", contracts.EffectRead, true},
		{"writer", contracts.EffectWrite, true},
		{"hidden", contracts.EffectRead, false},
		{"missing", contracts.EffectRead, false},
	}
	for _, tc := range cases {
		if got := service.Reaches(karamon, tc.name, tc.effect); got != tc.want {
			t.Errorf("Reaches(%s, %v) = %v, want %v", tc.name, tc.effect, got, tc.want)
		}
	}
}

func TestReachesFolderByFolderNeedsOneInstancePerLevel(t *testing.T) {
	karamon := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t,
		Instance{Name: "neublox", Kind: connectorstest.KindLinked, Folders: []string{"Neublox"}, Agents: map[string]Access{"karamon": AccessRead}},
		Instance{Name: "karamon-docs", Kind: connectorstest.KindLinked, Folders: []string{"Karamon/docs"}, Agents: map[string]Access{"karamon": AccessWrite}},
	)
	if !service.Reaches(karamon, "neublox", contracts.EffectRead) {
		t.Fatal("the read folder is not reached for a read")
	}
	if service.Reaches(karamon, "neublox", contracts.EffectWrite) {
		t.Fatal("a read folder is reached for a write")
	}
	if !service.Reaches(karamon, "karamon-docs", contracts.EffectWrite) {
		t.Fatal("the write folder is not reached for a write")
	}
}

func TestTheOperatorReachesEveryInstance(t *testing.T) {
	_, service := fakeService(t, Instance{Name: "hidden", Kind: connectorstest.KindLinked, Default: AccessNone})
	if !service.Reaches(Caller{}, "hidden", contracts.EffectWrite) {
		t.Fatal("the operator is refused an instance")
	}
}
