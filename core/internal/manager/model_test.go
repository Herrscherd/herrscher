package manager

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func knownModels(h *Handler, ids ...string) {
	h.SetModelValidator(func(_, modelID string) error {
		for _, id := range ids {
			if id == modelID {
				return nil
			}
		}
		return errors.New("unknown model " + strconv.Quote(modelID))
	})
}

func ownedModels(h *Handler, owner map[string]string) {
	h.SetModelValidator(func(vendor, modelID string) error {
		own, ok := owner[modelID]
		if !ok {
			return errors.New("unknown model " + strconv.Quote(modelID))
		}
		if vendor != "" && vendor != own {
			return errors.New("model " + strconv.Quote(modelID) + " belongs to backend " +
				strconv.Quote(own) + ", not " + strconv.Quote(vendor))
		}
		return nil
	})
}

func TestSessionCreateRejectsVendorModelMismatch(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "")
	ownedModels(h, map[string]string{"gw-banyan-opal-5": "banyan"})
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCreateRun(localCtx(), args(
		"name", "demo", "vendor", "cedar", "model", "gw-banyan-opal-5",
	))
	if err == nil {
		t.Fatal("create accepted a cedar session carrying a banyan model")
	}
	if !strings.Contains(err.Error(), "cedar") || !strings.Contains(err.Error(), "gw-banyan-opal-5") {
		t.Fatalf("error names neither the vendor nor the model: %v", err)
	}
	if _, ok := st.FindSession("demo"); ok {
		t.Fatal("session persisted despite the vendor/model mismatch")
	}
	if len(sup.started) != 0 {
		t.Fatalf("bridge started despite the mismatch: %v", sup.started)
	}
}

func TestSessionSwitchRejectsVendorMismatchOnRetainedModel(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	ownedModels(h, map[string]string{"gw-banyan-opal-5": "banyan"})
	if err := st.AddSessionInSlot(state.Session{
		Name: "alpha", Vendor: "banyan", Cmd: "banyan", ModelID: "gw-banyan-opal-5",
	}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetSeeder(func(string, string) bool { return true })

	_, err := h.sessionSwitchRun(context.Background(), args(
		"name", "alpha", "vendor", "cedar", "cmd", "cedar", "handoff", "none",
	))
	if err == nil {
		t.Fatal("switch to cedar kept a banyan model: the session would silently run on the local login")
	}
	if !strings.Contains(err.Error(), "cedar") || !strings.Contains(err.Error(), "gw-banyan-opal-5") {
		t.Fatalf("error names neither the vendor nor the model: %v", err)
	}
	if got, _ := st.FindSession("alpha"); got.Vendor != "banyan" || got.ModelID != "gw-banyan-opal-5" {
		t.Fatalf("state mutated on a refused switch: %+v", got)
	}
	if len(sup.restarted) != 0 {
		t.Fatalf("restarted on a refused switch: %+v", sup.restarted)
	}
}

func TestSessionSwitchAcceptsMatchingVendorAndModel(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	ownedModels(h, map[string]string{"gw-banyan-opal-5": "banyan", "gum-5.5": "cedar"})
	if err := st.AddSessionInSlot(state.Session{
		Name: "alpha", Vendor: "banyan", Cmd: "banyan", ModelID: "gw-banyan-opal-5",
	}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetSeeder(func(string, string) bool { return true })

	if _, err := h.sessionSwitchRun(context.Background(), args(
		"name", "alpha", "vendor", "cedar", "cmd", "cedar", "model", "gum-5.5", "handoff", "none",
	)); err != nil {
		t.Fatalf("consistent vendor+model switch refused: %v", err)
	}
	if got, _ := st.FindSession("alpha"); got.Vendor != "cedar" || got.ModelID != "gum-5.5" {
		t.Fatalf("switch not applied: %+v", got)
	}
}

func TestSessionCreatePersistsModelID(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	knownModels(h, "gw-banyan-opal-5")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "model", "gw-banyan-opal-5")); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("demo")
	if !ok {
		t.Fatal("session not persisted")
	}
	if sess.ModelID != "gw-banyan-opal-5" {
		t.Fatalf("persisted ModelID = %q, want the created model", sess.ModelID)
	}
}

func TestSessionCreateAdoptedChannelPersistsModelID(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	knownModels(h, "gw-banyan-opal-5")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "channel-id", "123", "model", "gw-banyan-opal-5")); err != nil {
		t.Fatalf("create with an adopted channel: %v", err)
	}
	sess, ok := st.FindSession("demo")
	if !ok {
		t.Fatal("session not persisted")
	}
	if sess.ChannelID != "123" {
		t.Fatalf("session not bound to the adopted channel: %+v", sess)
	}
	if sess.ModelID != "gw-banyan-opal-5" {
		t.Fatalf("persisted ModelID = %q, want the created model", sess.ModelID)
	}
}

