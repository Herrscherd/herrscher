package workplace

import (
	"context"
	"errors"
)

var (
	// ErrReserved is what a machine answers when another process holds the folder asked for.
	ErrReserved = errors.New("the folder is reserved by another process")
	// ErrBranchExists is what a machine answers when the branch to create is already there.
	ErrBranchExists = errors.New("the branch already exists")
	// ErrUnmanaged is what a machine answers when the folder to remove is not one it created for a session.
	ErrUnmanaged = errors.New("the folder is not the folder of a session")
	// ErrRepositorySpec is what the forge answers when the repository to clone is not one it can name.
	ErrRepositorySpec = errors.New("the repository to clone is not one the forge can name")
	// ErrNotResumable is what a machine answers when the folder asked for is not a worktree a session can take over.
	ErrNotResumable = errors.New("the folder is not a free worktree of the project")
)

// Checkout is the working copy a session was given. Path is empty when the directory is not a repository. Base is the ref its branch starts from, empty when the copy or its branch was already there. Created is the branch made for it, when one was asked for.
type Checkout struct {
	Path    string
	Base    string
	Created Branch
}

// Branch is a branch created for a session, and the commit it started from.
type Branch struct {
	Name  string
	Start string
}

// Asked is the working copy a session needs: a branch of its own name when Branch is empty, the usual start when Base is.
type Asked struct {
	Directory string
	Session   string
	Branch    string
	Base      string
}

// Repositories gives where a machine keeps its repositories. Root is empty when it keeps none.
type Repositories interface {
	Root() string
	Directory(repository string) string
	Ensure(ctx context.Context, project, directory string) error
}

// Copies makes and removes the working copies of the sessions on a machine.
type Copies interface {
	CopyPath(directory, session string) string
	SessionBranch(session string) string
	BranchAt(ctx context.Context, path string) (string, error)
	Exists(ctx context.Context, directory, session string) bool
	Reserve(path string) (release func(), err error)
	Checkout(ctx context.Context, asked Asked) (Checkout, error)
	Remove(ctx context.Context, directory, path string, force bool) error
	DropBranch(ctx context.Context, directory string, created Branch) error
	Resume(ctx context.Context, directory, path string) error
}

// Scratches makes and removes the plain folders of the sessions that work on no repository.
type Scratches interface {
	ScratchPath(directory, session string) string
	Scratch(directory, session string) (path string, reused bool, err error)
	RemoveScratch(directory, path string) error
}

// Machine is where the folder of a session lives.
type Machine interface {
	Repositories
	Copies
	Scratches
}

// Machines finds a machine by the name of its host, empty for this one.
type Machines interface {
	On(host string) (Machine, error)
}

// Projects answers for the registered projects. StartBase is the ref a new working copy of a project starts from on this machine, empty when it starts from where the repository stands.
type Projects interface {
	Named(name string) bool
	Repository(project, asked string) (string, error)
	StartBase(ctx context.Context, project, directory string) string
}

// Holder is a session that records a folder.
type Holder struct {
	Session string
	Folder  string
}

// Sessions knows the folders the sessions record, and the file that records them.
type Sessions interface {
	Holding(session, host, path string) (Holder, bool)
	File() string
}

// Forge brings one of its repositories under root and returns its directory. ForgeName is what a person calls it.
type Forge interface {
	ForgeName() string
	Clone(ctx context.Context, spec, root string) (directory string, err error)
}
