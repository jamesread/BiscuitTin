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
// after the child has stopped. newCmd should build the command with
// exec.CommandContext(ctx, ...): Run makes cancelling send it SIGTERM, so it
// can clean up (pid file, log flush), rather than SIGKILL.
func Run(ctx context.Context, logger *zap.Logger, newCmd func(context.Context) *exec.Cmd, opts Options) int {
	opts = opts.withDefaults()
	var delay time.Duration
	for {
		started := time.Now()
		code, err := runOnce(newCmd(ctx))
		if finished(ctx, code, err) {
			return 0
		}
		delay = nextDelay(delay, time.Since(started), opts)
		logger.Warn("biscuittin exited, restarting",
			zap.Int("exitCode", code), zap.Error(err),
			zap.Duration("ran", time.Since(started).Round(time.Millisecond)), zap.Duration("in", delay))
		if !sleep(ctx, delay) {
			return 0
		}
	}
}

// finished reports whether Run should stop: it was cancelled, or the child
// quit cleanly.
func finished(ctx context.Context, code int, err error) bool {
	return ctx.Err() != nil || (err == nil && code == 0)
}

// nextDelay is the wait before the next start: MinDelay the first time and
// after a run that lasted StableAfter, otherwise double the last wait, up to
// MaxDelay.
func nextDelay(last, ran time.Duration, opts Options) time.Duration {
	if last == 0 || ran >= opts.StableAfter {
		return opts.MinDelay
	}
	return min(last*2, opts.MaxDelay)
}

// sleep waits d, and reports false if ctx was cancelled first.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// runOnce runs cmd to the end and returns its exit code.
func runOnce(cmd *exec.Cmd) (int, error) {
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	err := cmd.Run()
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
		if !isFlag(a, name) {
			out = append(out, a)
		}
	}
	return out
}

// isFlag reports whether arg is -name, --name or either with =value.
func isFlag(arg, name string) bool {
	trimmed := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
	if trimmed == arg {
		return false
	}
	return trimmed == name || strings.HasPrefix(trimmed, name+"=")
}
