package issuewebhook

import (
	"errors"
	"testing"
)

func TestEmptyAddressDisablesTheListener(t *testing.T) {
	cfg, err := ParseConfig("", "")
	if err != nil || cfg.Enabled() {
		t.Fatalf("ParseConfig(empty) = enabled %v, err %v; want disabled and no error", cfg.Enabled(), err)
	}
}

func TestConfigRefusals(t *testing.T) {
	tests := map[string]struct {
		addr, secret string
		want         error
	}{
		"address without secret": {"127.0.0.1:8787", "", ErrSecretMissing},
		"short secret":           {"127.0.0.1:8787", "too-short", ErrSecretShort},
		"address without port":   {"127.0.0.1", "0123456789abcdef", ErrAddress},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := ParseConfig(tc.addr, tc.secret)
			if !errors.Is(err, tc.want) {
				t.Fatalf("ParseConfig(%q) error = %v, want %v", tc.addr, err, tc.want)
			}
		})
	}
}

func TestValidConfigIsEnabled(t *testing.T) {
	cfg, err := ParseConfig("127.0.0.1:8787", "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled() || cfg.Addr() != "127.0.0.1:8787" {
		t.Fatalf("config = enabled %v addr %q", cfg.Enabled(), cfg.Addr())
	}
}
