package config

import "testing"

func TestTheDeviceAnnouncementIsOnUnlessTheSettingTurnsItOff(t *testing.T) {
	off := false
	on := true
	cases := []struct {
		name string
		cfg  Config
		want bool
	}{
		{name: "unset", cfg: Config{}, want: true},
		{name: "explicitly on", cfg: Config{DeviceAnnounce: &on}, want: true},
		{name: "explicitly off", cfg: Config{DeviceAnnounce: &off}, want: false},
	}
	for _, tc := range cases {
		if got := tc.cfg.DeviceAnnounceEnabled(); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
