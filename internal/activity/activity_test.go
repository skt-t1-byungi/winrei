package activity

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

func TestPrivateReceipts(t *testing.T) {
	workspacetest.Home(t)
	r := Entry{RequestID: rand.Text(), DeviceID: "lab", WorkspaceID: "project", State: "unknown"}
	if err := Save(r); err != nil {
		t.Fatal(err)
	}
	r.State = "running"
	r.RunID = "run"
	if err := Save(r); err != nil {
		t.Fatal(err)
	}
	entries, e := Recent()
	if e != nil || len(entries) != 1 || entries[0].RunID != "run" {
		t.Fatal(entries, e)
	}
	dir, _ := directory()
	info, e := os.Stat(filepath.Join(dir, r.RequestID))
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("not private")
	}
	r.RequestID = "../other"
	if Save(r) == nil {
		t.Fatal("unsafe receipt")
	}
}

// A killed CLI cannot record that it stopped waiting.
func TestNobodyWaits(t *testing.T) {
	workspacetest.Home(t)
	r := Entry{RequestID: rand.Text(), DeviceID: "lab", WorkspaceID: "project", State: "submitting"}
	if err := Save(r); err != nil {
		t.Fatal(err)
	}
	state := func() string {
		t.Helper()
		entries, err := Recent()
		if err != nil || len(entries) != 1 {
			t.Fatal(entries, err)
		}
		return entries[0].State
	}
	ended := exec.Command(os.Args[0], "-test.run=^$")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	dir, _ := directory()
	store := func(state string, background bool, waiter int) {
		t.Helper()
		workspacetest.Write(t, dir, r.RequestID, fmt.Sprintf(`{"RequestID":%q,"DeviceID":"lab","WorkspaceID":"project","State":%q,"Background":%t,"Waiter":%d}`, r.RequestID, state, background, waiter))
	}
	for _, tc := range []struct {
		state      string
		background bool
		waiter     int
		want       string
	}{
		{"submitting", false, os.Getpid(), "submitting"},
		{"submitting", false, ended.Process.Pid, "unknown"},
		{"submitting", false, 0, "unknown"}, // from an earlier version
		{"running", false, os.Getpid(), "running"},
		{"running", false, ended.Process.Pid, "unknown"}, // killed after someone asked
		{"running", true, ended.Process.Pid, "running"},
		{"running", false, 0, "running"},
	} {
		if store(tc.state, tc.background, tc.waiter); state() != tc.want {
			t.Error(tc, state())
		}
	}

	if err := os.Remove(filepath.Join(dir, r.RequestID)); err != nil {
		t.Fatal(err)
	}
	if err := Save(r); err != nil || state() != "submitting" {
		t.Fatal(state(), err)
	}
	r.State = "running" // someone asks while this process waits
	if err := Update(r); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, r.RequestID)); err != nil || !strings.Contains(string(b), fmt.Sprintf(`"Waiter":%d}`, os.Getpid())) {
		t.Fatal(string(b), err)
	}
	store("submitting", false, ended.Process.Pid)
	if err := Update(r); err != nil || state() != "running" { // what the PC says now
		t.Fatal(state(), err)
	}
}

func TestConcurrentOutcomeCommit(t *testing.T) {
	workspacetest.Home(t)
	entry := Entry{DeviceID: "lab", RequestID: rand.Text(), WorkspaceID: "sample", State: "submitting", InputID: "input"}
	if err := Save(entry); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, id := range []string{"first", "second"} {
		go func(e Entry) {
			e.State, e.RunID = "running", id
			results <- Save(e)
		}(entry)
	}
	a, b := <-results, <-results
	if !(a == nil && b == ErrChanged || a == ErrChanged && b == nil) {
		t.Fatal(a, b)
	}
}

