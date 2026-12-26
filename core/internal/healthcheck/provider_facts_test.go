package healthcheck

import (
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func TestChannelOfReadsTheInstallChannelFromThePath(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"/usr/lib/node_modules/.bin/cedar", health.ChannelNPM},
		{"/home/op/.npm-global/lib/node_modules/cedar/bin/cedar", health.ChannelNPM},
		{"/opt/homebrew/Cellar/cedar/1.4/bin/cedar", health.ChannelHomebrew},
		{"/home/linuxbrew/.linuxbrew/homebrew/bin/cedar", health.ChannelHomebrew},
		{"/usr/bin/cedar", ""},
		{"/usr/local/bin/cedar-cellar", ""},
	}
	for _, tc := range cases {
		if got := channelOf(tc.path); got != tc.want {
			t.Fatalf("channelOf(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestTheChannelOfACommandIsReadFromItsResolvedLink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "lib", "node_modules", "cedar", "bin", "cedar")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(bin, "cedar-linked")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	cli := cliFacts([]contracts.Setting{{Key: "cmd", Default: "cedar-linked"}}, func(string) string { return "" })
	if cli == nil || cli.Channel != health.ChannelNPM {
		t.Fatalf("cli = %+v, want the npm global channel read through the link", cli)
	}
}

func TestAProviderCheckCarriesTheMakerAndAccessOfItsManifest(t *testing.T) {
	check := identified(health.Check{Name: "cedar"}, contracts.Manifest{Kind: "cedar", Maker: "Cedar Labs", Access: contracts.AccessKey})
	if check.Maker != "Cedar Labs" || check.Access != string(contracts.AccessKey) {
		t.Fatalf("check = %+v, want the maker and the access of the manifest", check)
	}
}

func TestAProviderCheckHasNoMakerOrAccessWhenTheManifestRefusesThem(t *testing.T) {
	check := identified(health.Check{Name: "cedar"}, contracts.Manifest{Kind: "cedar", Maker: "Cedar\nLabs"})
	if check.Maker != "" || check.Access != "" {
		t.Fatalf("check = %+v, want no maker and no access", check)
	}
}
