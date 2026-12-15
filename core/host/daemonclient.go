package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/filelock"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/scope"
)

// DaemonEvent is one line off the events socket: a turn event tagged with the
// session it belongs to, since one socket carries every session's stream.
type DaemonEvent struct {
	contracts.Event

	Session string `json:"session"`
	Seq     uint64 `json:"seq,omitempty"`
	Err     error  `json:"-"`
}

type daemonEnvelope struct {
	Protocol int    `json:"protocol"`
	Session  string `json:"session"`
	Seq      uint64 `json:"seq,omitempty"`
}

func decodeDaemonEvent(line []byte) (DaemonEvent, error) {
	var envelope daemonEnvelope
	if err := json.Unmarshal(line, &envelope); err != nil {
		return DaemonEvent{}, err
	}
	if envelope.Protocol != protocol.Version {
		return DaemonEvent{}, errEventProtocolMismatch
	}
	event, err := contracts.DecodeEvent(line)
	if err != nil {
		return DaemonEvent{}, err
	}
	return DaemonEvent{Event: event, Session: envelope.Session, Seq: envelope.Seq}, nil
}

var launchProjectRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// LaunchProject names the workspace project dir belongs to, so a client can ask
// the daemon serving statePath to place a session in the repository it was
// launched from. It is empty when dir is not a repository directly under that
// daemon's workspace root, and the daemon then keeps its own default placement.
func LaunchProject(ctx context.Context, statePath, dir string) string {
	hostState, err := state.ReadState(statePath)
	if err != nil || hostState.Workspace == "" || dir == "" {
		return ""
	}
	top := scope.RepoRoot(ctx, dir)
	if top == "" || !isDirectlyUnder(top, hostState.Workspace) {
		return ""
	}
	name := filepath.Base(top)
	if !launchProjectRe.MatchString(name) {
		return ""
	}
	return name
}

func isDirectlyUnder(path, root string) bool {
	realRoot, rootErr := filepath.EvalSymlinks(filepath.Clean(root))
	realParent, parentErr := filepath.EvalSymlinks(filepath.Dir(path))
	return rootErr == nil && parentErr == nil && realParent == realRoot
}

// ServedInstanceID reports the instance id the daemon serving statePath froze
// into its state file, so a client finds the sockets it listens on. optID is
// only the fallback for a state file that holds no id yet, in which case no
// daemon has booted on it and nothing is listening either. A state that cannot
// be read, a format refusal included, is an error and names no daemon. An empty
// statePath names no state file, so optID is the answer.
func ServedInstanceID(statePath, optID string) (string, error) {
	if statePath == "" {
		return optID, nil
	}
	hostState, err := state.ReadState(statePath)
	if err != nil {
		return "", err
	}
	if hostState.InstanceID == "" {
		return optID, nil
	}
	return hostState.InstanceID, nil
}

// StoredInstanceID reports the instance id frozen into the state at statePath,
// empty for a state that holds none, and an error when the state cannot be read.
func StoredInstanceID(statePath string) (string, error) {
	hostState, err := state.ReadState(statePath)
	if err != nil {
		return "", &stateUnreadableError{path: statePath, cause: err}
	}
	return hostState.InstanceID, nil
}

type stateUnreadableError struct {
	path  string
	cause error
}

func (e *stateUnreadableError) Error() string {
	return "state " + e.path + " unreadable: " + e.cause.Error()
}

func (e *stateUnreadableError) Unwrap() error { return e.cause }

// StateUnreadableText renders in lang why StoredInstanceID could not read the state.
func StateUnreadableText(cliMessages *clitext.Messages, lang i18n.Language, err error) string {
	if text, ok := storedInstanceText(cliMessages, lang, err); ok {
		return text
	}
	unreadable, ok := errors.AsType[*stateUnreadableError](err)
	if !ok {
		return err.Error()
	}
	detail := unreadable.cause
	if pathErr, isPath := errors.AsType[*fs.PathError](detail); isPath {
		detail = pathErr.Err
	}
	return renderText(cliMessages, lang, clitext.HealthStateUnreadable, clitext.Params{clitext.ParamPath: unreadable.path}) + cliMessages.CauseDetail(i18n.Resolve(lang), detail)
}

// DaemonDispatch runs one operator command inside the running daemon and returns
// its output. It reports an error when no daemon is listening, unlike the
// operator CLI's own path, which falls back to running the command locally: a
// client that meant to speak to the daemon must hear that it could not, rather
// than silently acting on a second copy of the state.
func DaemonDispatch(ctx context.Context, messages *Messages, layout RuntimeLayout, instanceID string, argv []string) (string, error) {
	socket := servedSocket(layout, instanceID, CommandSocketPathIn)
	out, handled, err := dispatchLiveCommand(ctx, messages.owner, layout, socket, argv)
	if !handled {
		return "", &daemonNotRunningError{Socket: socket}
	}
	return out, err
}

// IsDaemonNotRunning reports whether DaemonDispatch failed because no daemon listens.
func IsDaemonNotRunning(err error) bool {
	_, ok := errors.AsType[*daemonNotRunningError](err)
	return ok
}

func dispatchToOperatorDaemon(ctx context.Context, messages *hostMessages, layout RuntimeLayout, path string, argv []string) (string, bool, error) {
	return dispatchLiveCommand(ctx, messages, layout, path, argv)
}

