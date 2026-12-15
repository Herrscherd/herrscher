package devices

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestParsePlatformDefaultsToComputer(t *testing.T) {
	platform, err := ParsePlatform("")
	if err != nil || platform != PlatformComputer {
		t.Fatalf("empty platform parsed as %q, %v; want computer", platform, err)
	}
	if _, err := ParsePlatform("watch"); err == nil {
		t.Fatal("an unknown platform was accepted")
	}
}

func TestOpenWindowOnCarriesThePlatformToTheDevice(t *testing.T) {
	registry := &Registry{}
	now := time.Now()
	if _, err := registry.OpenWindowOn(now, "pixel", authz.RoleViewer, PlatformPhone, rand.Reader); err != nil {
		t.Fatalf("OpenWindowOn: %v", err)
	}
	if registry.Pairing.Platform != PlatformPhone {
		t.Fatalf("window platform %q, want phone", registry.Pairing.Platform)
	}
}

func TestLegacyDeviceIsAComputer(t *testing.T) {
	if (Device{}).Kind() != PlatformComputer {
		t.Fatal("a device without a platform must read as a computer")
	}
}
