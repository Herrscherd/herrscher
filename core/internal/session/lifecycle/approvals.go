package lifecycle

// GapKind says why the approvals a session asks for are not held.
type GapKind int

const (
	// Unenforced is a backend that holds no approvals.
	Unenforced GapKind = iota + 1
	// HookFailed is an approvals hook that could not be written.
	HookFailed
	// NoFolder is a session that works in the repository itself, where no hook is written.
	NoFolder
	// RemoteWithoutAgent is a session on another machine that runs no agent.
	RemoteWithoutAgent
)

// ApprovalGap is why a session that asks for approvals runs without them.
type ApprovalGap struct {
	Kind   GapKind
	Vendor string
	Why    error
}

func (d *Desk) gapOf(session Session, hookErr error) *ApprovalGap {
	vendor := session.Runtime.Vendor
	if session.Approvals == "" {
		return nil
	}
	if why := d.Approvals.Ungated(vendor); why != nil {
		return &ApprovalGap{Kind: Unenforced, Vendor: vendor, Why: why}
	}
	if hookErr != nil {
		return &ApprovalGap{Kind: HookFailed, Why: hookErr}
	}
	return unhooked(session)
}

func unhooked(session Session) *ApprovalGap {
	switch {
	case session.Folder == "":
		return &ApprovalGap{Kind: NoFolder}
	case session.Host != "" && session.Runtime.Agent == "":
		return &ApprovalGap{Kind: RemoteWithoutAgent}
	}
	return nil
}
