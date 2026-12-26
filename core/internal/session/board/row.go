package board

// Row is one session of the board. Cost is nil and Incomplete set when its transcript could not be read in time.
type Row struct {
	Name       string
	Title      string
	Vendor     string
	Host       string
	Branch     string
	Account    string
	Gateways   []string
	State      State
	Cost       *float64
	LastTs     string
	LastDoneTs string
	LastText   string
	Incomplete bool
}
