package sessionforge

import "testing"

func TestWorktreeOfReadsThePorcelainListWithoutGit(t *testing.T) {
	const ref = "refs/heads/feat"
	cases := []struct {
		name      string
		porcelain string
		wantPath  string
		wantFound bool
	}{
		{
			name:      "a checked out branch is found with its path",
			porcelain: "worktree /repo\nHEAD 1\nbranch refs/heads/master\n\nworktree /repo-feat\nHEAD 2\nbranch refs/heads/feat\n",
			wantPath:  "/repo-feat",
			wantFound: true,
		},
		{
			name:      "a prunable worktree still holding the branch is kept",
			porcelain: "worktree /gone\nHEAD 2\nbranch refs/heads/feat\nprunable gitdir file points to non-existent location\n",
			wantPath:  "/gone",
			wantFound: true,
		},
		{
			name:      "a locked worktree still holding the branch is kept",
			porcelain: "worktree /locked\nHEAD 2\nbranch refs/heads/feat\nlocked\n",
			wantPath:  "/locked",
			wantFound: true,
		},
		{
			name:      "a detached worktree does not hold the branch",
			porcelain: "worktree /detached\nHEAD 2\ndetached\n",
			wantFound: false,
		},
		{
			name:      "a path with spaces is returned whole",
			porcelain: "worktree /home/me/my work\nHEAD 2\nbranch refs/heads/feat\n",
			wantPath:  "/home/me/my work",
			wantFound: true,
		},
		{
			name:      "an absent branch is not found",
			porcelain: "worktree /repo\nHEAD 1\nbranch refs/heads/master\n",
			wantFound: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path, found := worktreeOf(tc.porcelain, ref)
			if found != tc.wantFound || path != tc.wantPath {
				t.Fatalf("worktreeOf = (%q, %t), want (%q, %t)", path, found, tc.wantPath, tc.wantFound)
			}
		})
	}
}
