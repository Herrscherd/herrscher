package startupsecret

import (
	"os"
	"slices"
	"testing"
)

const announceSecret = "0123456789abcdef0123456789abcdef"

func capturedFrom(env map[string]string, names ...string) *Secret {
	secret := newSecret(names...)
	secret.capture(
		func(name string) string { return env[name] },
		func(name string) error { delete(env, name); return nil },
	)
	return secret
}

func isolateSecrets(t *testing.T) {
	t.Helper()
	gateway, announce, webhook := Gateway, AnnounceKey, WebhookSecret
	t.Cleanup(func() { Gateway, AnnounceKey, WebhookSecret = gateway, announce, webhook })
	Gateway, AnnounceKey, WebhookSecret = newSecret(GatewayURLVar, GatewayTokenVar), newSecret(AnnounceKeyVar), newSecret(WebhookSecretVar)
}

func TestCaptureTakesEveryVariableOutOfTheEnvironment(t *testing.T) {
	env := map[string]string{GatewayURLVar: "https://gw", GatewayTokenVar: "tok", "OTHER": "kept"}
	secret := capturedFrom(env, GatewayURLVar, GatewayTokenVar)
	if len(env) != 1 || env["OTHER"] != "kept" {
		t.Fatalf("environment after the capture = %v, want only the variable of nobody", env)
	}
	if secret.Value(GatewayURLVar) != "https://gw" || secret.Value(GatewayTokenVar) != "tok" {
		t.Fatalf("captured pair = %q %q", secret.Value(GatewayURLVar), secret.Value(GatewayTokenVar))
	}
}

func TestASecondCaptureKeepsTheFirst(t *testing.T) {
	secret := capturedFrom(map[string]string{AnnounceKeyVar: announceSecret}, AnnounceKeyVar)
	late := map[string]string{AnnounceKeyVar: "late"}
	secret.capture(
		func(name string) string { return late[name] },
		func(name string) error { delete(late, name); return nil },
	)
	if got := secret.Value(AnnounceKeyVar); got != announceSecret {
		t.Fatalf("Value() after a second capture = %q, want the first one", got)
	}
	if len(late) != 0 {
		t.Fatalf("environment after the second capture = %v, want it clean", late)
	}
}

func TestEnvPairsCarryTheWholeSecretOrNothing(t *testing.T) {
	whole := capturedFrom(map[string]string{GatewayURLVar: "https://gw", GatewayTokenVar: "tok"}, GatewayURLVar, GatewayTokenVar)
	if got, want := whole.EnvPairs(), []string{GatewayURLVar + "=https://gw", GatewayTokenVar + "=tok"}; !slices.Equal(got, want) {
		t.Errorf("EnvPairs() = %v, want %v", got, want)
	}
	half := capturedFrom(map[string]string{GatewayURLVar: "https://gw"}, GatewayURLVar, GatewayTokenVar)
	if got := half.EnvPairs(); len(got) != 0 {
		t.Errorf("EnvPairs() of half a secret = %v, want empty", got)
	}
	if got := capturedFrom(make(map[string]string), AnnounceKeyVar).EnvPairs(); len(got) != 0 {
		t.Errorf("EnvPairs() without a secret = %v, want empty", got)
	}
}

func TestCaptureAllLeavesTheProcessEnvironmentClean(t *testing.T) {
	isolateSecrets(t)
	carried := map[string]string{
		GatewayURLVar: "https://gw", GatewayTokenVar: "tok",
		AnnounceKeyVar: announceSecret, WebhookSecretVar: "0123456789abcdef-test",
	}
	for name, value := range carried {
		t.Setenv(name, value)
	}
	CaptureAll()
	for name := range carried {
		if _, still := os.LookupEnv(name); still {
			t.Errorf("%s survived the capture: every vendor CLI would inherit it", name)
		}
	}
	for name, secret := range map[string]*Secret{
		GatewayURLVar: Gateway, GatewayTokenVar: Gateway, AnnounceKeyVar: AnnounceKey, WebhookSecretVar: WebhookSecret,
	} {
		if got := secret.Value(name); got != carried[name] {
			t.Errorf("%s = %q after the capture, want %q", name, got, carried[name])
		}
	}
	creds, err := GatewayCreds()
	if err != nil {
		t.Fatalf("GatewayCreds after the capture: %v", err)
	}
	if creds.BaseURL() != "https://gw" || creds.Token() != "tok" {
		t.Fatalf("GatewayCreds = %q %q", creds.BaseURL(), creds.Token())
	}
}

func TestGatewayCredsReadTheEnvironmentBeforeTheCapture(t *testing.T) {
	isolateSecrets(t)
	t.Setenv(GatewayURLVar, "https://gw")
	t.Setenv(GatewayTokenVar, "")
	if _, err := GatewayCreds(); err == nil {
		t.Fatal("GatewayCreds accepted a URL with no token")
	}
	t.Setenv(GatewayTokenVar, "tok")
	creds, err := GatewayCreds()
	if err != nil {
		t.Fatalf("GatewayCreds: %v", err)
	}
	if creds.BaseURL() != "https://gw" || creds.Token() != "tok" {
		t.Fatalf("GatewayCreds = %q %q", creds.BaseURL(), creds.Token())
	}
}
