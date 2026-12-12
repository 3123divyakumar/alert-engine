package cmd

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// The keeper starts this test alone in a fresh copy of the test binary.
func TestKeeperChild(t *testing.T) {
	switch os.Getenv("KEEPER_TEST_CHILD") {
	case "wait":
		time.Sleep(30 * time.Second) // Safety limit if the parent test dies.
	case "fail":
		os.Exit(1)
	}
}

type launch struct {
	child *exec.Cmd
	at    time.Time
	err   error
}

type testKeeper struct {
	cancel  context.CancelFunc
	signals chan os.Signal
	starts  chan launch
	done    chan struct{}
}

func runTestKeeper(t *testing.T, modes ...string) *testKeeper {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	k := &testKeeper{cancel, make(chan os.Signal, 1), make(chan launch, 1), make(chan struct{})}
	t.Cleanup(func() {
		cancel()
		k.wait(t)
	})
	go func() {
		defer close(k.done)
		keep(ctx, k.signals, slog.New(slog.DiscardHandler), func() (*exec.Cmd, error) {
			mode := "wait"
			if len(modes) > 0 {
				mode, modes = modes[0], modes[1:]
			}
			child := exec.Command(exe, "-test.run=^TestKeeperChild$")
			child.Env = append(os.Environ(), "KEEPER_TEST_CHILD="+mode, "GORACE=atexit_sleep_ms=0")
			err := child.Start()
			select {
			case k.starts <- launch{child, time.Now(), err}:
			case <-ctx.Done():
			}
			return child, err
		})
	}()
	return k
}

func (k *testKeeper) next(t *testing.T) launch {
	t.Helper()
	select {
	case run := <-k.starts:
		if run.err != nil {
			t.Fatal(run.err)
		}
		return run
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for a child")
		return launch{}
	}
}

func (k *testKeeper) wait(t *testing.T) {
	t.Helper()
	select {
	case <-k.done:
	case <-time.After(10 * time.Second):
		t.Fatal("keeper did not stop")
	}
}

func TestKeepRestartsAndCancels(t *testing.T) {
	k := runTestKeeper(t, "wait", "success", "fail", "wait")
	first := k.next(t)
	if err := first.child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	second, third, fourth := k.next(t), k.next(t), k.next(t)
	if elapsed := third.at.Sub(second.at); elapsed < 200*time.Millisecond {
		t.Errorf("third start after %v, want at least 200ms", elapsed)
	}
	if elapsed := fourth.at.Sub(third.at); elapsed < 400*time.Millisecond {
		t.Errorf("fourth start after %v, want at least 400ms", elapsed)
	}
	k.cancel()
	k.wait(t)
	if !second.child.ProcessState.Success() || third.child.ProcessState.ExitCode() != 1 {
		t.Error("expected a clean exit followed by a failed exit")
	}
	if fourth.child.ProcessState == nil || fourth.child.ProcessState.Success() {
		t.Error("cancellation did not stop and reap the last child")
	}
}

func TestKeepForwardsInterrupt(t *testing.T) {
	k := runTestKeeper(t)
	run := k.next(t)
	k.signals <- os.Interrupt
	k.wait(t)
	state := run.child.ProcessState
	if state == nil || state.Success() {
		t.Fatal("interrupt did not stop and reap the child")
	}
	if runtime.GOOS != "windows" {
		status, ok := state.Sys().(syscall.WaitStatus)
		if !ok || status.Signal() != syscall.SIGINT {
			t.Errorf("expected SIGINT, got %v", state)
		}
	}
}

func TestRestartBackoff(t *testing.T) {
	var b restartBackoff
	for i, ms := range []time.Duration{0, 200, 400, 800, 1600, 2000, 2000} {
		if got := b.after(10*time.Second - 1); got != ms*time.Millisecond {
			t.Errorf("restart %d waited %v, want %dms", i+1, got, ms)
		}
	}
	if got := b.after(10 * time.Second); got != 0 {
		t.Errorf("restart after a healthy run waited %v", got)
	}
}
