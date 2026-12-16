package host

func persistOverrunText(h *hub) string {
	return newHostMessages().text(h.textLanguage()(), msgWarnPersistOverrun, map[string]any{graceParam: persistWriteGrace.String()})
}
