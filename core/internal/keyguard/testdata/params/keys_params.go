package params

type messageKey string

const (
	msgPlain messageKey = "params.plain"
	msgNamed messageKey = "params.named"
)

const paramName = "Name"

func declared() map[messageKey][]string {
	return map[messageKey][]string{
		msgPlain: nil,
		msgNamed: {paramName},
	}
}
