package workplace_test

import (
	"context"
	"log/slog"
	"path"

	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

type world struct {
	root       string
	copyPath   string
	created    workplace.Branch
	present    bool
	base       string
	reserveErr error
	copyErr    error
	scratchErr error
	removeErr  error
	dropErr    error
	cloneErr   error
	holder     *workplace.Holder
	resumeErr  error
	exclusive  bool
	onReserve  func()

	steps   []string
	asked   workplace.Asked
	holding int
}

const testForge = "forge"

func newWorld() *world {
	return &world{root: "/ws", copyPath: "/wt/demo"}
}

func (w *world) desk() *workplace.Desk {
	return workplace.New(workplace.Needs{
		Machines: w,
		Projects: w,
		Sessions: w,
		Forge:    w,
		Log:      slog.New(slog.DiscardHandler),
	})
}

func (w *world) did(step string) { w.steps = append(w.steps, step) }

func (w *world) On(string) (workplace.Machine, error) { return w, nil }

func (w *world) Root() string { return w.root }

func (w *world) Directory(repository string) string { return path.Join(w.root, repository) }

func (w *world) Ensure(_ context.Context, project, directory string) error {
	w.did("ensure " + project + " in " + directory)
	return nil
}

func (w *world) CopyPath(directory, session string) string {
	return path.Join(directory, "copies", session)
}

func (w *world) SessionBranch(session string) string { return "session/" + session }

func (w *world) BranchAt(context.Context, string) (string, error) { return "session/first", nil }

func (w *world) Exists(context.Context, string, string) bool { return w.present }

func (w *world) Reserve(string) (func(), error) {
	if w.reserveErr != nil {
		return nil, w.reserveErr
	}
	if w.exclusive && w.holding > 0 {
		return nil, workplace.ErrReserved
	}
	w.holding++
	if w.onReserve != nil {
		w.onReserve()
	}
	return func() { w.holding-- }, nil
}

func (w *world) Checkout(_ context.Context, asked workplace.Asked) (workplace.Checkout, error) {
	w.asked = asked
	if w.copyErr != nil {
		return workplace.Checkout{}, w.copyErr
	}
	w.did("checkout")
	return workplace.Checkout{Path: w.copyPath, Base: asked.Base, Created: w.created}, nil
}

func (w *world) Resume(_ context.Context, _, folder string) error {
	if w.resumeErr != nil {
		return w.resumeErr
	}
	w.did("resume " + folder)
	return nil
}

func (w *world) Remove(_ context.Context, _, folder string, force bool) error {
	if w.removeErr != nil {
		return w.removeErr
	}
	if force {
		w.did("remove by force " + folder)
		return nil
	}
	w.did("remove " + folder)
	return nil
}

func (w *world) DropBranch(_ context.Context, _ string, created workplace.Branch) error {
	if w.dropErr != nil {
		return w.dropErr
	}
	w.did("drop " + created.Name + " at " + created.Start)
	return nil
}

func (w *world) ScratchPath(directory, session string) string {
	return path.Join(directory, "scratch", session)
}

func (w *world) Scratch(directory, session string) (string, bool, error) {
	if w.scratchErr != nil {
		return "", false, w.scratchErr
	}
	w.did("scratch")
	return w.ScratchPath(directory, session), w.present, nil
}

func (w *world) RemoveScratch(_, folder string) error {
	w.did("remove scratch " + folder)
	return w.removeErr
}

func (w *world) Named(name string) bool { return name != "not a project" }

func (w *world) Repository(project, asked string) (string, error) {
	if asked != "" {
		return asked, nil
	}
	return project, nil
}

func (w *world) StartBase(context.Context, string, string) string { return w.base }

func (w *world) Holding(string, string, string) (workplace.Holder, bool) {
	if w.holder == nil {
		return workplace.Holder{}, false
	}
	return *w.holder, true
}

func (w *world) File() string { return "/state.json" }

func (w *world) ForgeName() string { return testForge }

func (w *world) Clone(context.Context, string, string) (string, error) {
	if w.cloneErr != nil {
		return "", w.cloneErr
	}
	w.did("clone")
	return path.Join(w.root, "cloned"), nil
}
