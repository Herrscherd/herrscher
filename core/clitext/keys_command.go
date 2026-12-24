package clitext

// Keys of the failures of the command socket.
const (
	CommandSocketAbsent = "cli.command.socket_absent"
	CommandSocketDecode = "cli.command.socket_decode"
	CommandSocketDial   = "cli.command.socket_dial"
)

func commandKeys() map[Key][]string {
	return map[Key][]string{
		CommandSocketAbsent: {ParamVaultPath},
		CommandSocketDecode: nil,
		CommandSocketDial:   {ParamVaultPath},
	}
}
