package agentlaunch

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/envx"
)

func TestSeedBackendCarriesTheSessionIdentity(t *testing.T) {
	settings := make(map[string]string)
	applyBackendRequest(settings, Request{Session: "first"}, "", nil)
	want := backend.EncodeEnvSetting(map[string]string{envx.SessionVar: "first"})
	if settings["env"] != want {
		t.Fatalf("env setting %q, want %q", settings["env"], want)
	}
}

func TestSeedBackendCarriesTheSessionToken(t *testing.T) {
	settings := make(map[string]string)
	applyBackendRequest(settings, Request{Session: "first", SessionToken: "tok-first"}, "", nil)
	want := backend.EncodeEnvSetting(map[string]string{envx.SessionVar: "first", envx.SessionTokenVar: "tok-first"})
	if settings["env"] != want {
		t.Fatalf("env setting %q, want the session and its token %q", settings["env"], want)
	}
}
