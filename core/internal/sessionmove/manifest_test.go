package sessionmove

import (
	"errors"
	"testing"
)

func TestParseManifestRefusesWhatIsNotJSON(t *testing.T) {
	if _, err := ParseManifest("{not json"); !errors.Is(err, ErrManifest) {
		t.Fatalf("err = %v, want ErrManifest", err)
	}
	if manifest, err := ParseManifest(""); err != nil || manifest != (Manifest{}) {
		t.Fatalf("ParseManifest of nothing = %+v, %v, want the zero manifest", manifest, err)
	}
	if manifest, err := ParseManifest(`{"branch":"feat"}`); err != nil || manifest.Branch != "feat" {
		t.Fatalf("ParseManifest = %+v, %v, want the branch feat", manifest, err)
	}
}
