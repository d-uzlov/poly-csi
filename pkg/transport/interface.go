package transport

import (
	"context"
	"time"
)

type Transport interface {
	// Cleanup stops background processes and releases external resources
	// After cleanup this transport may be inoperable
	Cleanup()
	// SetCommands sets command overrides
	// It's not thread-safe.
	SetCommands(commands ExecReplacement)
	// RunCommand runs specified command to completion
	// Safe to run in parallel.
	RunCommand(ctx context.Context, cmd []string, opts ...ExecOption) (RunResult, error)
	// Cmds creates Commands object with optimized common commands
	// Safe to run in parallel.
	Cmds() Commands
	SudoCmds() Commands
}

type RunResult struct {
	// Stdout contains raw command stdout.
	// Can be empty if stdout was disabled.
	Stdout   []byte
	Stderr   []byte
	ExitCode int
	// Cancelled is set if command was cancelled for any reason.
	Cancelled bool
	// Timeout is set if command exceeded timeout.
	Timeout bool
}

type Commands interface {
	// ReadLink reads a path in filesystem, following symlinks.
	// Returns same filename if last part does not exist.
	// Returns empty value if parent paths don't exist.
	ReadLink(ctx context.Context, path string) (string, error)
	// Stat probes info about ReadLink(path)
	Df(ctx context.Context, path string) (*FsSizeInfo, error)
	EnsureSymlink(ctx context.Context, link string, target string) error
	MkFifo(ctx context.Context, path string) (alreadyExists bool, err error)

	File(path string) File
	Dir(path string) Dir
	PersistentLock(lockFile string) Lock
}

type Lock interface {
	Renew(ctx context.Context, timeout time.Duration) error
	Release(ctx context.Context) error
}

type File interface {
	ReadBytes(ctx context.Context) ([]byte, error)
	ReadString(ctx context.Context) (string, error)
	WriteDirect(ctx context.Context, data []byte) error
	WriteSafe(ctx context.Context, data []byte) error
	Move(ctx context.Context, dest string) error
	Remove(ctx context.Context) error

	Stat(ctx context.Context) (StatResult, error)
	Chown(ctx context.Context, user string, group string) error
	Chmod(ctx context.Context, mode string) error
}

type Dir interface {
	ListFiles(ctx context.Context) ([]string, error)
	// Create directory. Idempotent, returns nil is directory already exists
	Create(ctx context.Context, parents bool) error
	// Delete directory with contents
	RemoveRecursive(ctx context.Context) error
	// Delete directory, fail if directory is not empty
	RemoveSafe(ctx context.Context) error

	// Stat(ctx context.Context, path string) (StatResult, error)

	Chown(ctx context.Context, user string, group string) error
	Chmod(ctx context.Context, mode string) error
}

const (
	// skip zero to be able to detect uninitialized variables
	__zero = iota
	FtDirectory
	FtBlock
	FtFile
	FtFifo
	// FtLink
)

type StatResult struct {
	Type int
	// Path is the full file path with all symlinks resolved.
	Path         string
	FileExists   bool
	ParentExists bool
	Uid          string
	Gid          string
}

type FsSizeInfo struct {
	Size      int64
	Used      int64
	Available int64
}

func (r StatResult) IsDirectory() bool { return r.Type == FtDirectory }
func (r StatResult) IsBlock() bool     { return r.Type == FtBlock }
func (r StatResult) IsFile() bool      { return r.Type == FtFile }
func (r StatResult) IsFifo() bool      { return r.Type == FtFifo }
