package authz

// Approver is a person who may answer requests, with the holder its identities give it.
type Approver struct {
	Person string
	Name   string
	Holder Holder
}
