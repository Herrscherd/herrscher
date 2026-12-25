package clitext

// Keys of the refusals of an unsafe runtime directory.
const (
	RuntimeUnsafeDir             = "cli.runtime.unsafe_dir"
	RuntimeUnsafeDirForeignOwner = "cli.runtime.unsafe_dir.foreign_owner"
	RuntimeUnsafeDirNotDir       = "cli.runtime.unsafe_dir.not_dir"
	RuntimeUnsafeDirOpenAccess   = "cli.runtime.unsafe_dir.open_access"
	RuntimeUnsafeDirSymlink      = "cli.runtime.unsafe_dir.symlink"
)

func runtimeKeys() map[Key][]string {
	return map[Key][]string{
		RuntimeUnsafeDir:             {ParamPath},
		RuntimeUnsafeDirForeignOwner: {ParamPath},
		RuntimeUnsafeDirNotDir:       {ParamPath},
		RuntimeUnsafeDirOpenAccess:   {ParamPath},
		RuntimeUnsafeDirSymlink:      {ParamPath},
	}
}
