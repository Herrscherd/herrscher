package config

import (
	"errors"
	"fmt"
	"net"
	"strconv"
)

var (
	errDeviceListenAddress = errors.New("the address must be host:port, with a port from 1 to 65535")
	errDeviceTailscalePort = errors.New("the port must be from 1 to 65535, or 0 to leave the tailnet route off")
)

const (
	maxTCPPort             = 65535
	deviceTailscalePortKey = "deviceTailscale.port"
)

// ValidateDeviceListen refuses an address that is not host:port with a usable port. The empty address is valid and
// means that the daemon listens for no device.
func ValidateDeviceListen(address string) error {
	if address == "" {
		return nil
	}
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%q: %w: %w", address, errDeviceListenAddress, err)
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > maxTCPPort {
		return fmt.Errorf("%q: %w", address, errDeviceListenAddress)
	}
	return nil
}

func repairDeviceListen(cfg *Config) []IgnoredValue {
	err := ValidateDeviceListen(cfg.DeviceListen)
	if err == nil {
		return nil
	}
	ignored := ignore(deviceListenKey, cfg.DeviceListen, err, FallbackOff)
	cfg.DeviceListen = ""
	return []IgnoredValue{ignored}
}

func repairDeviceTailscale(cfg *Config) []IgnoredValue {
	err := cfg.DeviceTailscale.Validate()
	if err == nil {
		return nil
	}
	ignored := ignore(deviceTailscalePortKey, cfg.DeviceTailscale.Port, err, FallbackOff)
	cfg.DeviceTailscale.Port = 0
	return []IgnoredValue{ignored}
}

// DeviceTailscale is the tailnet route of the device listener. A port of 0 leaves the route off.
type DeviceTailscale struct {
	Port int `json:"port,omitempty"`
}

// Validate refuses a port that is neither 0 nor a usable TCP port.
func (d DeviceTailscale) Validate() error {
	if d.Port < 0 || d.Port > maxTCPPort {
		return errDeviceTailscalePort
	}
	return nil
}

// DeviceAnnounceEnabled reports whether the daemon may announce itself on the local
// network while a pairing window is open. The announcement is on unless deviceAnnounce
// is set to false, and it is never sent outside a window.
func (c Config) DeviceAnnounceEnabled() bool {
	return c.DeviceAnnounce == nil || *c.DeviceAnnounce
}
