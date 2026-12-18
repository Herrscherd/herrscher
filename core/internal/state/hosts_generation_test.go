package state

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestUpdateHostAtAppliesOnlyWhileTheHostIsTheOneRead(t *testing.T) {
	cases := []struct {
		name    string
		remove  bool
		readd   bool
		wantErr error
	}{
		{name: "unchanged host applies"},
		{name: "removed host refuses", remove: true, wantErr: ErrHostReplaced},
		{name: "removed and added back refuses", remove: true, readd: true, wantErr: ErrHostReplaced},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := NewState(filepath.Join(t.TempDir(), "s.json"))
			if err := st.AddHost(Host{Name: "build1"}); err != nil {
				t.Fatal(err)
			}
			generation := st.HostGeneration("build1")
			if tc.remove {
				if _, err := st.RemoveHost("build1"); err != nil {
					t.Fatal(err)
				}
			}
			if tc.readd {
				if err := st.AddHost(Host{Name: "build1"}); err != nil {
					t.Fatal(err)
				}
			}
			applied := false
			_, err := st.UpdateHostAt("build1", generation, func(host *Host) error {
				applied = true
				host.Cores = 4
				return nil
			})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("UpdateHostAt answered %v, want %v", err, tc.wantErr)
			}
			if applied != (tc.wantErr == nil) {
				t.Fatalf("change applied = %v, want %v", applied, tc.wantErr == nil)
			}
		})
	}
}

func TestHostGenerationCountsRemovalsOnly(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "s.json"))
	if err := st.AddHost(Host{Name: "build1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateHost("build1", func(*Host) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got := st.HostGeneration("build1"); got != 0 {
		t.Fatalf("generation after add and update = %d, want 0", got)
	}
	if _, err := st.RemoveHost("build1"); err != nil {
		t.Fatal(err)
	}
	if got := st.HostGeneration("build1"); got != 1 {
		t.Fatalf("generation after removal = %d, want 1", got)
	}
}
