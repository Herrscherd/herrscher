package manager

import (
	"context"
	"testing"
)

func switchTo(h *Handler, vendor, cmd, model string) error {
	_, err := h.sessionSwitchRun(context.Background(), args("name", "s1", "vendor", vendor, "cmd", cmd, "model", model, "handoff", "none"))
	return err
}

func TestSwitchModelWithinTheVendorKeepsTheConversation(t *testing.T) {
	h, sup, st := switchGuardHandler(t, nil, nil)
	if err := st.SetResumeToken("s1", "tok-1"); err != nil {
		t.Fatal(err)
	}

	if err := switchTo(h, "banyan", "banyan --model m2", "m2"); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("s1")
	if sess.ResumeToken != "tok-1" {
		t.Fatalf("ResumeToken = %q, a model change in the same vendor must keep the conversation", sess.ResumeToken)
	}
	if sess.ModelID != "m2" || len(sup.restarted) != 1 {
		t.Fatalf("model %q, restarts %d: the model must apply and the session restart", sess.ModelID, len(sup.restarted))
	}
}

func TestSwitchToAnotherVendorStartsANewConversation(t *testing.T) {
	h, _, st := switchGuardHandler(t, nil, nil)
	if err := st.SetResumeToken("s1", "tok-1"); err != nil {
		t.Fatal(err)
	}

	if err := switchTo(h, "cedar", "cedar", "gum"); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("s1"); sess.ResumeToken != "" {
		t.Fatalf("ResumeToken = %q, a vendor change must not carry the conversation over", sess.ResumeToken)
	}
}
