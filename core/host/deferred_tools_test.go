package host

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func deferringPlugin(kind string, offers bool) contracts.Plugin {
	return contracts.Plugin{Manifest: contracts.Manifest{Kind: kind, Capabilities: contracts.Capabilities{DeferredTools: offers}}}
}

func TestCheckDeferredToolsRefusesABackendThatOffersNone(t *testing.T) {
	err := checkDeferredTools(newHostMessages(), deferringPlugin("codex", false), BackendRequest{DeferredTools: true})
	if !errors.Is(err, ErrDeferredToolsUnsupported) {
		t.Fatalf("err = %v, want ErrDeferredToolsUnsupported", err)
	}
	if got := err.Error(); !strings.Contains(got, "codex") {
		t.Fatalf("refusal %q does not name the backend", got)
	}
}

func TestCheckDeferredToolsAllowsABackendThatOffersThem(t *testing.T) {
	if err := checkDeferredTools(newHostMessages(), deferringPlugin("claude", true), BackendRequest{DeferredTools: true}); err != nil {
		t.Fatalf("err = %v, want nil for an offering backend", err)
	}
}

func TestCheckDeferredToolsIsSilentWhenNotAsked(t *testing.T) {
	if err := checkDeferredTools(newHostMessages(), deferringPlugin("codex", false), BackendRequest{}); err != nil {
		t.Fatalf("err = %v, want nil when the switch is off", err)
	}
}

func TestApplyBackendRequestHandsTheSwitchToThePluginOnlyWhenAsked(t *testing.T) {
	on := make(map[string]string)
	applyBackendRequest(on, BackendRequest{DeferredTools: true}, modelRoute{})
	if on[settingDeferredTools] != "true" {
		t.Fatalf("settings = %v, want deferred-tools=true", on)
	}
	off := make(map[string]string)
	applyBackendRequest(off, BackendRequest{}, modelRoute{})
	if _, set := off[settingDeferredTools]; set {
		t.Fatalf("settings = %v, want no deferred-tools key when off", off)
	}
}
