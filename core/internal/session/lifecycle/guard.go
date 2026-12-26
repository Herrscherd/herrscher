package lifecycle

import "context"

// CloseGuard is told when a session close starts and settles with its error.
type CloseGuard interface {
	BeginClose(name string) func(error)
	Unrecorded(name string) bool
	RefuseResume(name string) error
}

type closeGuardKey struct{}

// WithCloseGuard attaches guard to ctx so every close run under ctx reports to it.
func WithCloseGuard(ctx context.Context, guard CloseGuard) context.Context {
	return context.WithValue(ctx, closeGuardKey{}, guard)
}

// GuardClose runs a close of name, reporting its start and its error to the guard in ctx.
func GuardClose(ctx context.Context, name string, run func() error) error {
	finish := func(error) {}
	if guard, ok := closeGuardFrom(ctx); ok {
		finish = guard.BeginClose(name)
	}
	err := run()
	finish(err)
	return err
}

func closeRecordedUnsaved(ctx context.Context, name string) bool {
	guard, ok := closeGuardFrom(ctx)
	return ok && guard.Unrecorded(name)
}

func refuseResume(ctx context.Context, name string) error {
	guard, ok := closeGuardFrom(ctx)
	if !ok {
		return nil
	}
	return guard.RefuseResume(name)
}

func closeGuardFrom(ctx context.Context) (CloseGuard, bool) {
	guard, ok := ctx.Value(closeGuardKey{}).(CloseGuard)
	return guard, ok
}
