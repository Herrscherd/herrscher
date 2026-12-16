package config

import "testing"

func TestEveryFallbackValueHasItsOwnName(t *testing.T) {
	names := make(map[string]Fallback)
	for _, value := range Fallbacks() {
		name := fallbackNames()[value]
		if name == "" {
			t.Fatalf("Fallback(%d) has no name", int(value))
		}
		if other, taken := names[name]; taken {
			t.Fatalf("Fallback(%d) and Fallback(%d) are both named %q", other, value, name)
		}
		names[name] = value
	}
}

func TestAnUnnamedFallbackValueSaysSo(t *testing.T) {
	if got := fallbackCount.String(); got != "Fallback(3)" {
		t.Fatalf("fallbackCount.String() = %q, want the value shown rather than a silent name", got)
	}
}
