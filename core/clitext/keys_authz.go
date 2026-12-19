package clitext

// Catalog keys of the role errors, each naming the role the caller gave.
const (
	AuthzRoleUnknown           = "cli.authz.role.unknown"
	AuthzRoleNotSessionHolder  = "cli.authz.role.not_session_holder"
	AuthzRoleSessionCannotHold = "cli.authz.role.session_cannot_hold"
	AuthzRoleNotGrantable      = "cli.authz.role.not_grantable"
)

func authzKeys() map[Key][]string {
	return map[Key][]string{
		AuthzRoleUnknown:           {ParamName},
		AuthzRoleNotSessionHolder:  {ParamName},
		AuthzRoleSessionCannotHold: {ParamName},
		AuthzRoleNotGrantable:      {ParamName},
	}
}
