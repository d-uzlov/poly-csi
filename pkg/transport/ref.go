package transport

import (
	"context"
	"fmt"
	"strings"
	"time"

	"meoe.io/poly-csi/pkg/logs"
)

// CheckedRun runs a commands, expecting zero exit code
// If command has exited with a different exit code, it returns an error.
func CheckedRun(ctx context.Context, tr Transport, cmd []string, opts ...ExecOption) error {
	runResult, err := tr.RunCommand(ctx, cmd, append([]ExecOption{WithoutStdout()}, opts...)...)
	if err != nil {
		return err
	}
	if runResult.ExitCode == 0 {
		return nil
	}

	return FormatRunError(runResult)
}

// CheckedRunStdout is same as CheckedRun, but it also returns command stdout on success
func CheckedRunStdout(ctx context.Context, tr Transport, cmd []string, opts ...ExecOption) (stdout []byte, err error) {
	runResult, err := tr.RunCommand(ctx, cmd, opts...)
	if err != nil {
		return nil, err
	}
	if runResult.ExitCode == 0 {
		return runResult.Stdout, nil
	}

	return nil, FormatRunError(runResult)
}

// RelaxedRun is same as CheckedRun, but it allows non-zero exit code in case command stderr contains specified substring
func RelaxedRun(ctx context.Context, tr Transport, cmd []string, allowStderr string, opts ...ExecOption) (recovered bool, err error) {
	runResult, err := tr.RunCommand(ctx, cmd, append([]ExecOption{WithoutStdout()}, opts...)...)
	if err != nil {
		return false, err
	}
	if runResult.ExitCode == 0 {
		return false, nil
	}

	stderr := string(runResult.Stderr)
	if strings.Contains(stderr, allowStderr) {
		return true, nil
	}
	return false, FormatRunError(runResult)
}

// FormatRunError creates a human-readable error from CommandResult
func FormatRunError(r RunResult) error {
	result := fmt.Sprintf("exit code %d", r.ExitCode)
	if r.Cancelled {
		if r.Timeout {
			result = "timed out: " + result
		} else {
			result = "cancelled by user: " + result
		}
	}
	if len(r.Stderr) != 0 {
		stderr := strings.TrimSpace(string(r.Stderr))
		return fmt.Errorf("%s: stderr: %s", result, stderr)
	}
	// use stdout as fallback if stderr is missing
	if len(r.Stdout) != 0 {
		stdout := strings.TrimSpace(string(r.Stdout))
		return fmt.Errorf("%s: stdout: %s", result, stdout)
	}
	return fmt.Errorf("%s: no output", result)
}

// Retry runs specified command in a loop.
// See RetryUntil.
func Retry(period time.Duration, maxDuration time.Duration, action func() error) error {
	return RetryUntil(period, time.Now().Add(maxDuration), action)
}

// RetryUntil runs specified command in a loop until specified timeout.
// It runs the command until it returns nil, or until endTime.
// If endTime has already been reached, it runs the command once and immediately finishes.
func RetryUntil(period time.Duration, endTime time.Time, action func() error) error {
	for time.Now().Before(endTime) {
		err := action()
		if err == nil {
			return nil
		}
		time.Sleep(period)
	}
	// if we are here, it means action returned error previously and we reached timeout
	// let's run it one last time
	return action()
}

func LockInBackground(ctx context.Context, l Lock, renewInterval time.Duration) (context.Context, error) {
	newCtx, cancel := context.WithCancel(ctx)

	if renewInterval == 0 {
		renewInterval = time.Second
	}
	err := l.Renew(ctx, renewInterval*3)
	if err != nil {
		// cancel unused context to make linter happy
		cancel()
		return nil, err
	}

	go func() {
		defer cancel()
		defer l.Release(context.Background())
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return
			case <-time.Tick(renewInterval):
			}

			err := l.Renew(ctx, renewInterval*3)
			if err == nil {
				continue
			}

			logs.FromCtx(ctx).Error("failed to renew lock", "error", err)

			// try to recover the lock at quicker intervals, up to 3/5 of second renewal interval
			recoverySuccess := false
			for range 3 {
				select {
				case <-ctx.Done():
					return
				case <-time.Tick(renewInterval / 5):
				}

				err = l.Renew(ctx, renewInterval*3)
				if err == nil {
					recoverySuccess = true
					break
				}
				logs.FromCtx(ctx).Error("failed to renew lock", "error", err)
			}
			if !recoverySuccess {
				return
			}
		}
	}()

	return newCtx, nil
}

func EnsureSymlink(ctx context.Context, tr Transport, link string, target string) error {
	if link == target {
		return nil
	}

	sr, err := tr.Cmds().File(link).Stat(ctx)
	if err != nil {
		return fmt.Errorf("check existing link at '%s': %w", link, err)
	}
	if sr.FileExists {
		if sr.Path == link {
			return fmt.Errorf("path '%s' already contains non-link", link)
		}
		if sr.Path != target {
			return fmt.Errorf("existing link '%s' points to '%s'", link, sr.Path)
		}
		// link already points to required path
		return nil
	}
	// link does not exist, need to create it
	return tr.Cmds().MakeSymlink(ctx, link, target)
}
