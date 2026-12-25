package compaction

type request struct {
	instruction string
	done        chan struct{}
	queued      bool
}

// Request asks for a compaction after the turns already queued, and reports whether it joined one that
// was waiting. The instruction given last wins. queue puts the compaction in the queue of the turns.
func (r *Runner) Request(instruction string, queue func() bool) (bool, error) {
	asked, joined := r.register(instruction)
	if joined {
		<-asked.done
	} else {
		asked.queued = queue()
		if !asked.queued {
			r.withdraw(asked)
		}
		close(asked.done)
	}
	if !asked.queued {
		return joined, queueFull(r.needs.Session)
	}
	return joined, nil
}

func (r *Runner) register(instruction string) (*request, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.waiting != nil {
		if instruction != "" {
			r.waiting.instruction = instruction
		}
		return r.waiting, true
	}
	r.waiting = &request{instruction: instruction, done: make(chan struct{})}
	return r.waiting, false
}

func (r *Runner) withdraw(asked *request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.waiting == asked {
		r.waiting = nil
	}
}

func (r *Runner) takeInstruction() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	waiting := r.waiting
	if waiting == nil {
		return ""
	}
	r.waiting = nil
	return waiting.instruction
}
