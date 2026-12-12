package cmd

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

// Keep the engine in a child process so it can be killed and restarted inside the container.
func keepCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "keep",
		Short: "Run serve and restart it whenever it exits",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			signals := make(chan os.Signal, 1)
			signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
			defer signal.Stop(signals)

			log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
			keep(command.Context(), signals, log, func() (*exec.Cmd, error) {
				child := exec.Command(exe, "serve")
				child.Stdout, child.Stderr = os.Stdout, os.Stderr
				return child, child.Start()
			})
			return nil
		},
	}
}

func keep(ctx context.Context, signals <-chan os.Signal, log *slog.Logger, start func() (*exec.Cmd, error)) {
	var backoff restartBackoff
	for ctx.Err() == nil {
		select {
		case <-signals:
			return
		default:
		}
		started := time.Now()
		child, err := start()
		if err != nil {
			log.Error("could not start serve", "error", err)
		} else if watchChild(ctx, signals, log.With("pid", child.Process.Pid), child) {
			return
		}

		if pause := backoff.after(time.Since(started)); pause > 0 {
			select {
			case <-ctx.Done():
				return
			case <-signals:
				return
			case <-time.After(pause):
			}
		}
	}
}

// A healthy run earns another immediate restart. Repeated short runs slow down.
type restartBackoff struct{ delay time.Duration }

func (b *restartBackoff) after(uptime time.Duration) time.Duration {
	if uptime >= 10*time.Second {
		b.delay = 0
	}
	pause := b.delay
	b.delay = min(2*time.Second, max(200*time.Millisecond, 2*pause))
	return pause
}

// watchChild always reaps the child. It returns true when the keeper should exit too.
func watchChild(ctx context.Context, signals <-chan os.Signal, log *slog.Logger, child *exec.Cmd) bool {
	log.Info("serve started")
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()

	var sig os.Signal
	var err error
	select {
	case err = <-done:
	case sig = <-signals:
	case <-ctx.Done():
		sig = syscall.SIGTERM
	}
	if sig != nil {
		err = stopChild(child.Process, sig, done)
	}
	log.Info("serve exited", "error", err)
	return sig != nil
}

func stopChild(process *os.Process, sig os.Signal, done <-chan error) error {
	if err := process.Signal(sig); err == nil {
		select {
		case err := <-done:
			return err
		case <-time.After(8 * time.Second):
		}
	}
	// Windows cannot deliver these Unix signals to another process.
	if err := process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return <-done
}
