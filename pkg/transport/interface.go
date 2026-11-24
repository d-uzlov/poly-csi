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
	StatFs(ctx context.Context, path string) (*FsSizeInfo, error)
	MakeSymlink(ctx context.Context, link string, target string) error
	MkFifo(ctx context.Context, path string) error

	// File gives interface for file operations.
	// File does not need to be a regular file, can be special or directory.
	File(path string) File
	// Dir gives interface for directory-specific operations.
	Dir(path string) Dir
	// PersistentLock gives interface for filesystem-based lock that can survive connection issues or program restart.
	PersistentLock(lockFile string) Lock
}

type Lock interface {
	// Renew tries to capture lock for `timeout` duration starting from `now()`.
	// If lock is already captured by other owner, but lock timeout has expired, renew will succeed.
	// Caller must ensure that renew is called repeatedly with period smaller than timeout,
	// and assume that lock is forcefully released if unable to renew until timeout.
	Renew(ctx context.Context, timeout time.Duration) error
	Release(ctx context.Context) error
}

type File interface {
	ReadBytes(ctx context.Context) ([]byte, error)
	// ReadString reads file contents, converts it into string and trims white spaces from beginning and end
	ReadString(ctx context.Context) (string, error)
	// WriteDirect is the standard write into a file
	WriteDirect(ctx context.Context, data []byte) error
	// WriteSafe creates a temporary file, writes it and then replaces the original file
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
