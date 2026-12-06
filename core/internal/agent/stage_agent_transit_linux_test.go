//go:build linux

package agent

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const (
	stagingSentinel = ".observer-sentinel"
	stagingScratch  = ".herrscher/tmp"
	stagingMask     = syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO | syscall.IN_CLOSE_WRITE | syscall.IN_MODIFY | syscall.IN_ATTRIB
	observerTimeout = 10 * time.Second
	observerPollMs  = 10
)

type stagingObserver struct {
	root        string
	fd          int
	dirs        map[int32]string
	violations  []string
	started     bool
	sawSentinel bool
	stop        chan struct{}
	exited      chan struct{}
}

type inotifyEvent struct {
	wd   int32
	mask uint32
	name string
}

func TestStageAgentWritesNothingOutsideTheTemplateInWatchedDirectories(t *testing.T) {
	a := profiledAgent(t, "")
	dst := t.TempDir()
	observer := startStagingObserver(t, dst)

	if _, err := a.StageAgent(dst, t.TempDir(), "/bin/herrscher"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, stagingSentinel), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, violation := range observer.finish(t) {
		t.Error(violation)
	}
}

func startStagingObserver(t *testing.T, root string) *stagingObserver {
	t.Helper()
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		t.Fatal(err)
	}
	o := &stagingObserver{root: root, fd: fd, dirs: make(map[int32]string), stop: make(chan struct{}), exited: make(chan struct{})}
	t.Cleanup(func() {
		if o.started {
			close(o.stop)
			<-o.exited
		}
		if err := syscall.Close(fd); err != nil {
			t.Errorf("close inotify descriptor: %v", err)
		}
	})
	if err := filepath.WalkDir(root, o.watchExisting); err != nil {
		t.Fatal(err)
	}
	o.started = true
	go o.run()
	return o
}

func (o *stagingObserver) watchExisting(p string, d fs.DirEntry, walkErr error) error {
	if walkErr != nil {
		return walkErr
	}
	if !d.IsDir() {
		return nil
	}
	rel, err := filepath.Rel(o.root, p)
	if err != nil {
		return err
	}
	if rel == "." {
		rel = ""
	}
	return o.addWatch(p, filepath.ToSlash(rel))
}

func (o *stagingObserver) addWatch(abs, rel string) error {
	wd, err := syscall.InotifyAddWatch(o.fd, abs, stagingMask|syscall.IN_DONT_FOLLOW)
	if err != nil {
		return err
	}
	o.dirs[int32(wd)] = rel
	return nil
}

func (o *stagingObserver) run() {
	defer close(o.exited)
	buf := make([]byte, 64*1024)
	ready := []unix.PollFd{{Fd: int32(o.fd), Events: unix.POLLIN}}
	for {
		select {
		case <-o.stop:
			return
		default:
		}
		if !o.waitReadable(ready) {
			return
		}
		if ready[0].Revents&unix.POLLIN == 0 {
			continue
		}
		if o.drain(buf) {
			return
		}
	}
}

func (o *stagingObserver) waitReadable(ready []unix.PollFd) bool {
	_, err := unix.Poll(ready, observerPollMs)
	if err != nil && !errors.Is(err, syscall.EINTR) {
		o.violations = append(o.violations, fmt.Sprintf("poll the inotify descriptor: %v", err))
		return false
	}
	if err := descriptorFailure(ready[0].Revents); err != nil {
		o.violations = append(o.violations, err.Error())
		return false
	}
	return true
}

func (o *stagingObserver) drain(buf []byte) bool {
	n, err := syscall.Read(o.fd, buf)
	if errors.Is(err, syscall.EAGAIN) {
		return false
	}
	if err != nil {
		o.violations = append(o.violations, fmt.Sprintf("read the inotify descriptor: %v", err))
		return true
	}
	return o.consume(buf[:n])
}

func (o *stagingObserver) consume(buf []byte) bool {
	for offset := 0; offset+syscall.SizeofInotifyEvent <= len(buf); {
		var event inotifyEvent
		event, offset = parseInotifyEvent(buf, offset)
		if o.judge(event) {
			return true
		}
	}
	return false
}

func parseInotifyEvent(buf []byte, offset int) (inotifyEvent, int) {
	event := inotifyEvent{
		wd:   int32(binary.NativeEndian.Uint32(buf[offset:])),
		mask: binary.NativeEndian.Uint32(buf[offset+4:]),
	}
	nameLen := int(binary.NativeEndian.Uint32(buf[offset+12:]))
	nameStart := offset + syscall.SizeofInotifyEvent
	event.name = string(bytes.TrimRight(buf[nameStart:nameStart+nameLen], "\x00"))
	return event, nameStart + nameLen
}

