package uicmd

import (
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/ui"
)

const darkTheme = `{ "theme" : "dark" }`

func TestTheProfileIsPrintedByteForByte(t *testing.T) {
	built := newRig(t)
	if got := built.answer(t, nil, groupProfile, verbGet); got != "" {
		t.Fatalf("get before any set = %q, want nothing", got)
	}
	if got, want := built.answer(t, map[string]string{paramProfile: darkTheme}, groupProfile, verbSet), ui.Content(darkTheme).Revision(); got != want {
		t.Fatalf("set = %q, want the revision %s", got, want)
	}
	if got := built.answer(t, nil, groupProfile, verbGet); got != darkTheme {
		t.Fatalf("get = %q, want the profile byte for byte", got)
	}
}

func TestTheProfileComesWithItsRevisionWhenAsked(t *testing.T) {
	const light, garbage = `{"theme":"light"}`, "not json {"
	for name, tc := range map[string]struct{ stored, want string }{
		"absent":     {"", `{"revision":"` + ui.Content(nil).Revision() + `","profile":null}`},
		"readable":   {light, `{"revision":"` + ui.Content(light).Revision() + `","profile":` + light + `}`},
		"unreadable": {garbage, `{"revision":"` + ui.Content(garbage).Revision() + `","profile":null,"unreadable":true}`},
	} {
		t.Run(name, func(t *testing.T) {
			built := newRig(t)
			if tc.stored != "" {
				storeProfile(t, built, tc.stored)
			}
			if got := built.answer(t, map[string]string{paramRevision: "true"}, groupProfile, verbGet); got != tc.want {
				t.Fatalf("get --revision = %s, want %s", got, tc.want)
			}
		})
	}
}

func storeProfile(t *testing.T, built *rig, profile string) {
	t.Helper()
	if err := os.MkdirAll(built.profilesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(built.profilesDir, hex.EncodeToString([]byte("alex"))+".json"), []byte(profile), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestIfRevisionGuardsTheProfile(t *testing.T) {
	built := newRig(t)
	built.answer(t, map[string]string{paramProfile: darkTheme}, groupProfile, verbSet)
	stale := map[string]string{paramProfile: `{}`, paramIfRevision: "stale"}
	for _, verb := range []string{verbSet, verbReset} {
		if _, err := built.run(t, stale, groupProfile, verb); !errors.Is(err, ui.ErrProfileStale) {
			t.Fatalf("%s with a stale revision = %v, want %v", verb, err, ui.ErrProfileStale)
		}
	}
	built.answer(t, map[string]string{paramIfRevision: ui.Content(darkTheme).Revision()}, groupProfile, verbReset)
	if got := built.answer(t, nil, groupProfile, verbGet); got != "" {
		t.Fatalf("get after reset = %q, want nothing", got)
	}
}
