package usage

// AuthMode tells whether an account is reached through a subscription login or through an API key.
type AuthMode int

// The ways an account is connected.
const (
	AuthSubscription AuthMode = iota + 1
	AuthKey
)

func authModeNames() map[AuthMode]string {
	return map[AuthMode]string{
		AuthSubscription: "subscription",
		AuthKey:          "key",
	}
}

// String is the name of the mode.
func (m AuthMode) String() string {
	return authModeNames()[m]
}

// MarshalText writes the name of the mode.
func (m AuthMode) MarshalText() ([]byte, error) {
	return marshalText("auth mode", m, authModeNames())
}

// UnmarshalText reads the name of the mode.
func (m *AuthMode) UnmarshalText(text []byte) error {
	return unmarshalText("auth mode", text, authModeNames(), m)
}
