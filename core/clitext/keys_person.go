package clitext

// Keys of the person refusals.
const (
	PersonExists         = "cli.person.exists"
	PersonIdentityLinked = "cli.person.identity_linked"
	PersonUnknown        = "cli.person.unknown"
)

func personKeys() map[Key][]string {
	return map[Key][]string{
		PersonExists:         {ParamName},
		PersonIdentityLinked: {ParamName},
		PersonUnknown:        {ParamName},
	}
}
