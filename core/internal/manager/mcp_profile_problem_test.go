package manager

import (
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestMCPProfileProblemNamesEmptyAndSymlinkedFiles(t *testing.T) {
	cases := []struct {
		name string
		err  error
		key  clitext.Key
		want clitext.Params
	}{
		{
			name: "empty server name",
			err:  fmt.Errorf("provision: %w", &agent.EmptyProfileServerError{Role: "worker"}),
			key:  clitext.HostErrMCPProfileEmpty,
			want: clitext.Params{clitext.ParamAgent: "roled", clitext.ParamRole: "worker"},
		},
		{
			name: "symbolic link",
			err:  fmt.Errorf("provision: %w", &agent.SymlinkedFileError{Path: "/wt/.mcp.json"}),
			key:  clitext.HostErrMaterializeSymlink,
			want: clitext.Params{clitext.ParamAgent: "roled", clitext.ParamPath: "/wt/.mcp.json"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			key, params, ok := MCPProfileProblem(tc.err, "roled")
			if !ok || key != tc.key {
				t.Fatalf("problem = %q (ok %v), want %q", key, ok, tc.key)
			}
			for name, value := range tc.want {
				if params[name] != value {
					t.Fatalf("param %s = %v, want %v", name, params[name], value)
				}
			}
		})
	}
}
