package approval

import contracts "github.com/Herrscherd/herrscher-contracts"

// ToolAccessOf names the tool access level an approval mode word gives a session, and is zero for a word that names no mode.
func ToolAccessOf(word string) contracts.ToolAccess {
	mode, ok := ParseMode(word)
	if !ok {
		return 0
	}
	return mode.toolAccess()
}

func (m Mode) toolAccess() contracts.ToolAccess {
	switch m {
	case ModePlan:
		return contracts.ToolAccessReadOnly
	case ModeAsk, ModeSmart:
		return contracts.ToolAccessAsk
	case ModeAcceptEdits:
		return contracts.ToolAccessAcceptEdits
	case ModeStrict:
		return contracts.ToolAccessAllowlist
	case ModeAuto, ModeBypass:
		return contracts.ToolAccessUnrestricted
	}
	return 0
}
