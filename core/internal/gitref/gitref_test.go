package gitref

import (
	"errors"
	"testing"
)

func TestCheckBaseAcceptsRevisions(t *testing.T) {
	for _, base := range []string{"", "main", "origin/main", "session/alpha-1", "feat/x_y"} {
		if err := CheckBase(base); err != nil {
			t.Errorf("CheckBase(%q) = %v, want nil", base, err)
		}
	}
}

func TestCheckBaseRefusesFlagLikeRefs(t *testing.T) {
	for _, base := range []string{"-", "-x", "--output=/tmp/x", "--upload-pack=evil"} {
		if err := CheckBase(base); !errors.Is(err, ErrLooksLikeFlag) {
			t.Errorf("CheckBase(%q) = %v, want ErrLooksLikeFlag", base, err)
		}
	}
}
