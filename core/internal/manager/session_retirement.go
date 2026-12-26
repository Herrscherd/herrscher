package manager

import "context"

// RetirementPlanner plans what closing session deletes at the forge. It runs before the work directory goes, and the
// func it returns runs once the session is recorded as closed. That func returns the sentence the close answer adds,
// or "" when nothing was retired.
type RetirementPlanner func(ctx context.Context, session string) func(ctx context.Context) string

// SetRetirement wires the deletion of what a closed session left at the forge. nil skips it.
func (h *Handler) SetRetirement(plan RetirementPlanner) {
	h.retirement = plan
}

type retirementSkipped struct{}

// WithoutRetirement marks ctx as a close whose retirement the caller already runs, so the close does not run it twice.
func WithoutRetirement(ctx context.Context) context.Context {
	return context.WithValue(ctx, retirementSkipped{}, true)
}

func (h *Handler) planRetirement(ctx context.Context, session string) func(context.Context) string {
	if h.retirement == nil || ctx.Value(retirementSkipped{}) != nil {
		return nil
	}
	return h.retirement(ctx, session)
}
