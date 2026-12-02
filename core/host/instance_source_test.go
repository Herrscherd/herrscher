package host

import "testing"

func TestAnIDSourceNamesItselfAndItsZeroValueMeansNoSetting(t *testing.T) {
	names := map[IDSource]string{0: "unset", IDFromFlag: "flag", IDFromEnv: "env", IDFromConfig: "config"}
	for source, want := range names {
		if got := source.String(); got != want {
			t.Fatalf("IDSource(%d).String() = %q, want %q", int(source), got, want)
		}
	}
	if got := FirstIDSetting(IDSetting{From: IDFromFlag}, IDSetting{Value: "a", From: IDFromEnv}, IDSetting{Value: "b", From: IDFromConfig}); got != (IDSetting{Value: "a", From: IDFromEnv}) {
		t.Fatalf("FirstIDSetting = %+v, want the first setting with a value", got)
	}
	if got := FirstIDSetting(IDSetting{From: IDFromEnv}); got != (IDSetting{}) {
		t.Fatalf("FirstIDSetting with no value = %+v, want the zero setting", got)
	}
}
