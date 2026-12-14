package host

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const zeroDigest = "0000000000000000000000000000000000000000000000000000000000000000"

func fakeSSH(t *testing.T, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake ssh is a shell script")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = \"-V\" ]; then echo OpenSSH_10.6p2 >&2; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestConcurrentCreatesOnACappedHostTakeOnePlaceEach(t *testing.T) {
	p := placerWith(t, state.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv", Bin: "/bin/herrscher", MaxSessions: 1}, "")
	const racers = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	admitted := 0
	for range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := p.Ready(t.Context(), "build1")
			if err != nil {
				if !errors.Is(err, errHostFull) {
					t.Error(err)
				}
				return
			}
			mu.Lock()
			admitted++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if admitted != 1 {
		t.Fatalf("a cap of one must admit one of %d concurrent creates, admitted %d", racers, admitted)
	}
}

func waitForQueue(t *testing.T, p hostPlacer, name string, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		p.queue.mu.Lock()
		n := len(p.queue.waiting[name])
		p.queue.mu.Unlock()
		if n == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("queue of %s never reached %d waiters", name, want)
}

func TestWaitersAreAdmittedInArrivalOrder(t *testing.T) {
	p := placerWith(t, state.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv", Bin: "/bin/herrscher", MaxSessions: 1, WhenFull: state.FullWait}, "")
	p.waitLimit, p.pollInterval = 10*time.Second, time.Millisecond
	if err := p.st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "run-a", Host: "build1"}, nil); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		slot *state.HostSlot
		err  error
	}
	first, second := make(chan outcome, 1), make(chan outcome, 1)
	go func() {
		slot, err := p.Ready(t.Context(), "build1")
		first <- outcome{slot, err}
	}()
	waitForQueue(t, p, "build1", 1)
	go func() {
		slot, err := p.Ready(t.Context(), "build1")
		second <- outcome{slot, err}
	}()
	waitForQueue(t, p, "build1", 2)
	if err := p.st.RemoveSession("run-a"); err != nil {
		t.Fatal(err)
	}
	got := <-first
	if got.err != nil {
		t.Fatalf("the first waiter must get the freed place, got %v", got.err)
	}
	select {
	case late := <-second:
		t.Fatalf("the second waiter must not take the place the first one holds, got %v", late.err)
	case <-time.After(100 * time.Millisecond):
	}
	got.slot.Release()
	late := <-second
	if late.err != nil {
		t.Fatalf("the second waiter must get the place once the first releases it, got %v", late.err)
	}
	late.slot.Release()
}

