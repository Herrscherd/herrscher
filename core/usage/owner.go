package usage

const (
	connectionLabelPrefix = "connection:"
	hostLabelPrefix       = "host:"
)

// Owner is who the turns of a session are counted for.
type Owner struct {
	Vendor       string
	Account      string
	Host         string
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

// NamePayer names the account after what pays for the turns when it is no account of this machine: the token of the connection, or a login of the host the session runs on.
func (o Owner) NamePayer(holdsToken func(connection string) bool) Owner {
	switch {
	case o.Account == "" && o.Connection != "" && holdsToken(o.Connection):
		o.Account = ConnectionAccount(o.Connection)
	case o.Host != "":
		o.Account = HostAccount(o.Host, o.Account)
	}
	return o
}

// ConnectionAccount is the account name of the turns paid by the token of a connection, which has no profile.
func ConnectionAccount(connection string) string {
	return connectionLabelPrefix + connection
}

// HostAccount is the account name of the turns paid by an account of a host, its default one when account is empty.
func HostAccount(host, account string) string {
	if account == "" {
		return hostLabelPrefix + host
	}
	return hostLabelPrefix + host + ":" + account
}
