package respawn

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
)

var fast = Options{MinDelay: time.Millisecond, MaxDelay: 4 * time.Millisecond, StableAfter: time.Hour}

// counted returns a newCmd whose child appends a line to a file on each
// start, then runs script with $1 set to that file, and a count of starts.
func counted(t *testing.T, script string) (newCmd func() *exec.Cmd, starts func() int) {
	t.Helper()
	runs := filepath.Join(t.TempDir(), "runs")
	newCmd = func() *exec.Cmd {
		return exec.Command("sh", "-c", `echo x >>"$1"; `+script, "sh", runs)
	}
	starts = func() int {
		raw, err := os.ReadFile(runs)
		if err != nil {
			return 0
		}
		return strings.Count(string(raw), "x")
	}
	return newCmd, starts
}

func TestCleanExitStops(t *testing.T) {
	newCmd, starts := counted(t, "exit 0")
	if code := Run(context.Background(), zap.NewNop(), newCmd, fast); code != 0 {
		t.Fatalf("code %d", code)
	}
	if n := starts(); n != 1 {
		t.Fatalf("started %d times, want 1", n)
	}
}

func TestCrashAndErrorRestart(t *testing.T) {
	// Exits 1, then segfaults, then quits cleanly on the third start.
	newCmd, starts := counted(t, `n=$(grep -c x "$1"); [ "$n" -eq 1 ] && exit 1; [ "$n" -eq 2 ] && kill -SEGV $$; exit 0`)
	if code := Run(context.Background(), zap.NewNop(), newCmd, fast); code != 0 {
		t.Fatalf("code %d", code)
	}
	if n := starts(); n != 3 {
		t.Fatalf("started %d times, want 3", n)
	}
}

func TestCancelStopsChild(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	newCmd := func() *exec.Cmd { return exec.Command("sleep", "30") }
	done := make(chan int, 1)
	go func() { done <- Run(ctx, zap.NewNop(), newCmd, fast) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("code %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}

func TestStartErrorRetries(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	missing := filepath.Join(t.TempDir(), "missing")
	starts := 0
	newCmd := func() *exec.Cmd {
		starts++
		return exec.Command(missing)
	}
	if code := Run(ctx, zap.NewNop(), newCmd, fast); code != 0 {
		t.Fatalf("code %d", code)
	}
	if starts < 2 {
		t.Fatalf("started %d times, want retries", starts)
	}
}

func TestStripFlag(t *testing.T) {
	cases := map[string][]string{
		"-respawn":       {"-windowed"},
		"--respawn":      {"-windowed"},
		"-respawn=true":  {"-windowed"},
		"--respawn=1":    {"-windowed"},
		"-respawnx":      {"-respawnx", "-windowed"},
		"respawn":        {"respawn", "-windowed"},
		"-config=a.yaml": {"-config=a.yaml", "-windowed"},
	}
	for in, want := range cases {
		if got := StripFlag([]string{in, "-windowed"}, "respawn"); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	got := StripFlag([]string{"-debug", "--", "-respawn"}, "respawn")
	if want := []string{"-debug", "--", "-respawn"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after --: got %q, want %q", got, want)
	}
}
