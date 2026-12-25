package signinwait

import "sync"

// Arrivals tells the turns that wait for a person when that person has signed in somewhere. It is safe
// for concurrent use.
type Arrivals struct {
	mu      sync.Mutex
	waiting map[string]chan struct{}
}

// NewArrivals returns arrivals nobody waits for yet.
func NewArrivals() *Arrivals {
	return &Arrivals{waiting: make(map[string]chan struct{})}
}

// Next returns a channel closed at the next sign in of person.
func (a *Arrivals) Next(person string) <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.waiting[person] == nil {
		a.waiting[person] = make(chan struct{})
	}
	return a.waiting[person]
}

// Signal reports that person has just signed in.
func (a *Arrivals) Signal(person string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if next := a.waiting[person]; next != nil {
		close(next)
		delete(a.waiting, person)
	}
}
