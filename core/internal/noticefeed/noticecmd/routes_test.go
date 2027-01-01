package noticecmd

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
)

type fakeRoutes struct {
	policy noticeroute.Policy
	writes int
}

func (f *fakeRoutes) NoticePolicy() noticeroute.Policy {
	return f.policy
}

func (f *fakeRoutes) ChangeNoticePolicy(change func(noticeroute.Policy) noticeroute.Policy) (noticeroute.Policy, error) {
	f.writes++
	f.policy = change(f.policy)
	return f.policy, nil
}

func routeNeeds(routes *fakeRoutes) Needs {
	return Needs{
		Routes:   routes,
		Surfaces: func() []string { return []string{"chat", "pager"} },
		Messages: clitext.NewMessages(),
	}
}

func routeInput(event, surface, value string) command.Input {
	return command.Input{Args: map[string]string{paramEvent: event, paramSurface: surface, paramValue: value}}
}

func TestRouteCutsTheEventOnOneSurfaceOnly(t *testing.T) {
	routes := &fakeRoutes{}
	needs := routeNeeds(routes)
	if _, err := needs.route(context.Background(), routeInput("approval", "chat", valueOff)); err != nil {
		t.Fatalf("route off: %v", err)
	}
	got := needs.routeListing().Routes["approval"]
	if slices.Contains(got, "chat") || !slices.Contains(got, "pager") {
		t.Fatalf("approval reaches %v, want mail only", got)
	}
	if routes.writes != 1 {
		t.Fatalf("writes = %d, want 1", routes.writes)
	}
}

func TestRouteOnGivesTheEventBack(t *testing.T) {
	routes := &fakeRoutes{}
	needs := routeNeeds(routes)
	must(t, route(needs, "turn", "chat", valueOff))
	must(t, route(needs, "turn", "chat", valueOn))
	if got := needs.routeListing().Routes["turn"]; !slices.Contains(got, "chat") {
		t.Fatalf("turn reaches %v after on, want chat back", got)
	}
}

func TestRouteListingShowsEveryEventWithItsSurfaces(t *testing.T) {
	needs := routeNeeds(&fakeRoutes{})
	listing := needs.routeListing()
	for _, event := range noticeroute.Events() {
		want := 2
		if !noticeroute.ReachesGateways(event) {
			want = 0
		}
		if got, ok := listing.Routes[string(event)]; !ok || len(got) != want {
			t.Fatalf("event %s reaches %v (present %v), want %d surfaces", event, got, ok, want)
		}
	}
	if _, ok := listing.Routes["phone"]; ok {
		t.Fatal("phone is listed, the daemon cannot push to paired devices")
	}
}

func TestRouteRefusesAnUnknownEventAndWritesNothing(t *testing.T) {
	routes := &fakeRoutes{}
	assertRefusal(t, routeNeeds(routes), routeInput("phone", "chat", valueOff), routes)
}

func TestRouteRefusesAnUnknownSurfaceAndWritesNothing(t *testing.T) {
	routes := &fakeRoutes{}
	assertRefusal(t, routeNeeds(routes), routeInput("approval", "sms", valueOff), routes)
}

func TestRouteRefusesAValueOtherThanOnOrOffAndWritesNothing(t *testing.T) {
	routes := &fakeRoutes{}
	assertRefusal(t, routeNeeds(routes), routeInput("approval", "chat", "maybe"), routes)
}

func TestRouteRefusesAnAppOnlyEventAndWritesNothing(t *testing.T) {
	routes := &fakeRoutes{}
	assertRefusal(t, routeNeeds(routes), routeInput("host", "chat", valueOff), routes)
	assertRefusal(t, routeNeeds(routes), routeInput("skill", "pager", valueOn), routes)
}

func assertRefusal(t *testing.T, needs Needs, input command.Input, routes *fakeRoutes) {
	t.Helper()
	_, err := needs.route(context.Background(), input)
	var refusal *clitext.RefusalError
	if !errors.As(err, &refusal) {
		t.Fatalf("route returned %v, want a refusal", err)
	}
	if routes.writes != 0 {
		t.Fatalf("a refused route wrote %d time(s)", routes.writes)
	}
}

func route(needs Needs, event, surface, value string) error {
	_, err := needs.route(context.Background(), routeInput(event, surface, value))
	return err
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
