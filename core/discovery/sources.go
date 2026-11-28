package discovery

import (
	"runtime"
	"time"
)

// SourceDeadline bounds one source, and every source of one discovery together: a
// source that does not answer in time is reported unavailable instead of holding
// the whole report.
const SourceDeadline = 2 * time.Second

// BrowseWindow is how long the DNS-SD browse listens for announcements.
const BrowseWindow = SourceDeadline

const tailnetSupported = runtime.GOOS == "linux"

// DefaultSources returns the sources an operator's discovery reads: the local
// network, the tailnet and the ssh configuration at sshConfigPath. The tailnet is
// read through the Linux socket of tailscaled, so it is added on Linux only; the
// ssh configuration is left out when sshConfigPath is empty, as when the home
// directory is unknown.
func DefaultSources(sshConfigPath string) []Source {
	sources := []Source{MDNSSource{Window: BrowseWindow}}
	if tailnetSupported {
		sources = append(sources, NewTailscale())
	}
	if sshConfigPath != "" {
		sources = append(sources, SSHConfig{Path: sshConfigPath})
	}
	return sources
}
