package fixture

const local messageKey = msgOK

const typedText string = "fixture.typo3"

func bad() string {
	use("fixture.typo")
	use(messageKey("fixture.typo2"))
	use(messageKey(typedText))
	_ = plainText("fixture.ok")
	return use(local)
}

func plainText(text string) string { return text }

func forge(raw string) messageKey { return messageKey(raw) }