func TestSessionCreateForumPersistsModelID(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "forum")
	knownModels(h, "gw-banyan-opal-5")
	if err := st.SetHome(state.HomeRef{ID: "forum1", Type: "forum"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "model", "gw-banyan-opal-5")); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("demo")
	if !ok {
		t.Fatal("session not persisted")
	}
	if sess.Type != "forum" {
		t.Fatalf("expected the forum construction site, got type %q", sess.Type)
	}
	if sess.ModelID != "gw-banyan-opal-5" {
		t.Fatalf("persisted ModelID = %q, want the created model", sess.ModelID)
	}
}

func TestSessionCreateRejectsUnknownModel(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "")
	knownModels(h, "gw-banyan-opal-5")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "model", "gw-banyan-opal-4"))
	if err == nil {
		t.Fatal("create accepted an unknown model id")
	}
	if !strings.Contains(err.Error(), "gw-banyan-opal-4") {
		t.Fatalf("error does not name the model: %v", err)
	}
	if _, ok := st.FindSession("demo"); ok {
		t.Fatal("session persisted despite the unknown model")
	}
	if len(sup.started) != 0 {
		t.Fatalf("bridge started despite the unknown model: %v", sup.started)
	}
}

func TestSessionCreateWithoutModelIsAccepted(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	knownModels(h, "gw-banyan-opal-5")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo")); err != nil {
		t.Fatalf("legacy create (no model) refused: %v", err)
	}
	if sess, _ := st.FindSession("demo"); sess.ModelID != "" {
		t.Fatalf("ModelID = %q, want empty", sess.ModelID)
	}
}

func TestSessionSwitchWithoutModelKeepsCurrentModel(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	knownModels(h, "gw-banyan-opal-5")
	if err := st.AddSessionInSlot(state.Session{
		Name: "alpha", Vendor: "banyan", Cmd: "banyan", ModelID: "gw-banyan-opal-5",
	}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetSeeder(func(string, string) bool { return true })

	if _, err := h.sessionSwitchRun(context.Background(), args(
		"name", "alpha", "vendor", "banyan", "cmd", "banyan --effort high", "handoff", "none",
	)); err != nil {
		t.Fatalf("switch: %v", err)
	}
	got, _ := st.FindSession("alpha")
	if got.ModelID != "gw-banyan-opal-5" {
		t.Fatalf("ModelID = %q after a switch with no --model, want it kept", got.ModelID)
	}
	if len(sup.restarted) != 1 || sup.restarted[0].ModelID != "gw-banyan-opal-5" {
		t.Fatalf("restart must carry the kept model: %+v", sup.restarted)
	}
}

func TestSessionSwitchEmptyModelClearsIt(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	knownModels(h, "gw-banyan-opal-5")
	if err := st.AddSessionInSlot(state.Session{
		Name: "alpha", Vendor: "banyan", Cmd: "banyan", ModelID: "gw-banyan-opal-5",
	}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetSeeder(func(string, string) bool { return true })

	if _, err := h.sessionSwitchRun(context.Background(), args(
		"name", "alpha", "vendor", "cedar", "cmd", "cedar", "model", "", "handoff", "none",
	)); err != nil {
		t.Fatalf("switch: %v", err)
	}
	if got, _ := st.FindSession("alpha"); got.ModelID != "" {
		t.Fatalf("ModelID = %q, want cleared by an explicit empty --model", got.ModelID)
	}
}

func TestSessionSwitchRejectsUnknownModel(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	knownModels(h, "gw-banyan-opal-5")
	if err := st.AddSessionInSlot(state.Session{
		Name: "alpha", Vendor: "banyan", Cmd: "banyan", ModelID: "gw-banyan-opal-5",
	}, nil); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionSwitchRun(context.Background(), args(
		"name", "alpha", "vendor", "banyan", "cmd", "banyan", "model", "nope", "handoff", "none",
	))
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("switch error = %v, want one naming the unknown model", err)
	}
	if got, _ := st.FindSession("alpha"); got.ModelID != "gw-banyan-opal-5" {
		t.Fatalf("state mutated on a refused switch: %+v", got)
	}
	if len(sup.restarted) != 0 {
		t.Fatalf("restarted on a refused switch: %+v", sup.restarted)
	}
}

func TestSessionSwitchRollbackRestoresModelID(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	knownModels(h, "gw-banyan-opal-5", "native-gum")
	if err := st.AddSessionInSlot(state.Session{
		Name: "gamma", Vendor: "banyan", Cmd: "banyan", ModelID: "gw-banyan-opal-5", ResumeToken: "tok-old",
	}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetSeeder(func(string, string) bool { return true })
	sup.stopErrs = []error{errors.New("boom")}

	if _, err := h.sessionSwitchRun(context.Background(), args(
		"name", "gamma", "vendor", "cedar", "cmd", "cedar", "model", "native-gum", "handoff", "none",
	)); err == nil {
		t.Fatal("expected an error when the restart fails")
	}
	got, _ := st.FindSession("gamma")
	if got.ModelID != "gw-banyan-opal-5" {
		t.Fatalf("ModelID = %q after rollback, want the prior model restored", got.ModelID)
	}
	if len(sup.restarted) != 2 || sup.restarted[1].ModelID != "gw-banyan-opal-5" {
		t.Fatalf("rollback restart must carry the prior model: %+v", sup.restarted)
	}
}
