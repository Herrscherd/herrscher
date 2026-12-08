package manager

import "context"

// CloseGuard is told when a session close starts and settles with its error.
type CloseGuard interface {
	BeginClose(name string) func(error)
}

type closeGuardKey struct{}

// WithCloseGuard attaches guard to ctx so every close run under ctx reports to it.
func WithCloseGuard(ctx context.Context, guard CloseGuard) context.Context {
	return context.WithValue(ctx, closeGuardKey{}, guard)
}

// GuardClose runs a close of name, reporting its start and its error to the guard in ctx.
func GuardClose(ctx context.Context, name string, run func() error) error {
	finish := func(error) {}
	if guard, ok := ctx.Value(closeGuardKey{}).(CloseGuard); ok {
		finish = guard.BeginClose(name)
	}
	err := run()
	finish(err)
	return err
}
