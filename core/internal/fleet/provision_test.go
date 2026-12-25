package fleet_test

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func provisionOn(t *testing.T, remote *machine, source func() (fleet.Source, bool)) (fleet.Host, error) {
	t.Helper()
	store := newStore(t, provisionedHost())
	_, err := deskOn(store, line{run: scripted(remote.run)}, source, wideRounds()).Provision(t.Context(), hostName)
	return registered(t, store), err
}

func TestProvisionRecordsTheBinaryItInstalled(t *testing.T) {
	remote := &machine{reply: installable("Linux aarch64\n")}
	host, err := provisionOn(t, remote, withSource)
	if err != nil {
		t.Fatal(err)
	}
	if host.Bin != installedBin || host.Version != sourceRevision || host.BinSHA256 != builtDigest {
		t.Fatalf("recorded %q %q %q, want the installed binary", host.Bin, host.Version, host.BinSHA256)
	}
	if host.GOOS != "linux" || host.GOARCH != "arm64" {
		t.Fatalf("recorded platform %s/%s, want linux/arm64", host.GOOS, host.GOARCH)
	}
}

func TestProvisionRefusesWithoutASourceCheckout(t *testing.T) {
	remote := &machine{reply: installable("Linux x86_64\n")}
	_, err := provisionOn(t, remote, withoutSource)
	if err == nil || !strings.Contains(err.Error(), "set source") {
		t.Fatalf("the refusal %v does not point at the fix", err)
	}
	if len(remote.steps) != 0 {
		t.Fatalf("the host was asked %v, want nothing before the refusal", remote.steps)
	}
}

func TestProvisionCopiesNothingToAnUnsupportedPlatform(t *testing.T) {
	remote := &machine{reply: installable("Plan9 vax\n")}
	_, err := provisionOn(t, remote, withSource)
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("provision answered %v, want an unsupported platform", err)
	}
	if remote.asked(copyStep) {
		t.Fatalf("a binary was copied anyway: %v", remote.steps)
	}
}

func TestProvisionNamesAHostWhoseBinaryDoesNotRun(t *testing.T) {
	remote := &machine{reply: func(ctx context.Context, argv []string) *exec.Cmd {
		if argv[0] == installedBin {
			return refuses(ctx)
		}
		return installable("Linux x86_64\n")(ctx, argv)
	}}
	host, err := provisionOn(t, remote, withSource)
	if smoke, ok := errors.AsType[*fleet.SmokeError](err); !ok || smoke.Host != hostName {
		t.Fatalf("provision answered %v, want the binary that does not run", err)
	}
	if host.Bin != hostBin {
		t.Fatalf("recorded binary = %q, want the record untouched", host.Bin)
	}
}

func TestProvisionKeepsASettingEditedWhileItRan(t *testing.T) {
	store := newStore(t, provisionedHost())
	only, err := fleet.OnlyProjects([]string{"api"})
	if err != nil {
		t.Fatal(err)
	}
	remote := func(ctx context.Context, argv []string) *exec.Cmd {
		if argv[0] == "uname" {
			if _, updateErr := store.UpdateHost(hostName, fleet.Change{Projects: &only}.Apply); updateErr != nil {
				t.Error(updateErr)
			}
		}
		return installable("Linux x86_64\n")(ctx, argv)
	}
	if _, provisionErr := deskOn(store, line{run: scripted(remote)}, withSource, wideRounds()).Provision(t.Context(), hostName); provisionErr != nil {
		t.Fatal(provisionErr)
	}
	host := registered(t, store)
	if !slices.Equal(host.Projects, []string{"api"}) || host.Bin != installedBin {
		t.Fatalf("provisioning must record its own fields and keep the edit, got %+v", host)
	}
}
