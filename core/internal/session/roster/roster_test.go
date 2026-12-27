package roster_test

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/roster"
)

func TestAnUnknownSessionIsNamedInTheTextAndInTheNotice(t *testing.T) {
	missing := &roster.NotFoundError{Name: "revue"}
	if got := missing.Error(); got != `no session named "revue"` {
		t.Fatalf("Error() = %q", got)
	}
	notice := missing.Notice()
	if notice.Code != contracts.CodeSessionNotFound || len(notice.Args) != 1 {
		t.Fatalf("notice = %v with %d args, want CodeSessionNotFound with one", notice.Code.Key(), len(notice.Args))
	}
	if arg := notice.Args[0]; arg.Name() != "Name" || arg.Value() != "revue" {
		t.Fatalf("arg = %s=%v, want Name=revue", arg.Name(), arg.Value())
	}
}
