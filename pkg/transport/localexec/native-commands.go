package localexec

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"

	"meoe.io/poly-csi/pkg/logs"
	"meoe.io/poly-csi/pkg/transport"
	"meoe.io/poly-csi/pkg/transport/executils"
)

type nativeCommands struct {
	tr transport.Transport
}

func newNativeCommands(tr transport.Transport) *nativeCommands {
	return &nativeCommands{
		tr: tr,
	}
}

func (s *nativeCommands) File(path string) transport.File {
	return &file{
		tr:   s.tr,
		s:   s,
		path: path,
	}
}

func (s *nativeCommands) Dir(path string) transport.Dir {
	return &dir{
		tr:   s.tr,
		s:   s,
		path: path,
	}
}

func (s *nativeCommands) ReadLink(ctx context.Context, path string) (result string, err error) {
	finishCh := make(chan struct{})
	go func() {
		defer close(finishCh)
		result, err = s.readLinkSync(ctx, path)
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-finishCh:
		return result, err
	}
}

func (s *nativeCommands) readLinkSync(ctx context.Context, path string) (result string, err error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("readlink %s", path))
	defer func() {
		logs.FromCtx(ctx).Result("local exec: running command (optimized)", "cmd", fmt.Sprintf("readlink %s", path), "result", result, "error", err)
	}()

	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}

	parent := filepath.Dir(abs)
	filename := filepath.Base(abs)

	resolvedDir, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", fmt.Errorf("filepath.EvalSymlinks: %w", err)
	}

	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	info, err := os.Stat(resolvedDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("os.Stat(parentDir): %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("parent is not a directory: %s", resolvedDir)
	}

	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	// os.Readlink does not like it when file is not a symlink, need to check it first
	file := filepath.Join(resolvedDir, filename)
	info, err = os.Lstat(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return file, nil
		}
		return "", fmt.Errorf("os.Stat(file): %w", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return file, nil
	}

	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	resolvedLink, err := os.Readlink(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return file, nil
		}
		return "", fmt.Errorf("os.Readlink: %w", err)
	}
	if filepath.IsAbs(resolvedLink) {
		return resolvedLink, nil
	}

	resolvedAbs, err := filepath.Abs(filepath.Join(resolvedDir, resolvedLink))
	if err != nil {
		return "", err
	}
	return resolvedAbs, nil
}

func (s *nativeCommands) Df(ctx context.Context, path string) (*transport.FsSizeInfo, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// TODO implement df natively
	return executils.New(s.tr, false).Df(ctx, path)
}

func (s *nativeCommands) EnsureSymlink(ctx context.Context, link string, target string) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = s.ensureSymlinkSync(ctx, link, target)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (s *nativeCommands) ensureSymlinkSync(ctx context.Context, link string, target string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if link == target {
		return nil
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("link '%s' -> '%s'", link, target))

	sr, err := s.File(link).Stat(ctx)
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
	err = os.Symlink(target, link)
	if err != nil {
		return fmt.Errorf("os.Symlink: %w", err)
	}
	return nil
}

func (s *nativeCommands) MkFifo(ctx context.Context, path string) (alreadyExists bool, err error) {
	finishCh := make(chan struct{})
	go func() {
		defer close(finishCh)
		alreadyExists, err = s.mkFifoSync(ctx, path)
	}()

	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-finishCh:
		return alreadyExists, err
	}
}

func (s *nativeCommands) mkFifoSync(ctx context.Context, path string) (alreadyExists bool, err error) {
	if ctx.Err() != nil {
		return false, ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("mkfifo %s", path))
	err = syscall.Mkfifo(path, 0666)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return true, nil
		}
		return false, err
	}

	return false, nil
}

func (s *nativeCommands) PersistentLock(lockFile string) transport.Lock {
	// TODO add optimized implementation
	return executils.New(s.tr, false).PersistentLock(lockFile)
}

func lookupUid(str string) (int, error) {
	val, err := strconv.Atoi(str)
	if err == nil {
		return val, nil
	}
	u, err := user.Lookup(str)
	if err != nil {
		return -1, err
	}
	return strconv.Atoi(u.Uid)
}

func lookupGid(str string) (int, error) {
	val, err := strconv.Atoi(str)
	if err == nil {
		return val, nil
	}
	g, err := user.LookupGroup(str)
	if err != nil {
		return -1, err
	}
	return strconv.Atoi(g.Gid)
}
