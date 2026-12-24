package usage

import contracts "github.com/Herrscherd/herrscher-contracts"

// Attachment is what a session says of the project it works on, if any, and of the account it was started on: empty for the default account of the vendor.
type Attachment struct {
	Vendor    string
	Account   string
	ProjectID string
	Project   string
	Archived  bool
}

// CountProjects counts the distinct projects each account works on, archived sessions left out. defaults names the default account of the vendors that have one.
func CountProjects(attachments []Attachment, defaults map[string]string) map[AccountKey]int {
	projects := make(map[AccountKey]map[string]struct{})
	for _, attached := range attachments {
		project := attached.projectIdentity()
		if attached.Archived || project == "" {
			continue
		}
		key := attached.account(defaults)
		if projects[key] == nil {
			projects[key] = make(map[string]struct{})
		}
		projects[key][project] = struct{}{}
	}
	counts := make(map[AccountKey]int, len(projects))
	for key, distinct := range projects {
		counts[key] = len(distinct)
	}
	return counts
}

func (a Attachment) projectIdentity() string {
	if a.Project == "" || a.ProjectID == "" {
		return a.Project
	}
	return a.ProjectID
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
