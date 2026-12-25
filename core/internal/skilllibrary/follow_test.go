package skilllibrary

import (
	"errors"
	"testing"
)

func TestFollowRefusesAnEmptyOrigin(t *testing.T) {
	lib := Open(t.TempDir(), nil)
	if _, err := lib.AddFollow(t.Context(), Follow{}); !errors.Is(err, ErrOriginMissing) {
		t.Fatalf("AddFollow without origin = %v, want ErrOriginMissing", err)
	}
	if follows, err := lib.Follows(); err != nil || len(follows) != 0 {
		t.Fatalf("follows = %v, %v: a follow without origin was recorded", follows, err)
	}
}
