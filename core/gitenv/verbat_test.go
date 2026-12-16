package gitenv

import (
	"errors"
	"testing"
)

func TestVerbAtSkipsTheValueOfGlobalOptions(t *testing.T) {
	cases := []struct {
		args []string
		want int
	}{
		{[]string{"status"}, 0},
		{[]string{"-C", "d", "status"}, 2},
		{[]string{"-C", "d", "-C", "e", "status"}, 4},
		{[]string{"-c", "a=b", "status"}, 2},
		{[]string{"--config-env", "a=ENV", "status"}, 2},
		{[]string{"--config-env=a=ENV", "status"}, 1},
		{[]string{"--attr-source", "HEAD", "status"}, 2},
		{[]string{"--attr-source", "config", "-c", "a=b", "fetch"}, 4},
		{[]string{"--attr-source=HEAD", "status"}, 1},
		{[]string{"--shallow-file", "HEAD", "status"}, 2},
		{[]string{"--shallow-file=HEAD", "status"}, 1},
		{[]string{"--shallow-file=HEAD", "--attr-source", "config", "status"}, 3},
		{[]string{"--html-path=p", "--config-env=a=ENV", "status"}, 2},
		{[]string{"--config=a=b", "status"}, 1},
		{[]string{"--exec-path", "--html-path", "status"}, 2},
		{[]string{"--man-path", "status"}, 1},
		{[]string{"--info-path", "status"}, 1},
		{[]string{"-v", "status"}, 1},
		{[]string{"-h", "status"}, 1},
		{[]string{"--list-cmds=main", "status"}, 1},
		{[]string{"--no-pager", "status"}, 1},
		{[]string{"-p", "-P", "--paginate", "status"}, 3},
		{[]string{"--bare", "--no-replace-objects", "--literal-pathspecs", "status"}, 3},
		{[]string{"--glob-pathspecs", "--noglob-pathspecs", "--icase-pathspecs", "status"}, 3},
		{[]string{"--no-optional-locks", "--no-lazy-fetch", "--no-advice", "status"}, 3},
		{[]string{"status", "-C", "d"}, 0},
		{[]string{"status", "--git-dir=x"}, 0},
		{[]string{"log", "--work-tree", "x"}, 0},
	}
	for _, tc := range cases {
		got, err := verbAt(tc.args)
		if err != nil {
			t.Errorf("verbAt(%q) refused: %v", tc.args, err)
		}
		if got != tc.want {
			t.Errorf("verbAt(%q) = %d, want %d", tc.args, got, tc.want)
		}
	}
}

func TestVerbAtRefusesAGlobalOptionThatRedirectsGit(t *testing.T) {
	cases := []struct {
		args     []string
		option   string
		position int
	}{
		{[]string{"--git-dir", "x", "status"}, "--git-dir", 0},
		{[]string{"--git-dir=x", "status"}, "--git-dir", 0},
		{[]string{"--git-dir=", "status"}, "--git-dir", 0},
		{[]string{"--work-tree", "x", "status"}, "--work-tree", 0},
		{[]string{"--work-tree=x", "status"}, "--work-tree", 0},
		{[]string{"--namespace", "x", "status"}, "--namespace", 0},
		{[]string{"--namespace=x", "status"}, "--namespace", 0},
		{[]string{"--super-prefix", "p", "status"}, "--super-prefix", 0},
		{[]string{"--super-prefix=p", "status"}, "--super-prefix", 0},
		{[]string{"-C", "d", "--git-dir", "x", "status"}, "--git-dir", 2},
		{[]string{"-C", "d", "--work-tree=x", "status"}, "--work-tree", 2},
		{[]string{"--namespace=x", "--config-env=a=ENV", "status"}, "--namespace", 0},
	}
	for _, tc := range cases {
		position, err := verbAt(tc.args)
		var redirect GlobalRedirectRefusalError
		if !errors.As(err, &redirect) || redirect.Option != tc.option || position != tc.position {
			t.Errorf("verbAt(%q) = %d, %v, want a GlobalRedirectRefusalError for %s at %d", tc.args, position, err, tc.option, tc.position)
		}
	}
}

func TestVerbAtRefusesAGlobalOptionItDoesNotKnow(t *testing.T) {
	cases := []struct {
		args   []string
		option string
	}{
		{[]string{"--future-opt", "config", "status"}, "--future-opt"},
		{[]string{"-cfoo.bar=1", "status"}, "-cfoo.bar=1"},
		{[]string{"-c=remote.origin.uploadpack=X", "status"}, "-c=remote.origin.uploadpack=X"},
		{[]string{"-Cdir", "status"}, "-Cdir"},
		{[]string{"--no-pager=yes", "status"}, "--no-pager=yes"},
		{[]string{"-x", "status"}, "-x"},
	}
	for _, tc := range cases {
		_, err := verbAt(tc.args)
		var unknown UnknownGlobalOptionError
		if !errors.As(err, &unknown) || unknown.Option != tc.option {
			t.Errorf("verbAt(%q) error = %v, want an UnknownGlobalOptionError for %s", tc.args, err, tc.option)
		}
	}
}
