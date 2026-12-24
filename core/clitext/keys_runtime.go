package clitext

const (
	RuntimeUnsafeDir             = "cli.runtime.unsafe_dir"
	RuntimeUnsafeDirForeignOwner = "cli.runtime.unsafe_dir.foreign_owner"
	RuntimeUnsafeDirOpenAccess   = "cli.runtime.unsafe_dir.open_access"
	RuntimeUnsafeDirSymlink      = "cli.runtime.unsafe_dir.symlink"
)

func runtimeKeys() map[Key][]string {
	return map[Key][]string{
		RuntimeUnsafeDir:             {ParamVaultPath},
		RuntimeUnsafeDirForeignOwner: {ParamVaultPath},
		RuntimeUnsafeDirOpenAccess:   {ParamVaultPath},
		RuntimeUnsafeDirSymlink:      {ParamVaultPath},
	}
}
