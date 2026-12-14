package clitext

// Sentinel is a failure whose message is a key of the catalogue. Its Error text is
// the English sentence kept for developers and logs; the command line renders Key
// in the language of the caller.
type Sentinel struct {
	key     Key
	english string
	alias   error
}

// NewSentinel declares a failure with the key of its message and its English sentence.
func NewSentinel(key Key, english string) *Sentinel {
	return &Sentinel{key: key, english: english}
}

// NewSentinelFor declares a failure owned by this module that also matches alias through errors.Is,
// for a sentinel that another module declares and returns.
func NewSentinelFor(key Key, english string, alias error) *Sentinel {
	return &Sentinel{key: key, english: english, alias: alias}
}

// Is reports whether target is the alias of the failure.
func (s *Sentinel) Is(target error) bool {
	return s.alias != nil && target == s.alias
}

// Alias returns the error of another module that the failure stands for, or nil.
func (s *Sentinel) Alias() error {
	return s.alias
}

// Error returns the English sentence of the failure.
func (s *Sentinel) Error() string {
	return s.english
}

// Key returns the catalogue key of the message of the failure.
func (s *Sentinel) Key() Key {
	return s.key
}

// SentinelsIn returns every Sentinel of the error tree of err, in the order the tree reads.
func SentinelsIn(err error) []*Sentinel {
	if err == nil {
		return nil
	}
	var found []*Sentinel
	if sentinel, isSentinel := err.(*Sentinel); isSentinel {
		found = append(found, sentinel)
	}
	switch wrapped := err.(type) {
	case interface{ Unwrap() []error }:
		for _, branch := range wrapped.Unwrap() {
			found = append(found, SentinelsIn(branch)...)
		}
	case interface{ Unwrap() error }:
		found = append(found, SentinelsIn(wrapped.Unwrap())...)
	}
	return found
}
