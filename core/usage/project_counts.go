package usage

import (
	"maps"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Attachment is what a session says of the project it works on, if any, and of the account it was started on: empty for the default account of the vendor.
type Attachment struct {
	Vendor    string
	Account   string
	ProjectID string
	Project   string
	Archived  bool
}

// CountProjects lists, sorted and by name, the projects each account works on, archived sessions left out. A project is counted once however many sessions attach it, and under the name its sessions share first. defaults names the default account of the vendors that have one.
func CountProjects(attachments []Attachment, defaults map[string]string) map[AccountKey][]string {
	named := make(map[AccountKey]map[string]string)
	for _, attached := range attachments {
		if attached.Archived || attached.Project == "" {
			continue
		}
		key := attached.account(defaults)
		if named[key] == nil {
			named[key] = make(map[string]string)
		}
		identity := attached.identity()
		if current, seen := named[key][identity]; !seen || attached.Project < current {
			named[key][identity] = attached.Project
		}
	}
	listed := make(map[AccountKey][]string, len(named))
	for key, byIdentity := range named {
		distinct := make(map[string]struct{}, len(byIdentity))
		for _, name := range byIdentity {
			distinct[name] = struct{}{}
		}
		listed[key] = slices.Sorted(maps.Keys(distinct))
	}
	return listed
}

func (a Attachment) identity() string {
	if a.ProjectID != "" {
		return a.ProjectID
	}
	return a.Project
}

func (a Attachment) account(defaults map[string]string) AccountKey {
	switch a.Account {
	case "":
		return AccountKey{Vendor: a.Vendor, Account: defaults[a.Vendor]}
	case contracts.NativeProfile:
		return AccountKey{Vendor: a.Vendor}
	}
	return AccountKey{Vendor: a.Vendor, Account: a.Account}
}
