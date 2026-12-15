package fixture

func fromText(raw string) messageKey {
	_ = messageKey("fixture.typo4")
	return messageKey(raw)
}
