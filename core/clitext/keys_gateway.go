package clitext

// Keys of the gateway model proxy.
const (
	GatewayBaseURL  = "cli.gateway.base_url"
	GatewayKeyProxy = "cli.gateway.key_proxy"
	GatewayModel    = "cli.gateway.model"
)

func gatewayKeys() map[Key][]string {
	return map[Key][]string{
		GatewayBaseURL:  nil,
		GatewayKeyProxy: nil,
		GatewayModel:    {ParamModel},
	}
}
