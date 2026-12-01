package discovery

import (
	"net"

	"github.com/hashicorp/mdns"
)

const (
	instancePrefix = "herrscher-"
	announceDomain = serviceDomain + "."
)

// Announcement is the DNS-SD zone a daemon serves while it is announced. It holds one instance named
// herrscher-<fingerprint> on the port of its direct listener, the fingerprint as its only TXT field, and a host
// name derived from the fingerprint, so that no user name, machine name, session, version or path leaves the daemon.
// The fingerprint must pass ParseFingerprint, and ips must not be empty.
func Announcement(fingerprint string, port int, ips []net.IP) (*mdns.MDNSService, error) {
	if _, err := ParseFingerprint(fingerprint); err != nil {
		return nil, err
	}
	instance := instancePrefix + fingerprint
	return mdns.NewMDNSService(instance, ServiceType, announceDomain, instance+"."+announceDomain, port, ips, []string{fingerprintField + fingerprint})
}
