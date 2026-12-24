package usagecmd

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestTheParametersRefuseEmptyValues(t *testing.T) {
	for _, param := range []string{ParamRange, ParamAccount, ParamVendor} {
		if _, err := queryOf(contracts.Input{Args: map[string]string{param: ""}}); !errors.Is(err, usage.ErrEmptyValue) {
			t.Errorf("empty %s error = %v, want ErrEmptyValue", param, err)
		}
	}
}

func TestWithoutParameterTheQueryCoversEveryAccountOverTheDefaultRange(t *testing.T) {
	query, err := queryOf(contracts.Input{})
	if err != nil || query != (usage.Query{Range: usage.DefaultRange()}) {
		t.Fatalf("query = %+v, %v; want the default range alone", query, err)
	}
}
