package devices_test

import (
	"context"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

func pairFromNode(t *testing.T, registry *devices.Registry, node *devices.TailnetNode) devices.Enrolment {
	t.Helper()
	code := openWindow(t, registry, epochInstant())
	csr, _ := requestFor(t, elliptic.P256())
	if _, err := registry.PairFrom(epochInstant(), code, csr.Raw, node); !errors.Is(err, devices.ErrAwaitingApproval) {
		t.Fatalf("PairFrom = %v, want ErrAwaitingApproval", err)
	}
	authority := newAuthority(t, epochInstant())
	enrolment, err := registry.Approve(epochInstant().Add(time.Minute), reparse(t, code), fingerprintFor(t, csr), rand.Reader, signerFor(authority))
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	return enrolment
}

func TestAPairingFromANodeKeepsItsIdentity(t *testing.T) {
	var registry devices.Registry
	enrolment := pairFromNode(t, &registry, &devices.TailnetNode{StableID: "nNode1", Login: "shan@example.test"})
	device, found := registry.Find(enrolment.Device.ID)
	if !found || device.Tailnet == nil {
		t.Fatal("the approved device must keep the tailnet node it paired from")
	}
	if device.Tailnet.StableID != "nNode1" || device.Tailnet.Login != "shan@example.test" {
		t.Fatalf("tailnet = %+v, want the node and its login", *device.Tailnet)
	}
	if err := registry.CheckTailnetNode(enrolment.Device.ID, "nNode1"); err != nil {
		t.Fatalf("the same node must be accepted: %v", err)
	}
}

func TestAnotherNodeIsRefusedForADeviceBoundToOne(t *testing.T) {
	var registry devices.Registry
	enrolment := pairFromNode(t, &registry, &devices.TailnetNode{StableID: "nNode1"})
	if err := registry.CheckTailnetNode(enrolment.Device.ID, "nNode2"); !errors.Is(err, devices.ErrTailnetNodeMismatch) {
		t.Fatalf("got %v, want ErrTailnetNodeMismatch", err)
	}
}

func TestADevicePairedOutsideTheTailnetIsRefusedOnTheTailnetRoute(t *testing.T) {
	var registry devices.Registry
	enrolment := pairFromNode(t, &registry, nil)
	if device, _ := registry.Find(enrolment.Device.ID); device.Tailnet != nil {
		t.Fatal("a device paired outside the tailnet must carry no node")
	}
	if err := registry.CheckTailnetNode(enrolment.Device.ID, "nNode1"); !errors.Is(err, devices.ErrOutsideTailnet) {
		t.Fatalf("got %v, want ErrOutsideTailnet", err)
	}
}

func TestAnUnknownDeviceHasNoTailnetNode(t *testing.T) {
	var registry devices.Registry
	if err := registry.CheckTailnetNode(devices.DeviceID{}, "nNode1"); !errors.Is(err, devices.ErrUnknownDevice) {
		t.Fatalf("got %v, want ErrUnknownDevice", err)
	}
}

func TestAStateWithoutTheTailnetFieldStillLoads(t *testing.T) {
	id, err := devices.NewDeviceID(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"devices":[{"id":"` + id.String() + `","name":"phone","fingerprint":"f","serial":"1","createdAt":"2026-11-26T09:00:00Z","lastSeen":"2026-11-26T09:00:00Z"}]}`)
	var registry devices.Registry
	if err := json.Unmarshal(legacy, &registry); err != nil {
		t.Fatalf("a state written before the tailnet field must still decode: %v", err)
	}
	if len(registry.Devices) != 1 || registry.Devices[0].Tailnet != nil {
		t.Fatalf("legacy device = %+v, want one device without a tailnet node", registry.Devices)
	}
	if err := registry.CheckTailnetNode(registry.Devices[0].ID, "nNode1"); !errors.Is(err, devices.ErrOutsideTailnet) {
		t.Fatalf("a legacy device must be refused on the tailnet route, got %v", err)
	}
}

func TestAnEncodedDeviceWithoutANodeOmitsTheField(t *testing.T) {
	body, err := json.Marshal(devices.Device{Name: "phone"})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(body); strings.Contains(got, `"tailnet"`) {
		t.Fatalf("a device without a node must not write the field: %s", got)
	}
}

func TestTheServerCertificateNamesEveryHostOfTheListeners(t *testing.T) {
	stateDir := t.TempDir()
	now := epochInstant()
	_, first, err := loadListenerHosts(stateDir, now, []string{"127.0.0.1", "node.tailnet.test"})
	if err != nil {
		t.Fatal(err)
	}
	leaf := first.Leaf
	for _, host := range []string{"127.0.0.1", "node.tailnet.test", "localhost"} {
		if leaf.VerifyHostname(host) != nil {
			t.Fatalf("the certificate must name %s", host)
		}
	}
	_, second, err := loadListenerHosts(stateDir, now, []string{"127.0.0.1", "100.64.0.7", "node.tailnet.test"})
	if err != nil {
		t.Fatal(err)
	}
	if second.Leaf.SerialNumber.Cmp(leaf.SerialNumber) == 0 {
		t.Fatal("a certificate that does not name a new tailnet address must be reissued")
	}
	if second.Leaf.VerifyHostname("100.64.0.7") != nil {
		t.Fatal("the reissued certificate must name the tailnet address")
	}
	_, third, err := loadListenerHosts(stateDir, now, []string{"100.64.0.7", "node.tailnet.test"})
	if err != nil {
		t.Fatal(err)
	}
	if third.Leaf.SerialNumber.Cmp(second.Leaf.SerialNumber) != 0 {
		t.Fatal("a certificate that already names every host must be kept")
	}
}

func TestAnUnspecifiedHostIsRefusedAmongTheHosts(t *testing.T) {
	if _, _, err := loadListenerHosts(t.TempDir(), epochInstant(), []string{"node.tailnet.test", "0.0.0.0"}); !errors.Is(err, devices.ErrUnspecifiedHost) {
		t.Fatalf("got %v, want ErrUnspecifiedHost", err)
	}
}

func loadListenerHosts(stateDir string, now time.Time, hosts []string) (*devices.Authority, tls.Certificate, error) {
	return (&devices.AuthorityGate{}).LoadListener(context.Background(), stateDir, now, rand.Reader, false, hosts)
}