func (o *stagingObserver) judge(event inotifyEvent) bool {
	if event.mask&syscall.IN_Q_OVERFLOW != 0 {
		o.violations = append(o.violations, "the kernel dropped inotify events, so the observation is incomplete")
		return false
	}
	dir, watched := o.dirs[event.wd]
	if !watched {
		o.violations = append(o.violations, fmt.Sprintf("an event for an unwatched directory (wd %d)", event.wd))
		return false
	}
	if dir == "" && event.name == stagingSentinel {
		o.sawSentinel = true
		return true
	}
	rel := path.Join(dir, event.name)
	o.watchNewDirectory(rel, event.mask)
	if !stagingEventAllowed(rel, event.mask) {
		o.violations = append(o.violations, fmt.Sprintf("StageAgent touched %q with event mask %#x, a path the template never writes that way", rel, event.mask))
	}
	return false
}

func (o *stagingObserver) watchNewDirectory(rel string, mask uint32) {
	if mask&syscall.IN_ISDIR == 0 || mask&(syscall.IN_CREATE|syscall.IN_MOVED_TO) == 0 {
		return
	}
	abs := filepath.Join(o.root, rel)
	info, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		o.violations = append(o.violations, fmt.Sprintf("inspect the new directory %s: %v", rel, err))
		return
	}
	if !info.IsDir() {
		return
	}
	err = o.addWatch(abs, rel)
	if errors.Is(err, syscall.ENOENT) {
		return
	}
	if err != nil {
		o.violations = append(o.violations, fmt.Sprintf("watch the new directory %s: %v", rel, err))
		return
	}
	o.judgeExisting(rel)
}

func (o *stagingObserver) listInsideRoot(rel string) ([]fs.DirEntry, error) {
	root, err := os.OpenRoot(o.root)
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(root.FS(), rel)
	return entries, errors.Join(err, root.Close())
}

func (o *stagingObserver) judgeExisting(rel string) {
	entries, err := o.listInsideRoot(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		o.violations = append(o.violations, fmt.Sprintf("list the new directory %s: %v", rel, err))
		return
	}
	for _, entry := range entries {
		child := path.Join(rel, entry.Name())
		mask := existingEntryMask(entry)
		o.watchNewDirectory(child, mask)
		if !stagingEventAllowed(child, mask) {
			o.violations = append(o.violations, fmt.Sprintf("StageAgent left %q in a directory it created, a path the template never writes that way", child))
		}
	}
}

func existingEntryMask(entry fs.DirEntry) uint32 {
	switch {
	case entry.IsDir():
		return syscall.IN_CREATE | syscall.IN_ISDIR
	case entry.Type().IsRegular():
		return syscall.IN_MOVED_TO
	default:
		return syscall.IN_CREATE
	}
}

func descriptorFailure(revents int16) error {
	if revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) == 0 {
		return nil
	}
	return fmt.Errorf("the inotify descriptor reported revents %#x", revents)
}

func (o *stagingObserver) finish(t *testing.T) []string {
	t.Helper()
	select {
	case <-o.exited:
	case <-time.After(observerTimeout):
		t.Fatal("the staging observer did not reach the sentinel")
	}
	if !o.sawSentinel {
		return append(o.violations, "the staging observer ended before the sentinel")
	}
	return o.violations
}

func stagingEventAllowed(rel string, mask uint32) bool {
	if rel == stagingScratch || strings.HasPrefix(rel, stagingScratch+"/") {
		return true
	}
	if mask&syscall.IN_ISDIR != 0 {
		return mask&syscall.IN_CREATE != 0 && slices.Contains(stagedTemplateDirs(), rel)
	}
	return mask&syscall.IN_MOVED_TO != 0 && slices.Contains(stagedTemplateFiles(), rel)
}

func newUnitObserver(t *testing.T, root string) *stagingObserver {
	t.Helper()
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Close(fd); err != nil {
			t.Errorf("close inotify descriptor: %v", err)
		}
	})
	return &stagingObserver{root: root, fd: fd, dirs: make(map[int32]string)}
}

func TestWatchNewDirectoryJudgesWhatAlreadyStandsInIt(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "made", "deeper"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "made", "deeper", "leak"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	o := newUnitObserver(t, root)
	o.watchNewDirectory("made", syscall.IN_CREATE|syscall.IN_ISDIR)
	if !slices.ContainsFunc(o.violations, func(v string) bool { return strings.Contains(v, "made/deeper/leak") }) {
		t.Fatalf("a file written before its directory was watched was not judged: %v", o.violations)
	}
	if len(o.dirs) != 2 {
		t.Fatalf("the nested directory was not watched: %v", o.dirs)
	}
}

