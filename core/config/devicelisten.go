package config

import (
	"errors"
	"fmt"
	"net"
	"strconv"
)

var errDeviceListenAddress = errors.New("the address must be host:port, with a port from 1 to 65535")

const maxTCPPort = 65535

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
