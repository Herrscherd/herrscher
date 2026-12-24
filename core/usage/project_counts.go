package usage

// Attachment is one session that works on a project, and the account it was started on: empty for the default account of the vendor.
type Attachment struct {
	Vendor  string
	Account string
	Project string
}

// CountProjects counts the distinct projects each account works on. defaults names the default account of the vendors that have one.
func CountProjects(attachments []Attachment, defaults map[string]string) map[AccountKey]int {
	projects := make(map[AccountKey]map[string]struct{})
	for _, attached := range attachments {
		key := attached.account(defaults)
		if projects[key] == nil {
			projects[key] = make(map[string]struct{})
		}
		projects[key][attached.Project] = struct{}{}
	}
	counts := make(map[AccountKey]int, len(projects))
	for key, distinct := range projects {
		counts[key] = len(distinct)
	}
	return counts
}

func (a Attachment) account(defaults map[string]string) AccountKey {
	switch a.Account {
	case "":
		return AccountKey{Vendor: a.Vendor, Account: defaults[a.Vendor]}
	case nativeName:
		return AccountKey{Vendor: a.Vendor}
	}
	return AccountKey{Vendor: a.Vendor, Account: a.Account}
}
