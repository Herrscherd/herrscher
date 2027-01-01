package host

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const testChatWait = time.Second

func gatewayFamilyFor(t *testing.T, boot []string) gatewayFamily {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return gatewayFamily{store: st, sessions: &sessionTable{messages: clitext.NewMessages()}, boot: boot, chatWait: testChatWait}
}

func TestNewSessionsKeepTheBootDefaultsUntilAChoiceIsSaved(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	got := surfacesForNewSession(st, []string{"pager"}, []string{"pager", "chat"})
	if len(got) != 1 || got[0] != "pager" {
		t.Fatalf("surfaces = %v, want the boot default mail", got)
	}
}

func TestASavedChoiceReplacesTheBootDefaults(t *testing.T) {
	family := gatewayFamilyFor(t, []string{"pager"})
	saveSurfaces(t, family.store, []string{"chat"})
	got := surfacesForNewSession(family.store, family.boot, []string{"chat", "pager"})
	if len(got) != 1 || got[0] != "chat" {
		t.Fatalf("surfaces = %v, want the saved chat", got)
	}
}

func TestAnUnpluggedSavedGatewayIsIgnoredSilently(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	saveSurfaces(t, st, []string{"chat", "ghost"})
	got := surfacesForNewSession(st, nil, []string{"chat"})
	if len(got) != 1 || got[0] != "chat" {
		t.Fatalf("surfaces = %v, want chat only", got)
	}
}

func TestASavedAppOnlyChoiceBindsNoGateway(t *testing.T) {
	family := gatewayFamilyFor(t, []string{"chat"})
	saveSurfaces(t, family.store, []string{})
	if got := family.surfaces(); len(got) != 0 {
		t.Fatalf("surfaces = %v, want none", got)
	}
}

func TestAnUnknownGatewayIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	family := gatewayFamilyFor(t, nil)
	if _, err := family.parseSurfaces("chat,ghost"); err == nil {
		t.Fatal("parseSurfaces accepted an unplugged gateway")
	}
	if family.store.DefaultGateways().Chosen {
		t.Fatal("a refused gateway was saved")
	}
}

func TestAnUnknownAskIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	family := gatewayFamilyFor(t, nil)
	if _, _, err := family.validatedDefaults("app", "sometimes"); err == nil {
		t.Fatal("validatedDefaults accepted the ask sometimes")
	}
	if policy := family.store.NoticePolicy(); policy.Ask != noticeroute.AskEverywhere {
		t.Fatalf("ask = %q after a refusal, want everywhere", policy.Ask)
	}
}

func TestGatewayListJSONCarriesDefaultsAndEmptyLists(t *testing.T) {
	family := gatewayFamilyFor(t, nil)
	listing, err := family.listing(operatorContext())
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(listing)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{`"defaults":{"surfaces":[],"ask":"everywhere"}`, `"gateways":[]`} {
		if !strings.Contains(text, want) {
			t.Fatalf("list JSON %s lacks %s", text, want)
		}
	}
}

func TestApprovalIsAskedOnlyWhereTheRoutesAllowIt(t *testing.T) {
	cases := []struct {
		name    string
		policy  noticeroute.Policy
		origin  noticeroute.Origin
		surface string
		want    bool
	}{
		{"everywhere asks every surface", noticeroute.Policy{}, noticeroute.Origin{}, "pager", true},
		{"a cut approval is not asked on its surface", noticeroute.Policy{}.With(noticeroute.Approval, "pager", false), noticeroute.Origin{}, "pager", false},
		{"app asks no surface", noticeroute.Policy{Ask: noticeroute.AskApp}, noticeroute.Origin{}, "chat", false},
		{"active asks the origin surface", noticeroute.Policy{Ask: noticeroute.AskActive}, noticeroute.Origin{Surface: "chat", Known: true}, "chat", true},
		{"active skips another surface", noticeroute.Policy{Ask: noticeroute.AskActive}, noticeroute.Origin{Surface: "chat", Known: true}, "pager", false},
		{"active asks no gateway for an answer from the app", noticeroute.Policy{Ask: noticeroute.AskActive}, noticeroute.Origin{Known: true}, "chat", false},
		{"active asks every surface when the origin is unknown", noticeroute.Policy{Ask: noticeroute.AskActive}, noticeroute.Origin{}, "pager", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := asksPlace(tc.policy, tc.origin, noticeroute.Place{Surface: tc.surface}); got != tc.want {
				t.Fatalf("asksPlace = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestApprovalIsNotAskedInASalonThatCutsApprovals(t *testing.T) {
	alpha := noticeroute.Place{Surface: "chat", Project: "alpha"}
	beta := noticeroute.Place{Surface: "chat", Project: "beta"}
	policy := noticeroute.Policy{}.WithPlace(alpha, []noticeroute.PlaceSetting{{Stream: noticeroute.StreamApprovals, Receives: false}})
	if asksPlace(policy, noticeroute.Origin{}, alpha) {
		t.Fatal("an approval was asked in the salon that cut approvals")
	}
	if !asksPlace(policy, noticeroute.Origin{}, beta) {
		t.Fatal("an approval was not asked in another project's salon")
	}
}

func TestAnUnknownPlaceStreamIsRefusedWithoutWriting(t *testing.T) {
	family := gatewayFamilyFor(t, []string{"chat"})
	if _, err := family.placeSettings(placeInput(map[string]string{"messages": "sometimes"})); err == nil {
		t.Fatal("placeSettings accepted the value sometimes")
	}
	if cuts := family.store.NoticePolicy().Cut; len(cuts) != 0 {
		t.Fatalf("cuts = %v after a refusal, want none", cuts)
	}
}

func TestPlaceSettingsReadOnlyTheStreamsGiven(t *testing.T) {
	family := gatewayFamilyFor(t, []string{"chat"})
	got, err := family.placeSettings(placeInput(map[string]string{"turns": "off", "messages": "on"}))
	if err != nil {
		t.Fatal(err)
	}
	want := []noticeroute.PlaceSetting{{Stream: noticeroute.StreamMessages, Receives: true}, {Stream: noticeroute.StreamTurns, Receives: false}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("settings = %v, want %v", got, want)
	}
}

func placeInput(args map[string]string) command.Input {
	return command.Input{Args: args}
}

func saveSurfaces(t *testing.T, st *state.State, surfaces []string) {
	t.Helper()
	must(t, st.ChangeDefaultGateways(func(current state.GatewayDefaults) state.GatewayDefaults {
		current.Surfaces, current.Chosen = surfaces, true
		return current
	}))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
