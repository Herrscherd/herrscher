package main

import (
	"slices"
	"testing"
)

func TestModelContextAdmitsOnlyPlainText(t *testing.T) {
	t.Parallel()
	if !modelContext.known() {
		t.Fatal("the model context reason is not a known reason")
	}
	if !modelContext.admits(shapeModel) {
		t.Fatal("the model context reason refuses the text built for the model")
	}
	for _, kind := range []shape{shapeOther, shapeSentinel, shapeError, shapeStatus} {
		if modelContext.admits(kind) {
			t.Fatalf("the model context reason admits shape %d", kind)
		}
	}
}

func TestModelContextIsBoundToItsBuilder(t *testing.T) {
	t.Parallel()
	built := collectMutant(t, "core/internal/session/lifecycle", "handoff.go", "package lifecycle\n\nfunc build() string {\n\tvar text strings.Builder\n\ttext.WriteString(\"[Conversation resumed after a model change. Context of the earlier thread below; continue it.]\\n\")\n\tfmt.Fprintf(&text, \"(%d earlier turns elided)\\n\", 3)\n\treturn text.String()\n}\n")
	if got := textsOf(built["core/internal/session/lifecycle"]); len(got) != 0 {
		t.Fatalf("the context built for the model in its builder was reported: %q", got)
	}
	shown := collectMutant(t, "core/internal/session/lifecycle", "handoff.go", "package lifecycle\n\nfunc show() {\n\tfmt.Fprintf(os.Stderr, \"(%d earlier turns elided)\\n\", 3)\n}\n")
	if got := textsOf(shown["core/internal/session/lifecycle"]); !slices.Equal(got, []string{"(%d earlier turns elided)\n"}) {
		t.Fatalf("the same text printed to a display stream was exempt: got %q", got)
	}
}
