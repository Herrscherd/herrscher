package terminalcmd

// SetupTone is the state of one section of the setup, as the hub screen shows it.
type SetupTone string

// The tones a section of the setup can show.
const (
	SetupToneOK      SetupTone = "ok"
	SetupToneWarning SetupTone = "warning"
	SetupToneBad     SetupTone = "bad"
	SetupToneOff     SetupTone = "off"
)

// SetupTones lists every tone a section of the setup can show.
func SetupTones() []SetupTone {
	return []SetupTone{SetupToneOK, SetupToneWarning, SetupToneBad, SetupToneOff}
}

// SetupToneNames lists the tones as a command reads them.
func SetupToneNames() []string {
	tones := SetupTones()
	names := make([]string, 0, len(tones))
	for _, tone := range tones {
		names = append(names, string(tone))
	}
	return names
}
