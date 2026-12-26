package health

import "time"

// Measured are the facts a probe finds while it runs, beside those its check declares beforehand. A zero field was not measured.
type Measured struct {
	Forge        *Forge
	ForgeReset   time.Time
	SelfTools    *SelfTools
	Connector    *Connector
	RemoteMemory *RemoteMemory
	Backend      *Backend
}

// With returns the facts with what a probe measured in the place of what was declared.
func (f Facts) With(measured Measured) Facts {
	if measured.Forge != nil {
		f.Forge = measured.Forge
	}
	if !measured.ForgeReset.IsZero() {
		f.ForgeReset = measured.ForgeReset
	}
	if measured.SelfTools != nil {
		f.SelfTools = measured.SelfTools
	}
	if measured.Connector != nil {
		f.Connector = measured.Connector
	}
	if measured.RemoteMemory != nil {
		f.RemoteMemory = measured.RemoteMemory
	}
	if measured.Backend != nil {
		f.Backend = measured.Backend
	}
	return f
}
