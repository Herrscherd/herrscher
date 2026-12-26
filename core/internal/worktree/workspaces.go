package worktree

// Occupant is a session: the worktree it runs in, empty when it has none, the repository it was opened on, empty when
// it names none, and the host it runs on, empty for this machine.
type Occupant struct {
	Session    string
	Path       string
	Repository string
	Archived   bool
	Host       string
}

func (o Occupant) holds() bool {
	return !o.Archived && o.Path != "" && o.Host == ""
}

// Project is a project of the workspace and the names of the repositories it adds to its own folder.
type Project struct {
	Name         string
	Repositories []string
}

// Workspaces is what an [Inventory] needs to know of the workspace: where its folders are, and who works in them.
type Workspaces interface {
	// Root returns the workspace folder, empty when none is set.
	Root() string
	// Folder returns the folder of the project or repository called name, and false when the name cannot be one or
	// no workspace is set.
	Folder(name string) (string, bool)
	// CheckRepository returns why repository cannot be named along with project, and nil when it can.
	CheckRepository(project, repository string) error
	// Projects returns every project of the workspace.
	Projects() []Project
	// Occupants returns every session, on this machine or another host, archived ones included.
	Occupants() []Occupant
}
