// Package usagecmd declares the command that reports what was spent and what is left.
package usagecmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/usage"
)

// Name is the name of the command.
const Name = "usage"

// Parameters of the command.
const (
	ParamRange   = "range"
	ParamAccount = "account"
	ParamVendor  = "vendor"
)

// Report answers the usage a query covers.
type Report func(ctx context.Context, query usage.Query) usage.Snapshot

// Leaf declares the command over the report it answers.
func Leaf(report Report) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(Name)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		query, err := queryOf(input)
		if err != nil {
			return contracts.Result{}, err
		}
		raw, encodeErr := usage.Encode(report(ctx, query))
		return cli.Data(string(raw), encodeErr)
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads).Bound(usage.MaxLimitsTimeout).
		ValueParam(ParamRange, clitext.CmdParamUsageRange, false).
		ValueParam(ParamAccount, clitext.CmdParamUsageAccount, false).
		ValueParam(ParamVendor, clitext.CmdParamUsageVendor, false), nil
}

// Parse reads the arguments of the command against its declaration, without asking for any report.
func Parse(messages *clitext.Messages, args []string) (contracts.Input, error) {
	node, err := Leaf(nil)
	if err != nil {
		return contracts.Input{}, err
	}
	_, input, err := cli.ParseNode(messages, node, append([]string{Name}, args...))
	return input, err
}

// Range is the period the input asks for, the default one when it names none.
func Range(input contracts.Input) (usage.Range, error) {
	text, given := input.Lookup(ParamRange)
	if !given {
		return usage.DefaultRange(), nil
	}
	if text == "" {
		return 0, usage.ErrEmptyValue
	}
	return usage.ParseRange(text)
}

func queryOf(input contracts.Input) (usage.Query, error) {
	rng, err := Range(input)
	if err != nil {
		return usage.Query{}, err
	}
	key, err := accountOf(input)
	if err != nil {
		return usage.Query{}, err
	}
	vendor, given := input.Lookup(ParamVendor)
	if given && vendor == "" {
		return usage.Query{}, usage.ErrEmptyValue
	}
	return usage.Query{Range: rng, Account: key, Vendor: vendor}, nil
}

func accountOf(input contracts.Input) (usage.AccountKey, error) {
	text, given := input.Lookup(ParamAccount)
	if given && text == "" {
		return usage.AccountKey{}, usage.ErrEmptyValue
	}
	return usage.ParseAccountKey(text)
}
