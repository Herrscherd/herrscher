package clitext

// Keys of the state file and the instance id it records, announced on the output of herrscher.
const (
	InstanceGenerated     = "cli.instance.generated"
	InstanceStoredInvalid = "cli.instance.stored_invalid"
	InstanceUnset         = "cli.instance.unset"
	StateIncompatible     = "cli.state.incompatible"
	AuthorityReplaced     = "cli.authority.replaced"
)

func stateKeys() map[Key][]string {
	return map[Key][]string{
		InstanceGenerated:     {ParamValue},
		InstanceStoredInvalid: {ParamPath, ParamValue},
		InstanceUnset:         {ParamPath},
		StateIncompatible:     {ParamPath},
		AuthorityReplaced:     nil,
	}
}
