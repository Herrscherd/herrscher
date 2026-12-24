package clitext

// Catalog keys of the role errors, each naming the role the caller gave.
const (
	AuthzRoleUnknown           = "cli.authz.role.unknown"
	AuthzRoleNotSessionHolder  = "cli.authz.role.not_session_holder"
	AuthzRoleSessionCannotHold = "cli.authz.role.session_cannot_hold"
	AuthzRoleNotGrantable      = "cli.authz.role.not_grantable"
	AuthzRoleGrantRequired     = "cli.authz.role.grant_required"
	AuthzRoleGrantUnknown      = "cli.authz.role.grant_unknown"
	AuthzRoleGrantSession      = "cli.authz.role.grant_session"
	AuthzRoleNotHeld           = "cli.authz.role.not_held"
)

func authzKeys() map[Key][]string {
	return map[Key][]string{
		AuthzRoleUnknown:           {ParamName},
		AuthzRoleNotSessionHolder:  {ParamName},
		AuthzRoleSessionCannotHold: {ParamName},
		AuthzRoleNotGrantable:      {ParamName},
		AuthzRoleGrantRequired:     {ParamChoices},
		AuthzRoleGrantUnknown:      {ParamName, ParamChoices},
		AuthzRoleGrantSession:      {ParamPrincipal},
		AuthzRoleNotHeld:           {ParamPrincipal},
	}
}
