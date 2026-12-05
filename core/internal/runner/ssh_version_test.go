package runner

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

func fixedVersion(major, minor int) *SSHVersion {
	return &SSHVersion{read: func(context.Context) (sshRelease, error) {
		return sshRelease{major: major, minor: minor}, nil
	}}
}

func TestSSHBannerDecidesTheKnownHostsCommandOption(t *testing.T) {
	cases := []struct {
		banner string
		want   bool
	}{
		{"OpenSSH_10.6p2, OpenSSL 4.1.0 23 Oct 2026", true},
		{"OpenSSH_8.5p1 Ubuntu-1", true},
		{"OpenSSH_8.4p1 Debian-5", false},
		{"OpenSSH_for_Windows_8.9p1, LibreSSL 3.8.2", true},
		{"OpenSSH_for_Windows_7.7p1", false},
	}
	for _, tc := range cases {
		release, ok := parseSSHRelease([]byte(tc.banner))
		if !ok || release.atLeast(knownHostsCommandMajor, knownHostsCommandMinor) != tc.want {
			t.Errorf("banner %q: release %v readable %v, want KnownHostsCommand support %v", tc.banner, release, ok, tc.want)
		}
	}
}

func TestSSHBannerWithoutAnOpenSSHVersionIsUnreadable(t *testing.T) {
	for _, banner := range []string{"dbclient 2020.81", ""} {
		if _, ok := parseSSHRelease([]byte(banner)); ok {
			t.Errorf("banner %q must not read as an OpenSSH version", banner)
		}
	}
}

func TestSSHVersionMemoReadsTheBannerOnce(t *testing.T) {
	var reads atomic.Int32
	version := &SSHVersion{read: func(context.Context) (sshRelease, error) {
		reads.Add(1)
		return sshRelease{major: 10, minor: 6}, nil
	}}
	for range 3 {
		if got := version.knownHostsCommandOff(t.Context()); len(got) != 2 {
			t.Fatalf("a supported ssh must switch the KnownHostsCommand off, got %v", got)
		}
		if _, err := version.algorithmOptions(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if reads.Load() != 1 {
		t.Fatalf("the banner must be read once per process, read %d times", reads.Load())
	}
}

func TestAFailedSSHVersionReadIsTriedAgain(t *testing.T) {
	var reads atomic.Int32
	version := &SSHVersion{read: func(context.Context) (sshRelease, error) {
		if reads.Add(1) == 1 {
			return sshRelease{}, ErrSSHVersionUnknown
		}
		return sshRelease{major: 9, minor: 9}, nil
	}}
	if _, err := version.algorithmOptions(t.Context()); !errors.Is(err, ErrSSHVersionUnknown) {
		t.Fatalf("the first read must fail with ErrSSHVersionUnknown, got %v", err)
	}
	if _, err := version.algorithmOptions(t.Context()); err != nil {
		t.Fatalf("a second read after a transient failure must succeed, got %v", err)
	}
	if got := version.knownHostsCommandOff(t.Context()); len(got) != 2 {
		t.Fatalf("the recovered ssh must switch the KnownHostsCommand off, got %v", got)
	}
	if reads.Load() != 2 {
		t.Fatalf("the failure must not be kept and the success must be kept: %d reads, want 2", reads.Load())
	}
}

func TestKexAlgorithmsFollowTheOpenSSHRelease(t *testing.T) {
	const legacy = "sntrup761x25519-sha512@openssh.com"
	const hybrid = "mlkem768x25519-sha256,sntrup761x25519-sha512"
	cases := []struct {
		major, minor int
		want         string
	}{
		{10, 6, hybrid},
		{9, 9, hybrid},
		{9, 8, legacy},
		{9, 6, legacy},
		{9, 0, legacy},
		{8, 9, legacy},
		{8, 5, legacy},
	}
	for _, tc := range cases {
		got, err := fixedVersion(tc.major, tc.minor).kexAlgorithms(t.Context())
		if err != nil || got != tc.want {
			t.Errorf("OpenSSH %d.%d: kex = %q, %v; want %q", tc.major, tc.minor, got, err, tc.want)
		}
	}
}

func TestSSHBelowEightFiveIsRefusedWithATypedError(t *testing.T) {
	if _, err := fixedVersion(8, 4).algorithmOptions(t.Context()); !errors.Is(err, ErrSSHTooOld) {
		t.Fatalf("OpenSSH 8.4 must be refused with ErrSSHTooOld, got %v", err)
	}
}

func TestTheWindowsBannerReadsItsOpenSSHRelease(t *testing.T) {
	release, ok := parseSSHRelease([]byte("OpenSSH_for_Windows_9.5p1, LibreSSL 3.8.2"))
	if !ok || release != (sshRelease{major: 9, minor: 5}) {
		t.Fatalf("Windows banner read as %v, readable %v; want OpenSSH 9.5", release, ok)
	}
}

func TestAnUnreadableSSHVersionIsRefused(t *testing.T) {
	version := &SSHVersion{read: func(context.Context) (sshRelease, error) { return sshRelease{}, ErrSSHVersionUnknown }}
	if _, err := version.algorithmOptions(t.Context()); !errors.Is(err, ErrSSHVersionUnknown) {
		t.Fatalf("an ssh without a version must be refused, got %v", err)
	}
}

func testVersion() *SSHVersion {
	return fixedVersion(10, 6)
}

func TestReadSSHReleaseReportsTheCallerCancellationNotAnUnknownSSH(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := readSSHRelease(ctx)
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrSSHVersionUnknown) {
		t.Fatalf("readSSHRelease(cancelled) = %v, want context.Canceled without ErrSSHVersionUnknown", err)
	}
}
