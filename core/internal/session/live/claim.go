package live

// ClaimIdle holds the turn of a session that has nothing to do, until the returned function is called. A session that does not run is always idle.
func (t *Table) ClaimIdle(name string) (func(), bool) {
	session := t.Lookup(name)
	if session == nil {
		return func() {}, true
	}
	if session.Backlog.Len() > 0 {
		return nil, false
	}
	return session.Engine.Claim()
}

// ClaimTurnSlot holds a session, whether it runs or not, so that neither a turn nor a start happens until the returned function is called.
func (t *Table) ClaimTurnSlot(name string) (func(), bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.claimed[name] || t.starting[name] {
		return nil, false
	}
	release := func() {}
	if session := t.running[name]; session != nil {
		held, idle := session.Engine.Claim()
		if !idle {
			return nil, false
		}
		release = held
	}
	t.claimed = raised(t.claimed, name)
	return func() {
		release()
		t.lower(t.claimed, name)
	}, true
}

// BeginStart holds the start of a session until the returned function is called. It is refused while another start or a claim holds it.
func (t *Table) BeginStart(name string) (func(), bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.claimed[name] || t.starting[name] {
		return nil, false
	}
	t.starting = raised(t.starting, name)
	return func() { t.lower(t.starting, name) }, true
}

func raised(flags map[string]bool, name string) map[string]bool {
	if flags == nil {
		flags = make(map[string]bool)
	}
	flags[name] = true
	return flags
}

func (t *Table) lower(flags map[string]bool, name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(flags, name)
}
