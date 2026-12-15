package manager

func (h *Handler) defaultApprovalMode() string {
	if h.st == nil {
		return ""
	}
	return h.st.ExecutionDefaults().Mode
}

func (h *Handler) defaultSessionCost() float64 {
	if h.st == nil {
		return 0
	}
	return h.st.ExecutionDefaults().SessionCost
}
