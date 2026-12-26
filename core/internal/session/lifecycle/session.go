// Package lifecycle creates, stops, resumes, renames and closes the sessions, and changes what a running one works with.
package lifecycle

import (
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

// Session is a session as the store records it. Host is empty for this machine. Folder is empty when it works in the repository itself.
type Session struct {
	Name            string
	Runtime         launch.Runtime
	Host            string
	Project         string
	Repository      string
	Folder          string
	Directory       string
	Base            string
	Scratch         bool
	Channel         string
	ChannelType     string
	OwnsChannel     bool
	Salons          map[string]string
	OpenedAt        map[string]string
	Account         string
	Connection      string
	Language        string
	Approvals       string
	Owner           Owner
	Options         Options
	ResumeToken     string
	Archived        bool
	PausedReason    pause.Reason
	SoulFingerprint string
}

// Owner is who a session was created by: a member of the instance, or a guest of one project.
type Owner struct {
	Person string
	Guest  bool
}

// Options are the choices of a session that its creation alone sets.
type Options struct {
	Parent           string
	MemoryProject    string
	MemoryAgent      string
	ProjectPinned    bool
	Extractor        string
	Journal          string
	ConsolidateEvery int
	Gateways         []string
	Caps             Caps
}

// Caps bound what a session spends, and what its whole tree spends. Zero is no bound.
type Caps struct {
	Cost         float64
	Tokens       uint64
	CohortCost   float64
	CohortTokens uint64
}

func (s Session) conversation() home.Conversation {
	return home.Conversation{Channel: s.Channel, Owned: s.OwnsChannel, Gateways: s.Options.Gateways, Salons: s.Salons}
}

func (s Session) held() workplace.Held {
	return workplace.Held{Session: s.Name, Host: s.Host, Repository: s.Repository, Folder: s.Folder, Scratch: s.Scratch}
}
