package executils

import (
	"context"
	_ "embed"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"meoe.io/poly-csi/pkg/transport"
)

func (ec *ExecCommands) PersistentLock(lockFile string) transport.Lock {
	lockId := uuid.NewString()

	return &lock{
		tr:       ec.tr,
		lockFile: lockFile,
		id:       lockId,
	}
}

type lock struct {
	tr       transport.Transport
	lockFile string
	id       string
}

func (l *lock) Renew(ctx context.Context, timeout time.Duration) error {
	timeoutCentiSeconds := timeout.Milliseconds() / 10
	cmd := []string{"sh", "-eu", "/dev/stdin", l.id, l.lockFile, strconv.Itoa(int(timeoutCentiSeconds))}
	res, err := l.tr.RunCommand(ctx, cmd, transport.WithLock(l.lockFile), transport.WithStdinBytes([]byte(lockScript)))
	if err != nil {
		return err
	}
	return formatScriptExitCode(res, l.lockFile)
}

func (l *lock) Release(ctx context.Context) error {
	cmd := []string{"sh", "-eu", "/dev/stdin", l.id, l.lockFile}
	res, err := l.tr.RunCommand(ctx, cmd, transport.WithLock(l.lockFile), transport.WithStdinBytes([]byte(unlockScript)))
	if err != nil {
		return err
	}
	return formatScriptExitCode(res, l.lockFile)
}

func formatScriptExitCode(r transport.RunResult, file string) error {
	switch r.ExitCode {
	case 0:
		return nil
	case 10:
		return fmt.Errorf("failed to read /proc/uptime")
	case 11:
		return fmt.Errorf("failed to read lock file at '%s'", file)
	case 19:
		return fmt.Errorf("failed to write lock file at '%s'", file)
	case 21:
		return fmt.Errorf("lock is owned by different id and is not expired: '%s'", file)
	case 22:
		return fmt.Errorf("lock is owned by different id: '%s'", file)
	case 30:
		return fmt.Errorf("file header mismatch")
	case 31:
		return fmt.Errorf("unsupported lock version at '%s'", file)
	default:
		return transport.FormatRunError(r)
	}
}

//go:embed lock_renew.sh
var lockScript []byte

//go:embed lock_release.sh
var unlockScript []byte
