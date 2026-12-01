package localexec

import (
	"context"
	"fmt"
	"os"
	"os/user"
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
	if path[0] != '/' {
		panic("file path must have absolute path, but got: " + path)
	}
	return &file{
		tr:   s.tr,
		s:    s,
		path: path,
	}
}

func (s *nativeCommands) Dir(path string) transport.Dir {
	if path[0] != '/' {
		panic("file path must have absolute path, but got: " + path)
	}
	return &dir{
		tr:   s.tr,
		s:    s,
		path: path,
	}
}

func (s *nativeCommands) StatFs(ctx context.Context, path string) (*transport.FsSizeInfo, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// TODO implement df natively
	return executils.New(s.tr, false).StatFs(ctx, path)
}

func (s *nativeCommands) MakeSymlink(ctx context.Context, link string, target string) error {
	if link[0] != '/' {
		return fmt.Errorf("link path must have absolute path, but got: %s'", link)
	}
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = s.makeSymlinkSync(ctx, link, target)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (s *nativeCommands) makeSymlinkSync(ctx context.Context, link string, target string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("link '%s' -> '%s'", link, target))

	return os.Symlink(target, link)
}

func (s *nativeCommands) MkFifo(ctx context.Context, path string) error {
	if path[0] != '/' {
		return fmt.Errorf("file path must have absolute path, but got: %s'", path)
	}
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = s.mkFifoSync(ctx, path)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (s *nativeCommands) mkFifoSync(ctx context.Context, path string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("mkfifo %s", path))
	return syscall.Mkfifo(path, 0666)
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
