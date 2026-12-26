package sessionstore_test

import (
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/following"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func salonsOver(t *testing.T, sessions ...state.Session) sessionstore.Salons {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, session := range sessions {
		if err := st.AddSessionInSlot(session, nil); err != nil {
			t.Fatal(err)
		}
	}
	return sessionstore.Salons{Store: st}
}

func mustBind(t *testing.T, salons sessionstore.Salons, binding following.Binding) {
	t.Helper()
	if err := salons.Bind("alpha", binding); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyTheOpenedSalonsAreReportedOpened(t *testing.T) {
	salons := salonsOver(t, state.Session{Name: "alpha", Person: "carol"})
	mustBind(t, salons, following.Binding{Gateway: "chat", Level: "all", Salon: "OPENED", OpenedAt: time.Unix(0, 0)})
	mustBind(t, salons, following.Binding{Gateway: "radio", Level: "agreements", Salon: "ADOPTED", Adopted: true})

	followed, err := salons.Followed("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if followed.Person != "carol" || followed.Title != salons.Store.QualifiedName("alpha") {
		t.Errorf("Followed = %+v, want carol's session under its qualified name", followed)
	}
	if !slices.Equal(followed.Gateways, []string{"chat", "radio"}) || followed.Levels["radio"] != "agreements" {
		t.Errorf("gateways = %v at %v, want chat then radio at agreements", followed.Gateways, followed.Levels)
	}
	if want := map[string]string{"chat": "OPENED"}; !maps.Equal(followed.Opened, want) {
		t.Errorf("opened salons = %v, want %v", followed.Opened, want)
	}
	recorded, _ := salons.Store.FindSession("alpha")
	if want := map[string]string{"chat": "1970-01-01T00:00:00Z"}; !maps.Equal(recorded.GatewayOpenedAt, want) {
		t.Errorf("opening instants = %v, want %v", recorded.GatewayOpenedAt, want)
	}
}

func TestASalonAnotherSessionHoldsIsNotBound(t *testing.T) {
	holder := state.Session{Name: "beta", Person: "carol", Gateways: []string{"chat"}, Salons: map[string]string{"chat": "SHARED"}}
	salons := salonsOver(t, state.Session{Name: "alpha", Person: "carol"}, holder)
	for _, adopted := range []bool{false, true} {
		err := salons.Bind("alpha", following.Binding{Gateway: "chat", Level: "all", Salon: "SHARED", Adopted: adopted})
		if !errors.Is(err, following.ErrSalonHeld) {
			t.Errorf("Bind of a held salon, adopted %v = %v, want %v", adopted, err, following.ErrSalonHeld)
		}
	}
}

func TestReleaseTellsWhetherTheGatewayFollowed(t *testing.T) {
	salons := salonsOver(t, state.Session{Name: "alpha", Person: "carol", Gateways: []string{"chat"}})
	for _, want := range []bool{true, false} {
		if released, err := salons.Release("alpha", "chat"); err != nil || released != want {
			t.Errorf("Release = %v, %v; want %v", released, err, want)
		}
	}
}

func TestTheSalonsOfAnUnknownSessionAreNotFound(t *testing.T) {
	salons := salonsOver(t)
	_, err := salons.Followed("ghost")
	for _, got := range []error{err, salons.Bind("ghost", following.Binding{Gateway: "chat", Level: "all"})} {
		if missing, ok := errors.AsType[*roster.NotFoundError](got); !ok || missing.Name != "ghost" {
			t.Errorf("error = %v, want ghost not found", got)
		}
	}
}
