package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/outbox"
)

func loadOutboundConfig(t *testing.T, megabytes string) (Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"outboundFileMaxMB": `+megabytes+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestLoadReadsAnOutboundFileMaxMBOutOfRangeAsTheDefault(t *testing.T) {
	cases := []struct {
		name      string
		megabytes string
		reason    error
	}{
		{name: "negative", megabytes: "-1", reason: errOutboundFileNegative},
		{name: "above the maximum", megabytes: "1025", reason: errOutboundFileTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := loadOutboundConfig(t, tc.megabytes)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.EffectiveOutboundMaxBytes() != outbox.DefaultMaxBytes || len(cfg.Ignored) != 1 || !errors.Is(cfg.Ignored[0].Reason, tc.reason) {
				t.Fatalf("max %d, ignored %+v, want the default and %v", cfg.EffectiveOutboundMaxBytes(), cfg.Ignored, tc.reason)
			}
		})
	}
}

func TestEffectiveOutboundMaxBytes(t *testing.T) {
	cases := []struct {
		name      string
		megabytes string
		wantBytes int64
	}{
		{name: "zero keeps the default", megabytes: "0", wantBytes: outbox.DefaultMaxBytes},
		{name: "valid size gives its bytes", megabytes: "5", wantBytes: 5 << 20},
		{name: "maximum is accepted", megabytes: "1024", wantBytes: 1024 << 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := loadOutboundConfig(t, tc.megabytes)
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.EffectiveOutboundMaxBytes(); got != tc.wantBytes {
				t.Fatalf("EffectiveOutboundMaxBytes = %d, want %d", got, tc.wantBytes)
			}
		})
	}
}
