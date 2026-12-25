package config

import (
	"errors"
	"testing"
)

func TestTheTreatmentOfPluginWritesFailsTowardsAHuman(t *testing.T) {
	for _, tc := range []struct {
		text string
		want PluginWrites
		err  error
	}{
		{"", PluginWritesAllow, nil},
		{" Allow ", PluginWritesAllow, nil},
		{"ASK", PluginWritesAsk, nil},
		{"never", PluginWritesAsk, ErrPluginWrites},
	} {
		got, err := ParsePluginWrites(tc.text)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("ParsePluginWrites(%q) = %v, %v, want %v, %v", tc.text, got, err, tc.want, tc.err)
		}
	}
}
