package sessioncmd

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
)

func TestClosingASessionAddsTheRetirementSentence(t *testing.T) {
	h, _, _ := projectRepoHandler(t)
	if _, err := h.needs().create(localCtx(), args("name", "alpha", "project", "app")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	var planned []string
	h.retirement = func(_ context.Context, session string) func(context.Context) string {
		planned = append(planned, session)
		return func(context.Context) string { return "retired-sentence" }
	}

	out, err := h.needs().close(localCtx(), args("name", "alpha"))
	if err != nil {
		t.Fatalf("close alpha: %v", err)
	}
	if len(planned) != 1 || planned[0] != "alpha" {
		t.Fatalf("planned = %v, want alpha once", planned)
	}
	text, ok := out.Data().(string)
	if !ok || !strings.Contains(text, "retired-sentence") {
		t.Fatalf("close answer = %q, want the retirement sentence", text)
	}
}

func TestClosingWithoutRetirementSkipsThePlanner(t *testing.T) {
	h, _, _ := projectRepoHandler(t)
	if _, err := h.needs().create(localCtx(), args("name", "alpha", "project", "app")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	h.retirement = func(context.Context, string) func(context.Context) string {
		t.Error("the retirement was planned on a close the forge already retires")
		return nil
	}

	if _, err := h.needs().close(lifecycle.WithoutRetirement(localCtx()), args("name", "alpha")); err != nil {
		t.Fatalf("close alpha: %v", err)
	}
}
