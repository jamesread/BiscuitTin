// Package respawn keeps BiscuitTin running on a TV box: it runs the launcher
// as a child process and starts it again when it crashes or fails to start,
// for example when the TV was off and there was no monitor yet.
package respawn

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"go.uber.org/zap"
)

// Options tune the restart delays. The zero value uses the defaults.
type Options struct {
	// MinDelay is the wait before the first restart. Default 2s.
	MinDelay time.Duration
	// MaxDelay caps the wait, which doubles after each quick failure. Default 1m.
	MaxDelay time.Duration
	// StableAfter is how long a run must last for the wait to go back to
	// MinDelay. Default 1m.
	StableAfter time.Duration
}

func (o Options) withDefaults() Options {
	if o.MinDelay <= 0 {
		o.MinDelay = 2 * time.Second
	}
	if o.MaxDelay <= 0 {
		o.MaxDelay = time.Minute
	}
	if o.StableAfter <= 0 {
		o.StableAfter = time.Minute
	}
	return o
}

// Run starts the command newCmd returns, and a new one each time it exits
// with an error or is killed. It returns 0 when the child exits 0 (the user
// quit, or another instance was already running), and when ctx is cancelled,
// after sending the child SIGTERM and waiting for it.
func Run(ctx context.Context, logger *zap.Logger, newCmd func() *exec.Cmd, opts Options) int {
	opts = opts.withDefaults()
	delay := opts.MinDelay
	for {
		started := time.Now()
		code, err := runOnce(ctx, newCmd())
		if ctx.Err() != nil {
			return 0
		}
		if err == nil && code == 0 {
			return 0
		}
		ran := time.Since(started)
		if ran >= opts.StableAfter {
			delay = opts.MinDelay
		}
		logger.Warn("biscuittin exited, restarting",
			zap.Int("exitCode", code), zap.Error(err),
			zap.Duration("ran", ran.Round(time.Millisecond)), zap.Duration("in", delay))
		select {
		case <-ctx.Done():
			return 0
		case <-time.After(delay):
		}
		delay = min(delay*2, opts.MaxDelay)
	}
}

// runOnce runs cmd to the end. A cancelled ctx sends it SIGTERM, so it can
// clean up (pid file, log flush) before Run returns.
func runOnce(ctx context.Context, cmd *exec.Cmd) (int, error) {
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return exitCode(cmd, err)
	case <-ctx.Done():
		_ = cmd.Process.Signal(syscall.SIGTERM)
		return exitCode(cmd, <-done)
	}
}

func exitCode(cmd *exec.Cmd, err error) (int, error) {
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return -1, err
	}
	return cmd.ProcessState.ExitCode(), nil
}

// StripFlag returns args without the named boolean flag, in any of the forms
// the flag package accepts (-name, --name, -name=value), so the child does
// not respawn again.
func StripFlag(args []string, name string) []string {
	out := make([]string, 0, len(args))
	for i, a := range args {
		if a == "--" {
			return append(out, args[i:]...)
		}
		trimmed := strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-")
		if a != trimmed && (trimmed == name || strings.HasPrefix(trimmed, name+"=")) {
			continue
		}
		out = append(out, a)
	}
	return out
}
