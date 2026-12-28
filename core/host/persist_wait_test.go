package host

import "github.com/Herrscherd/herrscher/core/clitext"

func persistOverrunText(h *hub) string {
	return clitext.NewMessages().For(h.languages.operator()).Text(clitext.WarnPersistOverrun, map[string]any{clitext.ParamGrace: persistWriteGrace.String()})
}