func TestStaleOutcomeCannotResurrectPrunedReceipt(t *testing.T) {
	workspacetest.Home(t)
	entry := Entry{DeviceID: "lab", WorkspaceID: "sample", InputID: "input", RequestID: rand.Text(), RunID: "job", State: "running"}
	if err := Save(entry); err != nil {
		t.Fatal(err)
	}
	list, err := Recent()
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	dir, err := directory()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(dir, entry.RequestID)); err != nil {
		t.Fatal(err)
	}
	if err = Update(entry); err != ErrChanged {
		t.Fatal("unstamped update after pruning", err)
	}
	if err = Save(list[0]); err != ErrChanged {
		t.Fatal(err)
	}
}

func TestExpand(t *testing.T) {
	workspacetest.Home(t)
	id := func(start string) string { return start + strings.Repeat("Q", 26-len(start)) }
	for _, j := range [][2]string{
		{id("3B25RE"), id("7F3A2C")},
		{id("3B25AA"), ""},
		{id("KM4T"), id("KM4T2")}, // one job, whichever ID is meant
	} {
		if err := Save(Entry{RequestID: j[0], RunID: j[1], DeviceID: "lab", WorkspaceID: "sample", State: "running"}); err != nil {
			t.Fatal(err)
		}
	}
	for prefix, want := range map[string]string{
		"3B25RE":         id("3B25RE"),
		"3b25a":          id("3B25AA"),
		"7f3a":           id("7F3A2C"),
		id("7F3A2C"):     id("7F3A2C"),
		"km4t":           id("KM4T"),
		id("KM4T2"):      id("KM4T2"),
		id("Z"):          id("Z"), // its record is gone
		id("3B25"):       id("3B25"),
		"3B25":           "",
		"3B2":            "",
		"":               "",
		"QQQQ":           "",
		id("3B25RE")[1:]: "",
	} {
		got, err := Expand(prefix)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q %v", prefix, got, err)
		}
		_, several := errors.AsType[Ambiguous](err)
		if want == "" && several != (prefix == "3B25") || want == "" && !several && err != ErrNoRecord {
			t.Errorf("%q: %v", prefix, err)
		}
	}
	if _, err := Expand("3b25"); len(err.(Ambiguous)) != 2 {
		t.Fatal(err)
	}
}

func TestActionReceipts(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	workspacetest.Home(t)
	r := Entry{RequestID: rand.Text(), DeviceID: "lab", WorkspaceID: "project", State: "running", RunID: "run", Control: true, GUI: true}
	if err := Save(r); err != nil {
		t.Fatal(err)
	}
	a, b := rand.Text(), rand.Text()
	escalated := r
	escalated.Input = true
	if !errors.Is(Update(escalated), ErrChanged) || !errors.Is(Action(escalated, a), ErrChanged) {
		t.Fatal("a receipt update must never grant physical input")
	}
	if err := Action(r, a); err != nil {
		t.Fatal(err)
	}
	if err := Learn(r); err != nil {
		t.Fatal(err)
	}
	if err := Action(r, b); !errors.Is(err, ErrChanged) {
		t.Fatal("stale lookup lost action", err)
	}
	old := r
	old.PendingAction = a
	if err := Action(old, ""); err != nil {
		t.Fatal(err)
	}
	if err := Action(r, b); err != nil {
		t.Fatal(err)
	}
	if err := Action(old, ""); !errors.Is(err, ErrChanged) {
		t.Fatal("late response cleared newer action", err)
	}
	current, err := Recent()
	if err != nil || current[0].PendingAction != b {
		t.Fatal(current, err)
	}

	// Another process can observe exit while the action reply is in flight.
	done := r
	done.State = "exited"
	if err := Learn(done); err != nil {
		t.Fatal(err)
	}
	r.PendingAction = b
	if err := Action(r, ""); err != nil {
		t.Fatal("could not clear confirmed action after exit", err)
	}
	current, err = Recent()
	if err != nil || current[0].State != "exited" || current[0].PendingAction != "" {
		t.Fatal("lost terminal state", current, err)
	}
}
