package host

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary/skillcmd"
)

func TestLocalFoldersKeepsOnlyLocalProjectsUnderTheWorkspace(t *testing.T) {
	root := t.TempDir()
	list := []projects.Project{
		{Name: "web"},
		{Name: "remote", Hosts: []string{"vps"}},
		{Name: "api"},
	}

	got := localFolders(root, list)
	want := []skillcmd.ProjectFolder{
		{Project: "web", Dir: filepath.Join(root, "web")},
		{Project: "api", Dir: filepath.Join(root, "api")},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("localFolders = %+v, want %+v", got, want)
	}
}

func TestLocalFoldersIsEmptyWithoutAWorkspace(t *testing.T) {
	if got := localFolders("", []projects.Project{{Name: "web"}}); got != nil {
		t.Fatalf("localFolders without a workspace = %+v, want none", got)
	}
}
