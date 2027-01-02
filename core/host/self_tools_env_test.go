package host

import (
	"slices"
	"testing"
)

func TestTheSelfToolsBridgeEnvStaysOutOfACutSession(t *testing.T) {
	shared := func() []string { return []string{"SHARED=1"} }
	selfTools := func() []string { return []string{"HERRSCHER_SELF_TOOLS_BYTES=128"} }
	bridgeEnv := bridgeEnvOf(shared, selfTools, func(session string) bool { return session == "cut" })
	if got := bridgeEnv("cut"); !slices.Equal(got, []string{"SHARED=1"}) {
		t.Fatalf("env of the cut session = %q, want only the shared env", got)
	}
	if got := bridgeEnv("other"); !slices.Equal(got, []string{"SHARED=1", "HERRSCHER_SELF_TOOLS_BYTES=128"}) {
		t.Fatalf("env of another session = %q, want the self tools added", got)
	}
}

func TestSelfToolsBridgeEnvIsEmptyWithoutMeasuredBytes(t *testing.T) {
	if got := selfToolsBridgeEnv(0, "core"); got != nil {
		t.Fatalf("self tools env without bytes = %q, want none", got)
	}
}
