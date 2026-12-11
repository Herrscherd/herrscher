package contextwindow

import (
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	declaringKind  = "testbackend"
	declaredWindow = 150_000
)

func TestMain(m *testing.M) {
	contracts.Default.Register(contracts.Plugin{
		Manifest:    contracts.Manifest{Kind: declaringKind, Category: contracts.CategoryBackend},
		Declaration: &contracts.BackendDeclaration{ContextWindow: declaredWindow},
	})
	os.Exit(m.Run())
}

func TestLimitIsTheSizeTheVendorDeclares(t *testing.T) {
	for _, vendor := range []string{declaringKind, strings.ToUpper(declaringKind)} {
		if got := (Limits{}).Limit(vendor); got != declaredWindow {
			t.Fatalf("Limit(%q) = %d, want %d", vendor, got, declaredWindow)
		}
	}
}

func TestLimitFallsBackForUnknownVendor(t *testing.T) {
	if got := (Limits{}).Limit("nobody-ships-this"); got != Fallback() {
		t.Fatalf("Limit = %d, want fallback %d", got, Fallback())
	}
}

func TestLimitTableOverridesTheDefaultForItsVendor(t *testing.T) {
	limits := NewLimits("", map[string]int{"cedar": 400_000})
	if got := limits.Limit("cedar"); got != 400_000 {
		t.Fatalf("Limit(cedar) = %d, want the table's 400000", got)
	}
	if got := limits.Limit("Cedar"); got != 400_000 {
		t.Fatalf("Limit(Cedar) = %d, want the table's 400000 whatever the case", got)
	}
	if got := limits.Limit("banyan"); got != 200_000 {
		t.Fatalf("Limit(banyan) = %d, want the default 200000 untouched by cedar's entry", got)
	}
}

func TestLimitEnvWinsOverTheTableForEveryVendor(t *testing.T) {
	limits := NewLimits("12345", map[string]int{"cedar": 400_000})
	for _, vendor := range []string{"cedar", "banyan", "nobody-ships-this"} {
		if got := limits.Limit(vendor); got != 12345 {
			t.Fatalf("Limit(%s) = %d, want the env's 12345", vendor, got)
		}
	}
}

func TestLimitIgnoresInvalidEnv(t *testing.T) {
	for _, raw := range []string{"0", "-3", "many"} {
		limits := NewLimits(raw, map[string]int{"cedar": 400_000})
		if got := limits.Limit("cedar"); got != 400_000 {
			t.Fatalf("Limit(cedar) with env %q = %d, want the table's 400000", raw, got)
		}
		if got := limits.Limit("banyan"); got != 200_000 {
			t.Fatalf("Limit(banyan) with env %q = %d, want 200000", raw, got)
		}
	}
}

func TestCheckOverrideReportsOnlyInvalidValues(t *testing.T) {
	cases := map[string]bool{"": false, "12345": false, "0": true, "-3": true, "many": true}
	for raw, wantErr := range cases {
		if err := CheckOverride(raw); (err != nil) != wantErr {
			t.Fatalf("CheckOverride(%q) = %v, want error %t", raw, err, wantErr)
		}
	}
}

func TestLimitForPrefersOverrideAndTableThenModelWindow(t *testing.T) {
	if got := (Limits{}).LimitFor("banyan", 350_000); got != 350_000 {
		t.Fatalf("model window ignored: got %d, want 350000", got)
	}
	if got := (Limits{}).LimitFor(declaringKind, 0); got != declaredWindow {
		t.Fatalf("zero model window must fall back to the declared size, got %d", got)
	}
	table := NewLimits("", map[string]int{"banyan": 123_000})
	if got := table.LimitFor("banyan", 350_000); got != 123_000 {
		t.Fatalf("config table must win over the model window, got %d", got)
	}
	env := NewLimits("999", nil)
	if got := env.LimitFor("banyan", 350_000); got != 999 {
		t.Fatalf("env override must win over the model window, got %d", got)
	}
}
