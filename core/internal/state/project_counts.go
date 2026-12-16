package state

import contracts "github.com/Herrscherd/herrscher-contracts"

type accountUse struct {
	vendor  string
	account string
}

// ProjectCountsByAccount counts the distinct projects filed under each vendor account in use.
func (s *State) ProjectCountsByAccount() []contracts.AccountProjects {
	s.mu.Lock()
	defer s.mu.Unlock()
	projectsByUse := make(map[accountUse]map[string]struct{})
	for _, sess := range s.Sessions {
		if sess.MemoryProject == "" {
			continue
		}
		use := accountUse{vendor: sess.Vendor, account: sess.Account}
		if projectsByUse[use] == nil {
			projectsByUse[use] = make(map[string]struct{})
		}
		projectsByUse[use][sess.MemoryProject] = struct{}{}
	}
	counts := make([]contracts.AccountProjects, 0, len(projectsByUse))
	for use, projects := range projectsByUse {
		counts = append(counts, contracts.AccountProjects{Vendor: use.vendor, Account: use.account, ProjectCount: len(projects)})
	}
	return counts
}
