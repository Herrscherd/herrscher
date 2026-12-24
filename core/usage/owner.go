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

// PaidByToken names the account after the connection when the session runs on no account and the token of its connection pays for it.
func (o Owner) PaidByToken(holdsToken func(connection string) bool) Owner {
	if o.Account == "" && o.Connection != "" && holdsToken(o.Connection) {
		o.Account = ConnectionAccount(o.Connection)
	}
	return o
}

// ConnectionAccount is the account name of the turns paid by the token of a connection, which has no profile.
func ConnectionAccount(connection string) string {
	return connectionLabelPrefix + connection
}
