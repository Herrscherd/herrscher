package devicescmd

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errIDMissing       = localized.NewSentinel(clitext.HostDeviceIDMissing, "name a device (see `device list`)")
	errCodeMissing     = localized.NewSentinel(clitext.HostDeviceCodeMissing, "name the pairing code that `device pair` printed")
	errPlatformUnknown = localized.NewSentinel(clitext.HostFaultDevicePlatformUnknown, "the platform of a device is computer or phone")

	// ErrNeedsRoles reports that no role has been granted yet, so that only the local operator runs the device verbs.
	ErrNeedsRoles = localized.NewSentinel(clitext.DeviceFaultNeedsRoles, "the device verbs need a role table: grant a role with `role grant` first, until then only the local operator runs them")
)
