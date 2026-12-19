package clitext

// Names of the params the device replies share.
const (
	ParamCode        = "Code"
	ParamFingerprint = "Fingerprint"
	ParamNode        = "Node"
)

// Keys of the replies and help texts of the device commands.
const (
	HostDevicePaired                 = "cli.host.device.paired"
	HostDeviceApproved               = "cli.host.device.approved"
	HostDeviceDenied                 = "cli.host.device.denied"
	HostDeviceRevoked                = "cli.host.device.revoked"
	HostDeviceNone                   = "cli.host.device.none"
	HostDeviceRow                    = "cli.host.device.row"
	HostDeviceRouteLocal             = "cli.host.device.route_local"
	HostDeviceRouteTailnet           = "cli.host.device.route_tailnet"
	HostDevicePending                = "cli.host.device.pending"
	HostDeviceRoleUngrantable        = "cli.host.device.role_ungrantable"
	HostDeviceStatusActive           = "cli.host.device.status_active"
	HostDeviceStatusExpired          = "cli.host.device.status_expired"
	HostDeviceStatusRevoked          = "cli.host.device.status_revoked"
	HostDeviceCertValid              = "cli.host.device.cert_valid"
	HostDeviceCertDue                = "cli.host.device.cert_due"
	HostDeviceCertExpired            = "cli.host.device.cert_expired"
	HostDeviceLifetime               = "cli.host.device.lifetime"
	HostDeviceLifetimeNearing        = "cli.host.device.lifetime_nearing"
	HostDeviceIDMissing              = "cli.host.fault.device_id_missing"
	HostDeviceCodeMissing            = "cli.host.fault.device_code_missing"
	DeviceFaultMalformedID           = "cli.host.fault.device_malformed_id"
	DeviceFaultMalformedCode         = "cli.host.fault.device_malformed_code"
	DeviceFaultRole                  = "cli.host.fault.device_role"
	DeviceFaultWindowOpen            = "cli.host.fault.device_window_open"
	DeviceFaultNoWindow              = "cli.host.fault.device_no_window"
	DeviceFaultExpired               = "cli.host.fault.device_expired"
	DeviceFaultRedeemed              = "cli.host.fault.device_redeemed"
	DeviceFaultNothingPending        = "cli.host.fault.device_nothing_pending"
	DeviceFaultWrongCode             = "cli.host.fault.device_wrong_code"
	DeviceFaultTooMany               = "cli.host.fault.device_too_many"
	DeviceFaultBadRequest            = "cli.host.fault.device_bad_request"
	DeviceFaultUnsupportedKey        = "cli.host.fault.device_unsupported_key"
	DeviceFaultUnknown               = "cli.host.fault.device_unknown"
	DeviceFaultAuthority             = "cli.host.fault.device_authority"
	DeviceFaultUnspecifiedHost       = "cli.host.fault.device_unspecified_host"
	CmdHelpDevicePair                = "cli.help.cmd.device.pair"
	CmdHelpDeviceApprove             = "cli.help.cmd.device.approve"
	CmdHelpDeviceDeny                = "cli.help.cmd.device.deny"
	CmdHelpDeviceList                = "cli.help.cmd.device.list"
	CmdHelpDeviceRevoke              = "cli.help.cmd.device.revoke"
	CmdParamDevicePairName           = "cli.help.param.device.pair.name"
	CmdParamDevicePairRole           = "cli.help.param.device.pair.role"
	CmdParamDevicePairPlatform       = "cli.help.param.device.pair.platform"
	HostFaultDevicePlatformUnknown   = "cli.host.fault.device_platform_unknown"
	CmdParamDeviceApproveCode        = "cli.help.param.device.approve.code"
	CmdParamDeviceDenyCode           = "cli.help.param.device.deny.code"
	CmdParamDeviceRevokeID           = "cli.help.param.device.revoke.id"
	HostDevicePreview                = "cli.host.device.preview"
	HostDeviceFirstGrant             = "cli.host.device.first_grant"
	HostDeviceNoListener             = "cli.host.device.no_listener"
	HostDeviceAnnounced              = "cli.host.device.announced"
	HostDeviceAnnounceOff            = "cli.host.device.announce_off"
	HostDeviceAnnounceNoDirect       = "cli.host.device.announce_no_direct"
	HostDeviceAnnounceFailed         = "cli.host.device.announce_failed"
	HostDeviceUnnamed                = "cli.host.device.unnamed"
	DeviceFaultRandom                = "cli.host.fault.device_random_source"
	DeviceFaultSigning               = "cli.host.fault.device_signing"
	DeviceFaultFingerprint           = "cli.host.fault.device_fingerprint"
	DeviceFaultMalformedFingerprint  = "cli.host.fault.device_malformed_fingerprint"
	DeviceFaultSignature             = "cli.host.fault.device_signature"
	DeviceFaultRevoked               = "cli.host.fault.device_revoked"
	DeviceFaultInactive              = "cli.host.fault.device_inactive"
	DeviceFaultCertificateExpired    = "cli.host.fault.device_certificate_expired"
	DeviceFaultCertificateMismatch   = "cli.host.fault.device_certificate_mismatch"
	DeviceFaultUntrusted             = "cli.host.fault.device_untrusted"
	DeviceFaultNeedsRoles            = "cli.host.fault.device_needs_roles"
	CmdParamDeviceApproveFingerprint = "cli.help.param.device.approve.fingerprint"
	FaultScopedAnswerRole            = "cli.host.fault.scoped_answer_role"
	FaultHumanAnswerRole             = "cli.host.fault.human_answer_role"
	FaultRoleNeedsLocal              = "cli.host.fault.role_needs_local"
	FaultVerbUndeclared              = "cli.host.fault.verb_undeclared"
	DeviceFaultAuthorityMissing      = "cli.host.fault.device_authority_missing"
	DeviceFaultRequestTooLarge       = "cli.host.fault.device_request_too_large"
	DeviceFaultName                  = "cli.host.fault.device_name"
	DeviceFaultTailscaleUnavailable  = "cli.host.fault.device_tailscale_unavailable"
	DeviceFaultTailscaleTimeout      = "cli.host.fault.device_tailscale_timeout"
	DeviceFaultTailnetAddress        = "cli.host.fault.device_tailnet_address"
)

