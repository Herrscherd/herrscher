package usage

const connectionLabelPrefix = "connection:"

// Owner is who the turns of a session are counted for.
type Owner struct {
	Vendor       string
	Account      string
	Person       string
	Connection   string
	Project      string
	Subscription bool
}

// Own puts the owner on every record.
func (o Owner) Own(records []Record) {
	for index := range records {
		record := &records[index]
		record.Vendor = o.Vendor
		record.Account = o.Account
		record.Person = o.Person
		record.Connection = o.Connection
		record.Project = o.Project
		record.Subscription = o.Subscription
	}
}

// ConnectionAccount is the account name of the turns paid by the token of a connection, which has no profile.
func ConnectionAccount(connection string) string {
	return connectionLabelPrefix + connection
}
