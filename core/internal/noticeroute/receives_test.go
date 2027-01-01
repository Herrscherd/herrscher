package noticeroute

import (
	"slices"
	"testing"
)

func TestAGatewayReceivesEveryDeliveryUnderDefaultRoutes(t *testing.T) {
	want := []Delivery{DeliverMessages, DeliverApprovals, DeliverTurns, DeliverCI}
	if got := (Policy{}).Receives("chat", true); !slices.Equal(got, want) {
		t.Fatalf("receives = %v, want %v", got, want)
	}
}

func TestASwitchedOffGatewayReceivesNothing(t *testing.T) {
	got := (Policy{}).Receives("chat", false)
	if got == nil || len(got) != 0 {
		t.Fatalf("receives = %#v, want an empty non-nil list", got)
	}
}

func TestAnAppOnlyAskDropsApprovalsFromTheDeliveries(t *testing.T) {
	got := Policy{Ask: AskApp}.Receives("chat", true)
	if slices.Contains(got, DeliverApprovals) {
		t.Fatalf("receives = %v, want no approvals under ask app", got)
	}
	if !slices.Contains(got, DeliverMessages) {
		t.Fatalf("receives = %v, want messages still delivered", got)
	}
}

func TestACutTurnRouteDropsTurnsOnlyForItsSurface(t *testing.T) {
	policy := Policy{}.With(Turn, "chat", false)
	if slices.Contains(policy.Receives("chat", true), DeliverTurns) {
		t.Fatal("a gateway cut from turns still receives turns")
	}
	if !slices.Contains(policy.Receives("pager", true), DeliverTurns) {
		t.Fatal("cutting turns on chat dropped them on pager")
	}
}

func TestACutPullRequestRouteDropsCIOnlyForItsSurface(t *testing.T) {
	policy := Policy{}.With(PullRequest, "chat", false)
	if slices.Contains(policy.Receives("chat", true), DeliverCI) {
		t.Fatal("a gateway cut from pull requests still receives ci")
	}
	if !slices.Contains(policy.Receives("pager", true), DeliverCI) {
		t.Fatal("cutting pull requests on chat dropped them on pager")
	}
}

func TestDeliveriesKeepTheirOrder(t *testing.T) {
	policy := Policy{Ask: AskApp}.With(Turn, "chat", false)
	want := []Delivery{DeliverMessages, DeliverCI}
	if got := policy.Receives("chat", true); !slices.Equal(got, want) {
		t.Fatalf("receives = %v, want %v", got, want)
	}
}
