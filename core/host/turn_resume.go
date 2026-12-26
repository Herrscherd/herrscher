package host

func (t *sessionTable) ResumeParkedTurn(name string) {
	if t.store != nil {
		if sess, ok := t.store.FindSession(name); !ok || sess.Archived {
			return
		}
	}
	if driver := t.Lookup(name); driver != nil {
		driver.Backlog.Resume()
	}
}

func (t *sessionTable) resumeParkedTurns() {
	for _, name := range t.Names() {
		t.ResumeParkedTurn(name)
	}
}
