package contextwindow

// ToolOutput is what one tool returned over a turn: how many of its calls reported a size, how many did not, and the estimated tokens of those that did.
type ToolOutput struct {
	Tool       string `json:"tool"`
	Calls      int    `json:"calls"`
	Unmeasured int    `json:"unmeasured,omitempty"`
	Tokens     int    `json:"tokens"`
}
