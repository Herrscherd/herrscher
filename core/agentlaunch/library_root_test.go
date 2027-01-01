package agentlaunch

import "testing"

func TestApplyBackendRequestHandsTheLibraryRootToTheBackend(t *testing.T) {
	settings := make(map[string]string)
	applyBackendRequest(settings, Request{LibraryRoot: "/state/skill-projection/lead"}, "", nil)
	if got := settings["library-root"]; got != "/state/skill-projection/lead" {
		t.Fatalf("library-root = %q, want the session's projection root", got)
	}
}
