package manage

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestInstallHostHandsServiceInstallAnAbsoluteEnvFile(t *testing.T) {
	t.Chdir(t.TempDir())
	absolute, err := filepath.Abs("rel.env")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args, want []string
	}{
		{[]string{"--env-file", "rel.env", "--cmd", "claude"}, []string{"--env-file", absolute, "--cmd", "claude"}},
		{[]string{"-env-file=rel.env"}, []string{"-env-file=" + absolute}},
		{[]string{"--env-file=rel.env"}, []string{"--env-file=" + absolute}},
		{[]string{"--cmd", "rel.env", "--env-file"}, []string{"--cmd", "rel.env", "--env-file"}},
		{[]string{"--", "--env-file", "rel.env"}, []string{"--", "--env-file", "rel.env"}},
	} {
		got, err := absoluteEnvFileArgs(tc.args)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("service install args for %q = %q, want %q", tc.args, got, tc.want)
		}
	}
}
