package bridge

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestSetAsideCopiesLogTheNoticeThatTheSessionNoLongerLoadsThem(t *testing.T) {
	var logged bytes.Buffer
	session := newSkillSession(slog.New(slog.NewTextHandler(&logged, nil)), nil, t.TempDir(), nil)
	session.reportSetAside([]string{"web"})
	const notice = "skill copies set aside: moved out of the session folder and kept, the session no longer loads them"
	if !strings.Contains(logged.String(), notice) {
		t.Fatalf("log = %q, want the notice %q", logged.String(), notice)
	}
}
