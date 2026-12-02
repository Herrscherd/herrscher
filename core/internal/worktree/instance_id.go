package worktree

// InstanceID returns the identifier of the herrscher instance that owns the worktrees of this Worktreer.
func (w *Worktreer) InstanceID() string {
	return w.instanceID
}
