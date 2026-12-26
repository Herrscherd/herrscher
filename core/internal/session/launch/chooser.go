package launch

import (
	"cmp"
	"context"

	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
)

// Chooser decides what the sessions of a daemon run on.
type Chooser struct {
	needs Needs
}

// New returns a Chooser that works with needs.
func New(needs Needs) *Chooser {
	return &Chooser{needs: needs}
}

// Choose completes wish with what its agent then the daemon set, and refuses a runtime the daemon would not start.
func (c *Chooser) Choose(ctx context.Context, wish Wish) (Runtime, error) {
	if wish.NoAgent && wish.Agent != "" {
		return Runtime{}, ErrConflictingAgent
	}
	runtime := Runtime{
		Cmd:      cmp.Or(wish.Cmd, c.needs.DefaultCmd),
		CmdGiven: wish.Cmd != "",
		Backend:  cmp.Or(wish.Backend, defaultBackend),
		Agent:    wish.Agent,
		Vendor:   wish.Vendor,
	}
	if runtime.Agent == "" && !wish.NoAgent {
		runtime.Agent = c.needs.Agents.InUse()
	}
	runtime.Model = wish.Model
	if runtime.Model == "" && !runtime.CmdGiven {
		runtime.Model = c.defaultModel(ctx, runtime)
	}
	if err := c.checkModel(ctx, runtime.Vendor, runtime.Model); err != nil {
		return Runtime{}, err
	}
	if err := c.checkEnabled(c.vendorAsked(runtime), runtime.Model, runtime.Cmd); err != nil {
		return Runtime{}, err
	}
	if wish.Effort != "" {
		if err := c.needs.Models.CheckEffort(ctx, runtime.Cmd, runtime.Model, wish.Effort); err != nil {
			return Runtime{}, err
		}
		runtime.Cmd = launchcmd.WithEffort(runtime.Cmd, wish.Effort)
	}
	if err := c.checkSource(runtime); err != nil {
		return Runtime{}, err
	}
	return runtime, nil
}

// ChangeEffort returns runtime with its command on the effort level asked, in place of the one it named, and refuses a level the model does not offer. An empty effort leaves the command without one.
func (c *Chooser) ChangeEffort(ctx context.Context, runtime Runtime, effort string) (Runtime, error) {
	bare := launchcmd.WithEffort(runtime.Cmd, "")
	if effort != "" {
		if err := c.needs.Models.CheckEffort(ctx, bare, runtime.Model, effort); err != nil {
			return Runtime{}, err
		}
	}
	runtime.Cmd = launchcmd.WithEffort(bare, effort)
	return runtime, nil
}

// Vendor names the provider runtime starts on.
func (c *Chooser) Vendor(ctx context.Context, runtime Runtime) (string, error) {
	return c.needs.Vendors.Resolve(ctx, c.vendorAsked(runtime), runtime.Model, runtime.Cmd)
}

// CheckSwitch refuses to move a session from its current runtime to wanted.
func (c *Chooser) CheckSwitch(ctx context.Context, current, wanted Runtime) error {
	if err := c.checkModel(ctx, wanted.Vendor, wanted.Model); err != nil {
		return err
	}
	if err := c.checkSource(wanted); err != nil {
		return err
	}
	if !c.needs.Vendors.Installed(wanted.Vendor) {
		return ErrVendorNotInstalled
	}
	if err := c.checkEnabled(wanted.Vendor, wanted.Model, wanted.Cmd); err != nil {
		return err
	}
	if wanted.Vendor == current.Vendor && wanted.Cmd == current.Cmd {
		return ErrSwitchSameRuntime
	}
	return nil
}

func (c *Chooser) vendorAsked(runtime Runtime) string {
	if runtime.Vendor != "" {
		return runtime.Vendor
	}
	return c.profile(runtime.Agent).Vendor
}

func (c *Chooser) profile(agent string) Profile {
	if agent == "" {
		return Profile{}
	}
	profile, _ := c.needs.Agents.Profile(agent)
	return profile
}

func (c *Chooser) defaultModel(ctx context.Context, runtime Runtime) string {
	vendor := c.vendorAsked(runtime)
	if model := c.profile(runtime.Agent).Model; c.fits(ctx, "agent", vendor, model) {
		return model
	}
	if vendor != "" {
		if model := c.needs.Models.VendorDefault(vendor); c.fits(ctx, "vendor", vendor, model) {
			return model
		}
	}
	model := c.needs.Models.Default()
	if vendor != "" && c.checkModel(ctx, vendor, model) != nil {
		return ""
	}
	return model
}

func (c *Chooser) fits(ctx context.Context, source, vendor, model string) bool {
	if model == "" {
		return false
	}
	if vendor == "" {
		return true
	}
	if err := c.checkModel(ctx, vendor, model); err != nil {
		c.needs.Log.WarnContext(ctx, "default model skipped, it does not fit the vendor", "source", source, "model", model, "vendor", vendor, "err", err)
		return false
	}
	return true
}

func (c *Chooser) checkModel(ctx context.Context, vendor, model string) error {
	if model == "" {
		return nil
	}
	return c.needs.Models.Check(ctx, vendor, model)
}

func (c *Chooser) checkEnabled(asked, model, cmd string) error {
	vendor := c.needs.Vendors.Expected(asked, model, cmd)
	if vendor == "" {
		return nil
	}
	enabled, err := c.needs.Vendors.Enabled(vendor)
	if err != nil {
		return err
	}
	if !enabled {
		return &BackendDisabledError{Vendor: vendor}
	}
	return nil
}

func (c *Chooser) checkSource(runtime Runtime) error {
	if !c.needs.Models.CatalogOnly() {
		return nil
	}
	if runtime.CmdGiven {
		return ErrExplicitCmdRefused
	}
	if runtime.Model == "" {
		return ErrModelRequired
	}
	return nil
}
