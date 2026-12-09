//go:build !windows

package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func linkSpecForRequestTest(family string) contracts.OperationSpec {
	return contracts.OperationSpec{
		Name:   "link",
		Effect: contracts.EffectAdmin,
		Params: []contracts.OperationParam{
			{Name: family, Role: contracts.ParamTarget, Required: true},
			{Name: "meeting", Role: contracts.ParamValue, Required: true},
			{Name: "session", Role: contracts.ParamValue, Required: true},
		},
	}
}

func TestAValueParamIsAFlagAndOnlyTheTargetTakesAWord(t *testing.T) {
	const family = "alpha"
	verbs := &connectorVerbs{}
	spec := linkSpecForRequestTest(family)

	request, err := verbs.request(spec, contracts.Input{
		Rest: []string{"acct"},
		Args: map[string]string{"meeting": "m1", "session": "s1"},
	})
	if err != nil {
		t.Fatalf("link <account> --meeting --session: %v", err)
	}
	if request.Target != "acct" {
		t.Fatalf("target = %q, want acct", request.Target)
	}
	if request.Values["meeting"] != "m1" || request.Values["session"] != "s1" {
		t.Fatalf("values = %v, want meeting m1 and session s1", request.Values)
	}
}

func TestThePositionalLinkFormIsRefusedAsMixedForms(t *testing.T) {
	verbs := &connectorVerbs{}
	spec := linkSpecForRequestTest("alpha")

	_, err := verbs.request(spec, contracts.Input{Rest: []string{"acct", "m1", "s1"}})
	if !errors.Is(err, errConnectorMixedForms) {
		t.Fatalf("link <account> <meeting> <session>: err = %v, want errConnectorMixedForms", err)
	}
}
