package clitext

import (
	"github.com/Herrscherd/herrscher-contracts/forge"
)

const (
	forgeSourceSaved      = "cli.forge.source.saved"
	forgeSourceApp        = "cli.forge.source.app"
	forgeSourceEnv        = "cli.forge.source.env"
	forgeSourceCLI        = "cli.forge.source.cli"
	forgeSourceUnknown    = "cli.forge.source.unknown"
	forgePermissionNone   = "cli.forge.permission.none"
	forgePermissionRead   = "cli.forge.permission.read"
	forgePermissionTriage = "cli.forge.permission.triage"
	forgePermissionWrite  = "cli.forge.permission.write"
	forgePermissionMaint  = "cli.forge.permission.maintain"
	forgePermissionAdmin  = "cli.forge.permission.admin"
	forgePermissionUnkn   = "cli.forge.permission.unknown"
)

func forgeKeys() map[Key][]string {
	return map[Key][]string{
		forgeSourceSaved:      nil,
		forgeSourceApp:        nil,
		forgeSourceEnv:        nil,
		forgeSourceCLI:        nil,
		forgeSourceUnknown:    nil,
		forgePermissionNone:   nil,
		forgePermissionRead:   nil,
		forgePermissionTriage: nil,
		forgePermissionWrite:  nil,
		forgePermissionMaint:  nil,
		forgePermissionAdmin:  nil,
		forgePermissionUnkn:   nil,
	}
}

// ForgeSourceKey returns the key of the word that names source in a sentence.
func ForgeSourceKey(source forge.TokenSource) Key {
	switch source {
	case forge.TokenSourceSaved:
		return forgeSourceSaved
	case forge.TokenSourceApp:
		return forgeSourceApp
	case forge.TokenSourceEnv:
		return forgeSourceEnv
	case forge.TokenSourceCLI:
		return forgeSourceCLI
	}
	return forgeSourceUnknown
}

// ForgePermissionKey returns the key of the word that names permission in a sentence.
func ForgePermissionKey(permission forge.RepoPermission) Key {
	switch permission {
	case forge.PermissionNone:
		return forgePermissionNone
	case forge.PermissionRead:
		return forgePermissionRead
	case forge.PermissionTriage:
		return forgePermissionTriage
	case forge.PermissionWrite:
		return forgePermissionWrite
	case forge.PermissionMaintain:
		return forgePermissionMaint
	case forge.PermissionAdmin:
		return forgePermissionAdmin
	}
	return forgePermissionUnkn
}
