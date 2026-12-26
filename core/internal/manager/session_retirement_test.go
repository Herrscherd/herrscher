package manager

import (
	"context"
	"strings"
	"testing"
)

func TestClosingASessionAddsTheRetirementSentence(t *testing.T) {
	h, _, _ := projectRepoHandler(t)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "alpha", "project", "app")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	var planned []string
	h.SetRetirement(func(_ context.Context, session string) func(context.Context) string {
		planned = append(planned, session)
		return func(context.Context) string { return "retired-sentence" }
	})

	out, err := h.sessionCloseRun(localCtx(), args("name", "alpha"))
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
	if _, err := h.sessionCreateRun(localCtx(), args("name", "alpha", "project", "app")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	h.SetRetirement(func(context.Context, string) func(context.Context) string {
		t.Error("the retirement was planned on a close the forge already retires")
		return nil
	})

	if _, err := h.sessionCloseRun(WithoutRetirement(localCtx()), args("name", "alpha")); err != nil {
		t.Fatalf("close alpha: %v", err)
	}
}
