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

func TestCheckBranchAcceptsNames(t *testing.T) {
	for _, branch := range []string{"session/inst/alpha", "feat/x_y", "main", "sevil"} {
		if err := CheckBranch(branch); err != nil {
			t.Errorf("CheckBranch(%q) = %v, want nil", branch, err)
		}
	}
}

func TestCheckBranchRefusesFlagLikeNames(t *testing.T) {
	for _, branch := range []string{"-", "-sevil", "--output=/tmp/x", "--strategy=evil"} {
		if err := CheckBranch(branch); !errors.Is(err, ErrLooksLikeFlag) {
			t.Errorf("CheckBranch(%q) = %v, want ErrLooksLikeFlag", branch, err)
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

func TestCheckBranchRefusesRefNamesThatAreNotBranchNames(t *testing.T) {
	for _, branch := range []string{"alpha@{0}", "alpha~1", "HEAD", "a..b", "alpha.lock", "a b"} {
		if err := CheckBranch(branch); !errors.Is(err, ErrBadBranch) {
			t.Errorf("CheckBranch(%q) = %v, want ErrBadBranch", branch, err)
		}
	}
}

func TestCheckBranchRefusesAFlagBeforeCheckingTheRefName(t *testing.T) {
	if err := CheckBranch("-alpha"); !errors.Is(err, ErrLooksLikeFlag) {
		t.Errorf("CheckBranch(-alpha) = %v, want ErrLooksLikeFlag", err)
	}
}