// ForwardToDaemon hands a raw argv to the daemon serving statePath and returns
// what it answered, without interpreting either end. Plugin-contributed verbs
// are namespaced into the registry by live gateway instances, so they exist in
// the daemon and nowhere else: a short-lived process that meets one can only
// relay it.
//
// handled is dispatchLiveCommand's distinction, kept rather than folded into an
// error the way DaemonDispatch folds it: false means the dial missed, so the
// caller is free to answer as it did before there was a daemon to ask. A verb
// that lives only inside a daemon must not claim to exist when none is running.
// A state that cannot be read is reported as handled with its error, so the
// refusal reaches the operator instead of reading as an unknown verb.
func ForwardToDaemon(ctx context.Context, messages *Messages, layout RuntimeLayout, statePath, optID string, argv []string) (string, bool, error) {
	instanceID, err := ServedInstanceID(statePath, optID)
	if err != nil {
		return "", true, err
	}
	return dispatchToOperatorDaemon(ctx, messages.owner, layout, commandSocketTarget(layout, instanceID), argv)
}

// SubscribeDaemonEvents dials the daemon's events socket and streams what it
// publishes until ctx ends or the daemon goes away. The channel is closed on
// either, so a frontend can tell "the daemon stopped" from "I stopped".
//
// The daemon drops a subscriber's lines rather than block a turn on it, so a
// consumer that falls far enough behind loses telemetry and is sent a gap
// event with the value dropped. Read promptly.
func SubscribeDaemonEvents(ctx context.Context, messages *Messages, layout RuntimeLayout, instanceID string) (<-chan DaemonEvent, error) {
	return SubscribeSessionEvents(ctx, messages, layout, instanceID, EventCursor{})
}

// SubscribeSessionEvents is SubscribeDaemonEvents with a replay cursor: the daemon first replays the events of cursor.Session that the cursor missed, ending with a caught_up event, then streams the live events of every session, each stamped with its session.
func SubscribeSessionEvents(ctx context.Context, messages *Messages, layout RuntimeLayout, instanceID string, cursor EventCursor) (<-chan DaemonEvent, error) {
	line, err := json.Marshal(cursor)
	if err != nil {
		return nil, err
	}
	return subscribeAt(ctx, messages.owner, layout, servedSocket(layout, instanceID, EventsSocketPathIn), append(line, '\n'))
}

var errDaemonEventsUnreachable = localized.NewSentinel(clitext.HostFaultDaemonEventsUnreachable, "the daemon does not answer on its events socket")

var errDaemonInstanceUnrecorded = localized.NewSentinel(clitext.HostFaultDaemonInstanceUnrecorded, "the daemon serving this state has recorded no instance id yet, so its sockets cannot be named: it is still starting, try again in a moment")

func subscribeAt(ctx context.Context, messages *hostMessages, layout runtimedir.Layout, path string, cursor []byte) (<-chan DaemonEvent, error) {
	if path == "" {
		return nil, errDaemonInstanceUnrecorded
	}
	if err := ensureRuntimeDir(messages, layout, path); err != nil {
		return nil, err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, wrapHost(messages, errDaemonEventsUnreachable, "daemon.events_socket", map[string]any{pathParam: path})
	}
	if err := sendCursor(conn, cursor); err != nil {
		logCleanup(conn.Close())
		return nil, wrapHost(messages, errDaemonEventsUnreachable, "daemon.events_socket", map[string]any{pathParam: path})
	}
	out := make(chan DaemonEvent, daemonEventBuffer)
	stopClose := closeOnDone(ctx, conn)
	go func() {
		defer close(out)
		defer stopClose()
		defer closeRead(conn)
		scanner := bufio.NewScanner(conn)
		scanner.Buffer(make([]byte, 0, daemonLineBufferInitial), daemonLineBufferMax)
		for scanner.Scan() {
			event, err := decodeDaemonEvent(scanner.Bytes())
			if errors.Is(err, errEventProtocolMismatch) {
				refuseDaemonEvents(ctx, out, errEventProtocolMismatch)
				return
			}
			if err != nil {
				continue
			}
			select {
			case out <- event:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, nil
}

func refuseDaemonEvents(ctx context.Context, out chan<- DaemonEvent, refusal error) {
	select {
	case out <- DaemonEvent{Err: refusal}:
	case <-ctx.Done():
	}
}

func sendCursor(conn net.Conn, cursor []byte) error {
	if cursor == nil {
		return nil
	}
	if err := conn.SetWriteDeadline(time.Now().Add(publishWriteTimeout)); err != nil {
		return err
	}
	if _, err := conn.Write(cursor); err != nil {
		return err
	}
	return conn.SetWriteDeadline(time.Time{})
}

func parseAttachmentPaths(messages *hostMessages, raw string) ([]contracts.Attachment, error) {
	if raw == "" {
		return nil, nil
	}
	var paths []string
	if err := json.Unmarshal([]byte(raw), &paths); err != nil {
		return nil, wrapHost(messages, err, "daemon.attachments", nil)
	}
	out := make([]contracts.Attachment, 0, len(paths))
	for _, path := range paths {
		out = append(out, contracts.Attachment{
			Filename: filepath.Base(path),
			URL:      (&url.URL{Scheme: "file", Path: path}).String(),
		})
	}
	return out, nil
}

// ServingPID reports the pid of the daemon currently serving statePath, and
// false when nobody is. It answers the question the lock error raises, "which
// process has it, and is it still alive?" It does so without claiming the lock. The check
// takes the lock only long enough to find out it was free, then drops it.
func ServingPID(statePath string) (int, bool) {
	lockFile, err := os.OpenFile(StateLockPath(statePath), os.O_CREATE|os.O_RDWR, ownerOnlyFileMode)
	if err != nil {
		return 0, false
	}
	defer closeRead(lockFile)
	locked, err := filelock.TryLock(lockFile)
	if err != nil || locked {
		return 0, false
	}
	return readPID(lockFile), true
}
