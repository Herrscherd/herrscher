package fixture

func use(key messageKey) string { return string(key) }

func good() string { return use(msgOK) }

func refused(key messageKey) bool { return key != "" }
