package discovery

import (
	"errors"
	"net"
	"testing"
)

func TestAnAnnouncementRefusesAnEmptyAddressList(t *testing.T) {
	for _, ips := range [][]net.IP{nil, {}} {
		if _, err := Announcement(fakeFingerprint, 7443, ips); !errors.Is(err, errNoAddress) {
			t.Errorf("addresses %v: got %v, want errNoAddress", ips, err)
		}
	}
}

func TestTheAnnouncementCarriesOnlyTheInstancePortAndFingerprint(t *testing.T) {
	zone, err := Announcement(fakeFingerprint, 7443, []net.IP{net.ParseIP("192.0.2.20")})
	if err != nil {
		t.Fatal(err)
	}
	if zone.Instance != "herrscher-"+fakeFingerprint {
		t.Errorf("instance %q", zone.Instance)
	}
	if zone.Service != ServiceType || zone.Domain != "local." {
		t.Errorf("service %q domain %q", zone.Service, zone.Domain)
	}
	if zone.HostName != "herrscher-"+fakeFingerprint+".local." {
		t.Errorf("host name %q must derive from the fingerprint, not from the machine", zone.HostName)
	}
	if zone.Port != 7443 {
		t.Errorf("port %d", zone.Port)
	}
	if len(zone.TXT) != 1 || zone.TXT[0] != "fp="+fakeFingerprint {
		t.Errorf("TXT %q, want only the fingerprint field", zone.TXT)
	}
	if len(zone.IPs) != 1 || !zone.IPs[0].Equal(net.ParseIP("192.0.2.20")) {
		t.Errorf("IPs %v", zone.IPs)
	}
}

func TestTheAnnouncementIsReadBackAsACandidate(t *testing.T) {
	zone, err := Announcement(fakeFingerprint, 7443, []net.IP{net.ParseIP("192.0.2.20")})
	if err != nil {
		t.Fatal(err)
	}
	entry := entryFromZone(zone)
	candidate, ok := candidateFromEntry(entry)
	if !ok {
		t.Fatal("the announced daemon must be read as a candidate")
	}
	if candidate.Name != "herrscher-"+fakeFingerprint || candidate.Address != "192.0.2.20" {
		t.Fatalf("got %+v", candidate)
	}
	if candidate.Fingerprint.String() != fakeFingerprint {
		t.Fatalf("fingerprint %q, want %q", candidate.Fingerprint, fakeFingerprint)
	}
}

func TestAnAnnouncementRefusesAFingerprintThatIsNotSixteenHexDigits(t *testing.T) {
	for _, fingerprint := range []string{"", "not-hex", "0123456789ABCDEF", "0123456789abcdef0"} {
		if _, err := Announcement(fingerprint, 7443, []net.IP{net.ParseIP("192.0.2.20")}); err == nil {
			t.Errorf("fingerprint %q accepted", fingerprint)
		}
	}
}