func TestBinaryCheckAtAdmissionRetriesOnlyWhenSSHCannotReach(t *testing.T) {
	cases := []struct {
		name            string
		body            string
		wantUnreachable bool
		wantErr         error
	}{
		{"ssh cannot reach the host", "exit 255", true, nil},
		{"the digest tool fails on the host", "exit 1", false, runner.ErrDigestCommand},
		{"the digest answers nothing usable", "echo nothing-usable", false, runner.ErrDigestUnreadable},
		{"the digest differs from the record", "echo " + zeroDigest + "  /bin/herrscher", false, runner.ErrBinaryChanged},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fakeSSH(t, tc.body)
			p := placerWith(t, state.Host{Name: "build1", SSH: "me@build1", Bin: "/bin/herrscher", BinSHA256: strings.Repeat("f", 64)}, "")
			host, _ := p.st.FindHost("build1")
			err := p.verifyBinary(t.Context(), host, runner.SSH{Target: host.SSH})
			if err == nil {
				t.Fatal("a binary that cannot be confirmed must refuse the launch")
			}
			if got := errors.Is(err, errHostUnreachable); got != tc.wantUnreachable {
				t.Fatalf("unreachable = %v, want %v: %v", got, tc.wantUnreachable, err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("want %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestProvisioningKeepsAProjectListEditedWhileItRan(t *testing.T) {
	st := state.NewState(t.TempDir() + "/state.json")
	if err := st.AddHost(state.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv"}); err != nil {
		t.Fatal(err)
	}
	snapshot, _ := st.FindHost("build1")
	if _, err := setHost(clitext.NewMessages(), testLanguage(), st, contracts.Input{Args: map[string]string{paramName: "build1", paramAllowProject: "api"}}); err != nil {
		t.Fatal(err)
	}
	provisioned := snapshot
	provisioned.Bin, provisioned.Version, provisioned.BinSHA256 = "/home/me/.herrscher/bin/herrscher", "v1", zeroDigest
	if _, err := st.UpdateHost("build1", recordProvisioned(provisioned)); err != nil {
		t.Fatal(err)
	}
	got, _ := st.FindHost("build1")
	if len(got.Projects) != 1 || got.Projects[0] != "api" {
		t.Fatalf("an edit made during provisioning must survive it, projects %q", got.Projects)
	}
	if got.Bin == "" || got.BinSHA256 != zeroDigest {
		t.Fatalf("provisioning must record its own fields, got %+v", got)
	}
}

func TestHostCheckKeepsAProjectListEditedWhileItProbed(t *testing.T) {
	st := state.NewState(t.TempDir() + "/state.json")
	if err := st.AddHost(state.Host{Name: "build1", SSH: "me@build1", HostKey: "SHA256:a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := setHost(clitext.NewMessages(), testLanguage(), st, contracts.Input{Args: map[string]string{paramName: "build1", paramAllowProject: "api"}}); err != nil {
		t.Fatal(err)
	}
	load := 0.5
	probe := hostProbe{pinned: "SHA256:a", scanned: "SHA256:b", load: &load, measuredAt: time.Now()}
	if _, err := st.UpdateHost("build1", probe.apply); err != nil {
		t.Fatal(err)
	}
	got, _ := st.FindHost("build1")
	if len(got.Projects) != 1 || got.Projects[0] != "api" || got.KeyChanged != "SHA256:b" || got.Load == nil {
		t.Fatalf("the probe must record what it saw and keep the edit, got %+v", got)
	}
}

func TestHostCheckNeverUnblocksAPinnedHost(t *testing.T) {
	st := state.NewState(t.TempDir() + "/state.json")
	if err := st.AddHost(state.Host{Name: "build1", SSH: "me@build1", HostKey: "SHA256:a", KeyChanged: "SHA256:b"}); err != nil {
		t.Fatal(err)
	}
	observations := map[string]hostProbe{
		"the pinned key again": {pinned: "SHA256:a", scanned: "SHA256:a"},
		"no key learned":       {pinned: "SHA256:a"},
		"another new key":      {pinned: "SHA256:a", scanned: "SHA256:b"},
	}
	for name, probe := range observations {
		if _, err := st.UpdateHost("build1", probe.apply); err != nil {
			t.Fatal(err)
		}
		if got, _ := st.FindHost("build1"); got.KeyChanged != "SHA256:b" {
			t.Fatalf("%s must not clear the block, KeyChanged is %q", name, got.KeyChanged)
		}
	}
}

func TestAProjectListIsNeverEmptyOrUnnamed(t *testing.T) {
	cases := map[string]error{
		"":           errProjectsEmpty,
		" , ,":       errProjectsEmpty,
		"bad name":   errProjectName,
		"app/child":  errProjectName,
		"app,bad $x": errProjectName,
	}
	for raw, want := range cases {
		var host state.Host
		err := applySettings(&host, contracts.Input{Args: map[string]string{paramAllowProject: raw}})
		if !errors.Is(err, want) {
			t.Fatalf("--allow-project %q must be refused with %v, got %v", raw, want, err)
		}
		if host.AllProjects || len(host.Projects) != 0 {
			t.Fatalf("a refused project list must not open the host, got %+v", host)
		}
	}
}

func TestAllProjectsIsARecordedChoice(t *testing.T) {
	var chosen state.Host
	if err := applySettings(&chosen, contracts.Input{Args: map[string]string{paramAllowAll: "true"}}); err != nil {
		t.Fatal(err)
	}
	if !chosen.AllProjects || projectsUnset(chosen) {
		t.Fatalf("--allow-all-projects must be recorded as a choice, got %+v", chosen)
	}
	var legacy state.Host
	if !projectsUnset(legacy) {
		t.Fatal("a host with neither a list nor the flag was registered before the list existed")
	}
}

func TestHostAddNeedsAProjectChoice(t *testing.T) {
	if projectsDeclared(contracts.Input{Args: make(map[string]string)}) {
		t.Fatal("host add with no project choice must be refused")
	}
	if !projectsDeclared(contracts.Input{Args: map[string]string{paramAllowProject: "app"}}) {
		t.Fatal("--allow-project is a choice")
	}
	if !projectsDeclared(contracts.Input{Args: map[string]string{paramAllowAll: "true"}}) {
		t.Fatal("--allow-all-projects is a choice")
	}
}

func TestHostListNamesAHostWithNoProjectList(t *testing.T) {
	st := state.NewState(t.TempDir() + "/state.json")
	for _, host := range []state.Host{
		{Name: "old", SSH: "me@old", Workspace: "/srv"},
		{Name: "open", SSH: "me@open", Workspace: "/srv", AllProjects: true},
	} {
		if err := st.AddHost(host); err != nil {
			t.Fatal(err)
		}
	}
	out, err := listHosts(clitext.NewMessages(), testLanguage()(), st, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, "has no project list") != 1 || !strings.Contains(out, "old has no project list") {
		t.Fatalf("only the host that never had a list must be named, got:\n%s", out)
	}
}

func TestHostKeyMustBeASHA256Fingerprint(t *testing.T) {
	key := runner.HostKey{Fingerprint: "SHA256:abc"}
	if err := checkGivenKey("abc", key); !errors.Is(err, errHostKeyFormat) {
		t.Fatalf("a key without the SHA256: prefix must be refused with the format message, got %v", err)
	}
	if err := checkGivenKey("SHA256:xyz", key); !errors.Is(err, errHostKeyMismatch) {
		t.Fatalf("a different fingerprint must be a mismatch, got %v", err)
	}
	if err := checkGivenKey("SHA256:abc", key); err != nil {
		t.Fatalf("the shown fingerprint must be accepted, got %v", err)
	}
}

func TestSettingAVanishedHostNamesIt(t *testing.T) {
	st := state.NewState(t.TempDir() + "/state.json")
	if err := st.AddHost(state.Host{Name: "build1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RemoveHost("build1"); err != nil {
		t.Fatal(err)
	}
	_, err := setHost(clitext.NewMessages(), testLanguage(), st, contracts.Input{Args: map[string]string{paramName: "build1", paramMaxSessions: "2"}})
	if err == nil || !strings.Contains(fmt.Sprint(err), "build1") {
		t.Fatalf("setting a host that was removed meanwhile must name it, got %v", err)
	}
}
