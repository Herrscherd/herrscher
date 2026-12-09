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
		{[]string{"--attr-source", "HEAD", "status"}, 2},
		{[]string{"--attr-source", "config", "-c", "a=b", "fetch"}, 4},
		{[]string{"--attr-source=HEAD", "status"}, 1},
		{[]string{"--git-dir=x", "--attr-source", "config", "status"}, 3},
		{[]string{"--namespace=x", "--config-env=a=ENV", "status"}, 2},
		{[]string{"--exec-path=/x", "status"}, 1},
		{[]string{"--html-path", "status"}, 1},
		{[]string{"--man-path", "status"}, 1},
		{[]string{"--info-path", "status"}, 1},
		{[]string{"--super-prefix=p", "status"}, 1},
		{[]string{"--no-pager", "status"}, 1},
		{[]string{"status", "-C", "d"}, 0},
	}
	for _, tc := range cases {
		if got := verbAt(tc.args); got != tc.want {
			t.Errorf("verbAt(%q) = %d, want %d", tc.args, got, tc.want)
		}
	}
}
