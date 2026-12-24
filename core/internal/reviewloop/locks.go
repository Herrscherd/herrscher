package reviewloop

import (
	"fmt"
	"sync"
)

type keyedLocks struct {
	mu    sync.Mutex
	locks map[string]*countedLock
}

type countedLock struct {
	mutex sync.Mutex
	users int
}

func (k *keyedLocks) lock(key string) func() {
	k.mu.Lock()
	if k.locks == nil {
		k.locks = make(map[string]*countedLock)
	}
	entry, ok := k.locks[key]
	if !ok {
		entry = &countedLock{}
		k.locks[key] = entry
	}
	entry.users++
	k.mu.Unlock()
	entry.mutex.Lock()
	return func() {
		entry.mutex.Unlock()
		k.release(key, entry)
	}
}

func (k *keyedLocks) release(key string, entry *countedLock) {
	k.mu.Lock()
	defer k.mu.Unlock()
	entry.users--
	if entry.users == 0 {
		delete(k.locks, key)
	}
}

func observationKey(session string, number int) string {
	return fmt.Sprintf("%s#%d", session, number)
}
