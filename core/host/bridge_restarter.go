package host

import "context"

type bridgeRestarter interface {
	RestartBridge(name string) error
}

type bridgeRestarterKey struct{}

func withRestarter(ctx context.Context, restarter bridgeRestarter) context.Context {
	return context.WithValue(ctx, bridgeRestarterKey{}, restarter)
}

func restarterFrom(ctx context.Context) (bridgeRestarter, bool) {
	restarter, ok := ctx.Value(bridgeRestarterKey{}).(bridgeRestarter)
	return restarter, ok && restarter != nil
}