func TestWatchNewDirectoryIgnoresADirectoryRemovedBeforeItsWatch(t *testing.T) {
	o := newUnitObserver(t, t.TempDir())
	o.watchNewDirectory("vanished", syscall.IN_CREATE|syscall.IN_ISDIR)
	if len(o.violations) != 0 {
		t.Fatalf("a directory removed before its watch was reported: %v", o.violations)
	}
	if len(o.dirs) != 0 {
		t.Fatalf("a removed directory was watched: %v", o.dirs)
	}
}

func linkedOutside(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "home")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{root, outside} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "secret"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return root, outside
}

func TestAddWatchNeverFollowsASymlink(t *testing.T) {
	root, outside := linkedOutside(t)
	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	o := newUnitObserver(t, root)
	if err := o.addWatch(link, "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "written"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4096)
	n, err := syscall.Read(o.fd, buf)
	if err == nil {
		t.Fatalf("the watch followed the link into the outside directory: %d bytes of events", n)
	}
	if !errors.Is(err, syscall.EAGAIN) {
		t.Fatal(err)
	}
}

func TestWatchNewDirectoryIgnoresALinkStandingWhereADirectoryWasCreated(t *testing.T) {
	root, outside := linkedOutside(t)
	if err := os.Symlink(outside, filepath.Join(root, "made")); err != nil {
		t.Fatal(err)
	}
	o := newUnitObserver(t, root)
	o.watchNewDirectory("made", syscall.IN_CREATE|syscall.IN_ISDIR)
	if len(o.dirs) != 0 {
		t.Fatalf("a link was watched: %v", o.dirs)
	}
	if len(o.violations) != 0 {
		t.Fatalf("a link was judged inside the watched tree: %v", o.violations)
	}
}

func TestWatchNewDirectoryDoesNotTraverseALinkInsideANewDirectory(t *testing.T) {
	root, outside := linkedOutside(t)
	if err := os.Mkdir(filepath.Join(root, "made"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "made", "link")); err != nil {
		t.Fatal(err)
	}
	o := newUnitObserver(t, root)
	o.watchNewDirectory("made", syscall.IN_CREATE|syscall.IN_ISDIR)
	if !slices.ContainsFunc(o.violations, func(v string) bool { return strings.Contains(v, "made/link") }) {
		t.Fatalf("a link inside a new directory was not judged: %v", o.violations)
	}
	if slices.ContainsFunc(o.violations, func(v string) bool { return strings.Contains(v, "secret") }) {
		t.Fatalf("the observer read the directory behind a link: %v", o.violations)
	}
	if len(o.dirs) != 1 {
		t.Fatalf("the observer watched something other than the new directory: %v", o.dirs)
	}
}

func TestJudgeExistingRefusesALinkThatLeavesTheRootAfterItsWatch(t *testing.T) {
	root, outside := linkedOutside(t)
	if err := os.Symlink(outside, filepath.Join(root, "made")); err != nil {
		t.Fatal(err)
	}
	o := newUnitObserver(t, root)
	o.judgeExisting("made")
	if slices.ContainsFunc(o.violations, func(v string) bool { return strings.Contains(v, "secret") }) {
		t.Fatalf("the listing followed a link out of the staging root: %v", o.violations)
	}
	if len(o.violations) != 1 || !strings.Contains(o.violations[0], "list the new directory made") {
		t.Fatalf("the link leaving the root was not refused as one violation: %v", o.violations)
	}
}

func TestWaitReadableReportsAClosedDescriptorAsAViolation(t *testing.T) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Close(fd); err != nil {
		t.Fatal(err)
	}
	ready := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	o := &stagingObserver{fd: fd}
	if o.waitReadable(ready) {
		t.Fatalf("a closed descriptor was reported readable, revents %#x", ready[0].Revents)
	}
	if ready[0].Revents&unix.POLLNVAL == 0 {
		t.Fatalf("the closed descriptor did not report POLLNVAL, revents %#x", ready[0].Revents)
	}
	if len(o.violations) != 1 || !strings.Contains(o.violations[0], "reported revents") {
		t.Fatalf("the failure was not reported as a violation: %v", o.violations)
	}
}

func TestDescriptorFailureReportsErrorAndHangupRevents(t *testing.T) {
	for _, revents := range []int16{0, unix.POLLIN} {
		if err := descriptorFailure(revents); err != nil {
			t.Fatalf("revents %#x is not a failure: %v", revents, err)
		}
	}
	for _, revents := range []int16{unix.POLLERR, unix.POLLHUP, unix.POLLNVAL, unix.POLLIN | unix.POLLHUP} {
		if err := descriptorFailure(revents); err == nil {
			t.Fatalf("revents %#x was not reported", revents)
		}
	}
}
