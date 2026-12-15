package fixture

const local messageKey = msgOK

func bad() string {
	use("fixture.typo")
	use(messageKey("fixture.typo2"))
	return use(local)
}
