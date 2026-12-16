package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func projectCountsByAccount(sessions []state.Session, profiles []accounts.Profile) map[usage.AccountKey]int {
	defaults := make(map[string]string)
	for _, profile := range profiles {
		if profile.Default {
			defaults[profile.Vendor] = profile.Name
		}
	}
	projectsByAccount := make(map[usage.AccountKey]map[string]struct{})
	for index := range sessions {
		sess := &sessions[index]
		if sess.Archived || sess.MemoryProject == "" {
			continue
		}
		key := sessionUsageAccount(sess.Vendor, sess.Account, defaults)
		if projectsByAccount[key] == nil {
			projectsByAccount[key] = make(map[string]struct{})
		}
		projectsByAccount[key][projectIdentity(sess)] = struct{}{}
	}
	counts := make(map[usage.AccountKey]int, len(projectsByAccount))
	for key, projects := range projectsByAccount {
		counts[key] = len(projects)
	}
	return counts
}

func sessionUsageAccount(vendor, account string, defaults map[string]string) usage.AccountKey {
	switch account {
	case "":
		return usage.AccountKey{Vendor: vendor, Account: defaults[vendor]}
	case string(contracts.NativeProfile):
		return usage.AccountKey{Vendor: vendor}
	}
	return usage.AccountKey{Vendor: vendor, Account: account}
}

func projectIdentity(sess *state.Session) string {
	if sess.MemoryProjectID != "" {
		return sess.MemoryProjectID
	}
	return sess.MemoryProject
}