func deviceKeys() map[Key][]string {
	return map[Key][]string{
		HostDevicePaired:                 {ParamCode, ParamRole, ParamFingerprint},
		HostDeviceApproved:               {ParamID, ParamName, ParamRole, ParamFingerprint},
		HostDeviceDenied:                 nil,
		HostDeviceRevoked:                {ParamID},
		HostDeviceNone:                   nil,
		HostDeviceRow:                    {ParamID, ParamName, ParamRole, ParamStatus, ParamWhen},
		HostDeviceRouteLocal:             nil,
		HostDeviceRouteTailnet:           {ParamNode, ParamLogin},
		HostDevicePending:                {ParamName, ParamRole, ParamFingerprint},
		HostDeviceRoleUngrantable:        nil,
		HostDeviceStatusActive:           nil,
		HostDeviceStatusExpired:          nil,
		HostDeviceStatusRevoked:          nil,
		HostDeviceCertValid:              {ParamWhen},
		HostDeviceCertDue:                {ParamWhen},
		HostDeviceCertExpired:            {ParamWhen},
		HostDeviceLifetime:               {ParamWhen},
		HostDeviceLifetimeNearing:        {ParamWhen},
		HostDeviceIDMissing:              nil,
		HostDeviceCodeMissing:            nil,
		DeviceFaultMalformedID:           nil,
		DeviceFaultMalformedCode:         nil,
		DeviceFaultRole:                  nil,
		DeviceFaultWindowOpen:            nil,
		DeviceFaultNoWindow:              nil,
		DeviceFaultExpired:               nil,
		DeviceFaultRedeemed:              nil,
		DeviceFaultNothingPending:        nil,
		DeviceFaultWrongCode:             nil,
		DeviceFaultTooMany:               nil,
		DeviceFaultBadRequest:            nil,
		DeviceFaultUnsupportedKey:        nil,
		DeviceFaultUnknown:               nil,
		DeviceFaultAuthority:             nil,
		DeviceFaultUnspecifiedHost:       nil,
		CmdHelpDevicePair:                nil,
		CmdHelpDeviceApprove:             nil,
		CmdHelpDeviceDeny:                nil,
		CmdHelpDeviceList:                nil,
		CmdHelpDeviceRevoke:              nil,
		CmdParamDevicePairName:           nil,
		CmdParamDevicePairRole:           nil,
		CmdParamDevicePairPlatform:       nil,
		HostFaultDevicePlatformUnknown:   nil,
		CmdParamDeviceApproveCode:        nil,
		CmdParamDeviceDenyCode:           nil,
		CmdParamDeviceRevokeID:           nil,
		HostDevicePreview:                {ParamName, ParamRole, ParamFingerprint},
		HostDeviceUnnamed:                nil,
		HostDeviceFirstGrant:             nil,
		HostDeviceNoListener:             nil,
		HostDeviceAnnounced:              nil,
		HostDeviceAnnounceOff:            nil,
		HostDeviceAnnounceNoDirect:       nil,
		HostDeviceAnnounceFailed:         nil,
		DeviceFaultRandom:                nil,
		DeviceFaultSigning:               nil,
		DeviceFaultFingerprint:           nil,
		DeviceFaultMalformedFingerprint:  nil,
		DeviceFaultSignature:             nil,
		DeviceFaultRevoked:               nil,
		DeviceFaultInactive:              nil,
		DeviceFaultCertificateExpired:    nil,
		DeviceFaultCertificateMismatch:   nil,
		DeviceFaultUntrusted:             nil,
		DeviceFaultNeedsRoles:            nil,
		CmdParamDeviceApproveFingerprint: nil,
		FaultScopedAnswerRole:            nil,
		FaultHumanAnswerRole:             nil,
		FaultRoleNeedsLocal:              nil,
		FaultVerbUndeclared:              nil,
		DeviceFaultAuthorityMissing:      nil,
		DeviceFaultRequestTooLarge:       nil,
		DeviceFaultName:                  nil,
		DeviceFaultTailscaleUnavailable:  nil,
		DeviceFaultTailscaleTimeout:      {ParamDuration},
		DeviceFaultTailnetAddress:        nil,
	}
}
