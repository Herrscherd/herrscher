package runner

import "testing"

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
		{"dbclient 2020.81", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := versionAtLeast([]byte(tc.banner), 8, 5); got != tc.want {
			t.Errorf("versionAtLeast(%q, 8.5) = %v, want %v", tc.banner, got, tc.want)
		}
	}
}
