package manager

import (
	"context"
	"testing"
	"time"
)

func TestTrackedConsentQuestionReleasesTheMCPSlot(t *testing.T) {
	h, _ := refreshHandler(t)
	otherGot := make(chan bool, 1)
	h.SetTrackedConsent(func(_ context.Context, _, _ string) bool {
		go func() {
			_, leave, err := h.enterMCP(context.Background())
			if err == nil {
				leave()
			}
			otherGot <- err == nil
		}()
		select {
		case got := <-otherGot:
			return got
		case <-time.After(5 * time.Second):
			return false
		}
	})
	ctx, leave, err := h.enterMCP(t.Context())
	if err != nil {
		t.Fatalf("enterMCP = %v", err)
	}
	defer leave()
	if !h.askTrackedConsent(ctx, "s1", ".mcp.json") {
		t.Fatal("another session could not take the MCP slot while the operator was asked")
	}
}
