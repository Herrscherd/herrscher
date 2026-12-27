package access

// Identity is what the instance knows of a caller: the person it acts for, its role and its organisations.
type Identity struct {
	Person        string
	Name          string
	Role          string
	Organisations []string
}
