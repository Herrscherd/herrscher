package runner

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestSSHBannerDecidesTheKnownHostsCommandOption(t *testing.T) {
	cases := []struct {
		banner   string
		want     bool
		readable bool
	}{
		{"OpenSSH_10.6p2, OpenSSL 4.1.0 23 Oct 2026", true, true},
		{"OpenSSH_8.5p1 Ubuntu-1", true, true},
		{"OpenSSH_8.4p1 Debian-5", false, true},
		{"OpenSSH_for_Windows_8.9p1, LibreSSL 3.8.2", true, true},
		{"OpenSSH_for_Windows_7.7p1", false, true},
		{"dbclient 2020.81", false, false},
		{"", false, false},
	}
	for _, tc := range cases {
		got, readable := versionAtLeast([]byte(tc.banner), 8, 5)
		if got != tc.want || readable != tc.readable {
			t.Errorf("versionAtLeast(%q, 8.5) = (%v, %v), want (%v, %v)", tc.banner, got, readable, tc.want, tc.readable)
		}
	}
}

func TestSSHVersionMemoReadsTheBannerOnce(t *testing.T) {
	var reads atomic.Int32
	version := &SSHVersion{knownHostsCommand: sync.OnceValue(func() bool {
		reads.Add(1)
		return true
	})}
	for range 3 {
		if got := version.knownHostsCommandOff(); len(got) != 2 {
			t.Fatalf("a supported ssh must switch the KnownHostsCommand off, got %v", got)
		}
	}
	if reads.Load() != 1 {
		t.Fatalf("the banner must be read once per process, read %d times", reads.Load())
	}
}
