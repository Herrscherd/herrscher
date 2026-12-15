package config

import "testing"

func TestEveryFallbackValueHasItsOwnName(t *testing.T) {
	names := make(map[string]Fallback)
	for _, value := range []Fallback{FallbackUnset, FallbackOff, FallbackAsk} {
		name := value.String()
		if other, taken := names[name]; taken {
			t.Fatalf("Fallback(%d) and Fallback(%d) are both named %q", other, value, name)
		}
		names[name] = value
	}
}

func TestAnUnnamedFallbackValueSaysSo(t *testing.T) {
	if got := Fallback(3).String(); got != "Fallback(3)" {
		t.Fatalf("Fallback(3).String() = %q, want the value shown rather than a silent name", got)
	}
}
