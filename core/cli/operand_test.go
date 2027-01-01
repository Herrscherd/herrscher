package cli_test

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
)

func operandRegistry(t *testing.T, received *command.Input) *cli.Registry {
	t.Helper()
	leaf := func(verb string) command.LeafNode {
		return command.Leaf(mustName(verb), contracts.EffectWrite, func(_ context.Context, input command.Input) (contracts.Result, error) {
			*received = input
			return contracts.Result{}, nil
		}).Param("name", "", true).Operand().Param("value", "", false).Operand()
	}
	return build(t, command.Family(
		mustName("box"), contracts.RoleOperator,
		leaf("fill"),
		leaf("lock").Param("code", "", false).Secret(),
	))
}

func TestOperandsFillTheirParametersInOrder(t *testing.T) {
	cases := []struct {
		name  string
		argv  []string
		label string
		value string
	}{
		{name: "one operand", argv: []string{"red"}, label: "red"},
		{name: "two operands", argv: []string{"red", "full"}, label: "red", value: "full"},
		{name: "a flag takes its operand's place", argv: []string{"full", "--name", "red"}, label: "red", value: "full"},
		{name: "a flag between two operands", argv: []string{"--value", "full", "red"}, label: "red", value: "full"},
		{name: "flags alone", argv: []string{"--name", "red", "--value", "full"}, label: "red", value: "full"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got command.Input
			reg := operandRegistry(t, &got)
			if _, err := dispatchText(reg, append([]string{"box", "fill"}, tc.argv...)); err != nil {
				t.Fatal(err)
			}
			if got.Get("name") != tc.label || got.Get("value") != tc.value || len(got.Rest) != 0 {
				t.Fatalf("input = %+v, want name %q and value %q", got, tc.label, tc.value)
			}
		})
	}
}

func TestAnOperandTooManyIsRefusedBeforeTheCommandRuns(t *testing.T) {
	cases := []struct {
		name  string
		argv  []string
		shown string
	}{
		{name: "the extra word is named", argv: []string{"box", "fill", "red", "full", "extra"}, shown: "extra"},
		{name: "a flag and its operand both given", argv: []string{"box", "fill", "red", "full", "--name", "blue"}, shown: "full"},
		{name: "never shown next to a secret", argv: []string{"box", "lock", "red", "full", "hunter2"}, shown: cli.RedactedValue},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got command.Input
			_, err := dispatchText(operandRegistry(t, &got), tc.argv)
			if err == nil || !strings.Contains(err.Error(), tc.shown) || strings.Contains(err.Error(), "hunter2") {
				t.Fatalf("err = %v, want a refusal that shows %q", err, tc.shown)
			}
			if got.Args != nil {
				t.Fatalf("the command ran with %+v", got)
			}
		})
	}
}

func TestAMissingRequiredOperandIsStillRefused(t *testing.T) {
	var got command.Input
	if _, err := dispatchText(operandRegistry(t, &got), []string{"box", "fill"}); err == nil || !strings.Contains(err.Error(), "name") {
		t.Fatalf("err = %v, want the missing name", err)
	}
}
