// Package devicelink carries the connections between the daemon and its paired devices: the listeners, the wire they
// speak, the announcement on the local network and the device side.
package devicelink

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

// ChannelCommand, ChannelEvents and ChannelRenew name what a paired device may open on the daemon's listener.
const (
	ChannelCommand = "command"
	ChannelEvents  = "events"
	ChannelRenew   = "renew"

	statusOpen    = "open"
	statusPending = "pending"
	statusIssued  = "issued"

	reasonMalformed  = "malformed"
	reasonForbidden  = "forbidden"
	reasonChannel    = "channel"
	reasonRefused    = "refused"
	reasonBadRequest = "bad_request"
	reasonBusy       = "busy"

	reasonOutsideTailnet  = "outside_tailnet"
	reasonTailnetMismatch = "tailnet_mismatch"

	helloBytes  = 8192
	wireTimeout = 10 * time.Second
)

type deviceHello struct {
	Channel string `json:"channel,omitempty"`
	Code    string `json:"code,omitempty"`
	CSR     []byte `json:"csr,omitempty"`
}

type deviceReply struct {
	Status      string  `json:"status,omitempty"`
	Reason      string  `json:"reason,omitempty"`
	Certificate []byte  `json:"certificate,omitempty"`
	Authority   []byte  `json:"authority,omitempty"`
	Routes      []Route `json:"routes,omitempty"`
}

type reasonRule struct {
	err    error
	reason string
}

func deviceReasons() []reasonRule {
	return []reasonRule{
		{devices.ErrMalformedCode, reasonMalformed},
		{devices.ErrMalformedRequest, reasonMalformed},
		{devices.ErrWrongCode, "wrong_code"},
		{devices.ErrTooManyAttempts, "too_many_attempts"},
		{devices.ErrNoPairingWindow, "no_window"},
		{devices.ErrPairingExpired, "pairing_expired"},
		{devices.ErrPairingAlreadyRedeemed, "already_redeemed"},
		{devices.ErrBadRequest, reasonBadRequest},
		{devices.ErrRequestTooLarge, reasonBadRequest},
		{devices.ErrUnsupportedKey, "unsupported_key"},
		{devices.ErrUnsupportedSignature, "unsupported_signature"},
		{devices.ErrUntrustedCertificate, "untrusted"},
		{devices.ErrCertificateExpired, "certificate_expired"},
		{devices.ErrCertificateMismatch, "certificate_mismatch"},
		{devices.ErrUnknownDevice, "unknown_device"},
		{devices.ErrDeviceRevoked, "revoked"},
		{devices.ErrDeviceExpired, "device_expired"},
		{devices.ErrForbiddenVerb, reasonForbidden},
		{devices.ErrNoSuchChannel, reasonChannel},
		{devices.ErrPairingThrottled, reasonBusy},
		{devices.ErrOutsideTailnet, reasonOutsideTailnet},
		{devices.ErrTailnetNodeMismatch, reasonTailnetMismatch},
	}
}

func refusalReason(err error) string {
	for _, rule := range deviceReasons() {
		if errors.Is(err, rule.err) {
			return rule.reason
		}
	}
	return reasonRefused
}

func reasonError(reason string) error {
	for _, rule := range deviceReasons() {
		if rule.reason == reason {
			return rule.err
		}
	}
	return devices.ErrDaemonRefused
}

type bufferedConn struct {
	net.Conn

	reader *bufio.Reader
}

func (c bufferedConn) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}

func readHello(reader *bufio.Reader) (deviceHello, error) {
	var hello deviceHello
	line, err := reader.ReadSlice('\n')
	if err != nil {
		return hello, err
	}
	if err := json.Unmarshal(line, &hello); err != nil {
		return hello, errors.Join(devices.ErrMalformedRequest, err)
	}
	return hello, nil
}

func writeReply(conn net.Conn, reply deviceReply) {
	payload, err := json.Marshal(reply)
	obs.LogCleanup(err)
	obs.LogCleanup(conn.SetWriteDeadline(time.Now().Add(wireTimeout)))
	obs.LogWriteFailure(conn.Write(append(payload, '\n')))
}

func readReply(reader *bufio.Reader) (deviceReply, error) {
	var reply deviceReply
	line, err := reader.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return reply, err
	}
	if err := json.Unmarshal(line, &reply); err != nil {
		return reply, errors.Join(devices.ErrReplyMalformed, err)
	}
	return reply, nil
}

func sendHello(conn net.Conn, hello deviceHello) (*bufio.Reader, deviceReply, error) {
	payload, err := json.Marshal(hello)
	if err != nil {
		return nil, deviceReply{}, err
	}
	if _, err = conn.Write(append(payload, '\n')); err != nil {
		return nil, deviceReply{}, err
	}
	reader := bufio.NewReaderSize(conn, helloBytes)
	reply, err := readReply(reader)
	return reader, reply, err
}
