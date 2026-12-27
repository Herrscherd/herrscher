package oneshot

import (
	"github.com/Herrscherd/herrscher/core/clitext"
)

type warning struct {
	cause  error
	key    clitext.Key
	params clitext.Params
}

type warnings struct {
	told []warning
}

func (w *warnings) warn(cause error, key clitext.Key, params clitext.Params) {
	w.told = append(w.told, warning{cause: cause, key: key, params: params})
}

func unheard(error, clitext.Key, clitext.Params) {}
