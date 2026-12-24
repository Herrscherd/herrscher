package clitext

func proxyKeys() map[Key][]string {
	return map[Key][]string{
		CommandHelpKey([]string{"proxy", "command"}): nil,
		CommandHelpKey([]string{"proxy", "events"}):  nil,
	}
}
