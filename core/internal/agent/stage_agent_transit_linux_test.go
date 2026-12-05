//go:build linux

package agent

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	stagingSentinel = ".observer-sentinel"
	stagingScratch  = ".herrscher/tmp"
	stagingMask     = syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO | syscall.IN_CLOSE_WRITE | syscall.IN_MODIFY | syscall.IN_ATTRIB
	observerTimeout = 10 * time.Second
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

func TestStageAgentNeverTouchesAPathOutsideTheTemplateEvenTransiently(t *testing.T) {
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
	wd, err := syscall.InotifyAddWatch(o.fd, abs, stagingMask)
	if err != nil {
		return err
	}
	o.dirs[int32(wd)] = rel
	return nil
}

func (o *stagingObserver) run() {
	defer close(o.exited)
	buf := make([]byte, 64*1024)
	for {
		select {
		case <-o.stop:
			return
		default:
		}
		n, err := syscall.Read(o.fd, buf)
		if err == syscall.EAGAIN {
			runtime.Gosched()
			continue
		}
		if err != nil {
			o.violations = append(o.violations, fmt.Sprintf("read the inotify descriptor: %v", err))
			return
		}
		if o.consume(buf[:n]) {
			return
		}
	}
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
	if err := o.addWatch(filepath.Join(o.root, rel), rel); err != nil {
		o.violations = append(o.violations, fmt.Sprintf("watch the new directory %s: %v", rel, err))
	}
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
