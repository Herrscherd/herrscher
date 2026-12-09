package gitenv

import "testing"

func TestVerbAtSkipsTheValueOfGlobalOptions(t *testing.T) {
	cases := []struct {
		args []string
		want int
	}{
		{[]string{"status"}, 0},
		{[]string{"-C", "d", "status"}, 2},
		{[]string{"-C", "d", "-C", "e", "status"}, 4},
		{[]string{"-c", "a=b", "status"}, 2},
		{[]string{"--git-dir", "x", "status"}, 2},
		{[]string{"--git-dir=x", "status"}, 1},
		{[]string{"--work-tree", "x", "status"}, 2},
		{[]string{"--namespace", "x", "status"}, 2},
		{[]string{"--config-env", "a=ENV", "status"}, 2},
		{[]string{"--no-pager", "status"}, 1},
		{[]string{"status", "-C", "d"}, 0},
	}
	for _, tc := range cases {
		if got := verbAt(tc.args); got != tc.want {
			t.Errorf("verbAt(%q) = %d, want %d", tc.args, got, tc.want)
		}
	}
}
