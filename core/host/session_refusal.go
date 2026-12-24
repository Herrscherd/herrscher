package host

import "github.com/Herrscherd/herrscher/core/clitext"

type sessionRefusalError struct {
	key clitext.Key
}

func (f sessionRefusalError) Error() string { return string(f.key) }
