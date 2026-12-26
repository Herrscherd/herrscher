package manager

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionVerbsRenderInTheOperatorLanguage(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	h.SetLanguageSource(speaking(i18n.French))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "demo", ChannelID: "c1", Type: "text"}, nil); err != nil {
		t.Fatal(err)
	}
	if out, err := plain(h.sessionRenameRun(context.Background(), args("name", "demo", "to", "neuf"))); err != nil || out != "✎ Session **demo** renommée en **neuf**." {
		t.Fatalf("rename in French: out=%q err=%v", out, err)
	}
}
