package gitenv

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAGitFileLargerThanTheBoundIsRefusedInsteadOfRead(t *testing.T) {
	cases := []struct {
		name    string
		content string
		refused bool
	}{
		{"a small gitdir file is read", "gitdir: /elsewhere\n", false},
		{"an oversized gitdir file is refused", "gitdir: /elsewhere\n" + strings.Repeat("#", maxGitFileSize), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			top := t.TempDir()
			if err := os.WriteFile(filepath.Join(top, gitMarker), []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			gitDir, _, err := ownLocations(top, nil)
			var refusal WorktreeRedirectError
			if tc.refused {
				if !errors.As(err, &refusal) {
					t.Fatalf("err = %v, want WorktreeRedirectError", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v, want the gitdir read", err)
			}
			if gitDir != "/elsewhere" {
				t.Fatalf("gitDir = %q, want /elsewhere", gitDir)
			}
		})
	}
}
