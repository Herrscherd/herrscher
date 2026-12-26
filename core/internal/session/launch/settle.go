package launch

import (
	"cmp"
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Payment is who a new session on Host is set to spend on: Asked is the account its caller named, Planned the one PlanAccount returned.
type Payment struct {
	Host    string
	Asked   string
	Planned string
}

// Settlement is what a new session starts on, with the notices its channel is owed.
type Settlement struct {
	Runtime Runtime
	Account string
	Notices []contracts.Notice
}

// Settle moves a new session off an account without quota or a provider that is down, when its caller and its agent left the choice open.
func (c *Chooser) Settle(ctx context.Context, runtime Runtime, payment Payment) Settlement {
	settled := Settlement{Runtime: runtime, Account: payment.Planned}
	exhausted := false
	if payment.Host == "" && payment.Asked == "" && c.needs.Accounts.MaySwitch() && !c.agentHoldsAccount(runtime.Agent) {
		settled, exhausted = c.balance(ctx, settled)
	}
	profile := c.profile(runtime.Agent)
	switch {
	case profile.FallbackModel == "":
	case exhausted:
		settled.Runtime, _ = c.takeFallback(ctx, runtime, profile)
	case payment.Host == "":
		return c.leaveOutage(ctx, settled, profile)
	}
	return settled
}

func (c *Chooser) agentHoldsAccount(agent string) bool {
	profile := c.profile(agent)
	return profile.Account != "" || profile.KeepsAccount
}

func (c *Chooser) balance(ctx context.Context, planned Settlement) (Settlement, bool) {
	vendor, err := c.Vendor(ctx, planned.Runtime)
	if err != nil {
		c.needs.Log.WarnContext(ctx, "account fallback skipped, vendor not resolved", "err", err)
		return planned, false
	}
	if c.needs.Accounts.CallerHasOwnKey(ctx, vendor) {
		planned.Account = ""
		return planned, false
	}
	found := c.needs.Accounts.Balance(ctx, vendor, planned.Account)
	switch found.Outcome {
	case Switched:
		return c.switchAccount(ctx, planned, found), false
	case Exhausted:
		planned.Notices = append(planned.Notices, contracts.Notice{Code: contracts.CodeAccountNoQuota, Args: []contracts.Arg{contracts.Text("Backend", vendor), contracts.Text("Account", found.From)}})
		return planned, true
	case Kept:
	}
	return planned, false
}

func (c *Chooser) switchAccount(ctx context.Context, planned Settlement, found Balance) Settlement {
	if err := c.checkAccount(ctx, planned.Runtime, "", found.To); err != nil {
		c.needs.Log.WarnContext(ctx, "account fallback target refused, planned account kept", "err", err)
		return planned
	}
	planned.Account = found.To
	planned.Notices = append(planned.Notices, contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", found.From), contracts.Text("To", found.To)}})
	return planned
}

func (c *Chooser) leaveOutage(ctx context.Context, settled Settlement, profile Profile) Settlement {
	current := c.vendorAsked(settled.Runtime)
	next := cmp.Or(profile.FallbackVendor, current)
	if next == current || !c.down(current) {
		return settled
	}
	if c.down(next) {
		settled.Notices = append(settled.Notices, contracts.Notice{Code: contracts.CodeAgentFallbackDown, Args: []contracts.Arg{contracts.Text("Vendor", current), contracts.Text("FallbackVendor", next)}})
		return settled
	}
	runtime, taken := c.takeFallback(ctx, settled.Runtime, profile)
	if !taken {
		return settled
	}
	c.needs.Log.WarnContext(ctx, "agent fallback model taken, its vendor is down", "agent", runtime.Agent, "vendor", current, "model", profile.FallbackModel, "fallback_vendor", next)
	settled.Runtime = runtime
	settled.Notices = append(settled.Notices, contracts.Notice{Code: contracts.CodeAgentVendorDown, Args: []contracts.Arg{contracts.Text("Vendor", current), contracts.Text("Model", profile.FallbackModel)}})
	return settled
}

func (c *Chooser) takeFallback(ctx context.Context, runtime Runtime, profile Profile) (Runtime, bool) {
	vendor := cmp.Or(profile.FallbackVendor, c.vendorAsked(runtime))
	if err := c.checkModel(ctx, vendor, profile.FallbackModel); err != nil {
		c.needs.Log.WarnContext(ctx, "agent fallback model skipped, it does not fit the vendor", "agent", runtime.Agent, "model", profile.FallbackModel, "vendor", vendor, "err", err)
		return runtime, false
	}
	if err := c.checkEnabled(vendor, profile.FallbackModel, runtime.Cmd); err != nil {
		c.needs.Log.WarnContext(ctx, "agent fallback model skipped, its vendor is switched off or its configuration unreadable", "agent", runtime.Agent, "model", profile.FallbackModel, "vendor", vendor, "err", err)
		return runtime, false
	}
	runtime.Vendor = cmp.Or(profile.FallbackVendor, runtime.Vendor)
	runtime.Model = profile.FallbackModel
	return runtime, true
}

func (c *Chooser) down(vendor string) bool {
	return vendor != "" && c.needs.Vendors.Down(vendor)
}
