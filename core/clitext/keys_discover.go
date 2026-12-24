package clitext

// Keys of the replies of the host discover command.
const (
	DiscoverIntro              = "cli.discover.intro"
	DiscoverNone               = "cli.discover.none"
	DiscoverCandidate          = "cli.discover.candidate"
	DiscoverAddHint            = "cli.discover.add_hint"
	DiscoverUnverified         = "cli.discover.unverified"
	DiscoverFingerprint        = "cli.discover.fingerprint"
	DiscoverFingerprintUnknown = "cli.discover.fingerprint_unknown"
	DiscoverVerified           = "cli.discover.verified"
	DiscoverTailnetNotProbed   = "cli.discover.tailnet_not_probed"
	DiscoverSourceUnavailable  = "cli.discover.source_unavailable"
	DiscoverAddUnsafe          = "cli.discover.add_unsafe"
	DiscoverDropped            = "cli.discover.dropped"
	DiscoverReasonFailed       = "cli.discover.reason.failed"
	DiscoverReasonDeadline     = "cli.discover.reason.deadline"
	DiscoverReasonCanceled     = "cli.discover.reason.canceled"
	DiscoverReasonRefused      = "cli.discover.reason.refused"
	DiscoverReasonNotRegular   = "cli.discover.reason.not_regular"
	DiscoverReasonTooLarge     = "cli.discover.reason.too_large"
	DiscoverReasonStatus       = "cli.discover.reason.status"
	DiscoverTailnetPort        = "cli.discover.tailnet_port"
)

// Params of the discover replies, named as the catalog fields that carry them.
const (
	ParamAddress = "Address"
	ParamRoute   = "Route"
	ParamTrust   = "Trust"
)

func discoverKeys() map[Key][]string {
	return map[Key][]string{
		DiscoverIntro:              nil,
		DiscoverNone:               nil,
		DiscoverCandidate:          {ParamName, ParamAddress, ParamRoute, ParamTrust, ParamFingerprint},
		DiscoverAddHint:            {ParamCommand},
		DiscoverUnverified:         nil,
		DiscoverFingerprint:        {ParamFingerprint},
		DiscoverFingerprintUnknown: nil,
		DiscoverVerified:           nil,
		DiscoverTailnetNotProbed:   nil,
		DiscoverSourceUnavailable:  {ParamSource},
		DiscoverAddUnsafe:          nil,
		DiscoverDropped:            {ParamCount},
		DiscoverReasonFailed:       nil,
		DiscoverReasonDeadline:     nil,
		DiscoverReasonCanceled:     nil,
		DiscoverReasonRefused:      nil,
		DiscoverReasonNotRegular:   nil,
		DiscoverReasonTooLarge:     nil,
		DiscoverReasonStatus:       nil,
		DiscoverTailnetPort:        {ParamValue},
	}
}
