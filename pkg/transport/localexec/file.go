package localexec

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"meoe.io/poly-csi/pkg/logs"
	"meoe.io/poly-csi/pkg/transport"
)

type file struct {
	tr   transport.Transport
	s    *nativeCommands
	path string
}

func (f *file) ReadBytes(ctx context.Context) ([]byte, error) {
	finishCh := make(chan struct{})
	var result []byte
	var err error
	go func() {
		defer close(finishCh)
		result, err = f.readSync(ctx)
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-finishCh:
		return result, err
	}
}

func (f *file) ReadString(ctx context.Context) (string, error) {
	finishCh := make(chan struct{})
	var result []byte
	var err error
	go func() {
		defer close(finishCh)
		result, err = f.readSync(ctx)
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-finishCh:
		return strings.TrimSpace(string(result)), err
	}
}

func (f *file) readSync(ctx context.Context) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("read %s", f.path))

	result, err := os.ReadFile(f.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return result, nil
}

func (f *file) WriteDirect(ctx context.Context, data []byte) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = f.writeSync(ctx, data)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (f *file) writeSync(ctx context.Context, data []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("write %s", f.path))

	return os.WriteFile(f.path, data, 0666)
}

func (f *file) WriteSafe(ctx context.Context, data []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	tmpFile := f.s.File(f.path + ".~tmp")

	err := tmpFile.WriteDirect(ctx, data)
	if err != nil {
		return err
	}
	return tmpFile.Move(ctx, f.path)
}

func (f *file) Move(ctx context.Context, dest string) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = f.moveSync(ctx, dest)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (f *file) moveSync(ctx context.Context, dest string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if f.path == dest {
		return nil
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("move '%s' '%s'", f.path, dest))

	err := os.Rename(f.path, dest)
	// todo handle moves between filesystems
	return err
}

func (f *file) Remove(ctx context.Context) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = f.rmFileSync(ctx)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (f *file) rmFileSync(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("rm %s", f.path))

	err := os.Remove(f.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return nil
}

func (f *file) Stat(ctx context.Context) (result transport.StatResult, err error) {
	finishCh := make(chan struct{})
	go func() {
		defer close(finishCh)
		result, err = f.statSync(ctx)
	}()

	select {
	case <-ctx.Done():
		return transport.StatResult{}, ctx.Err()
	case <-finishCh:
		return result, err
	}
}

func (f *file) readLinkSync(ctx context.Context, path string) (result string, err error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}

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

func (f *file) statSync(ctx context.Context) (result transport.StatResult, err error) {
	if ctx.Err() != nil {
		return transport.StatResult{}, ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("stat %s", f.path))
	defer func() {
		logs.FromCtx(ctx).Result("local exec: running command (optimized)", "cmd", fmt.Sprintf("stat %s", f.path), "result", result, "error", err)
	}()

	realPath, err := f.readLinkSync(ctx, f.path)
	if err != nil {
		return transport.StatResult{}, fmt.Errorf("ReadLink: %w", err)
	}
	if realPath == "" {
		return transport.StatResult{
			Type:         0,
			Path:         "",
			FileExists:   false,
			ParentExists: false,
		}, nil
	}

	if ctx.Err() != nil {
		return transport.StatResult{}, ctx.Err()
	}

	stat, err := os.Stat(realPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return transport.StatResult{
				Type:         0,
				Path:         realPath,
				FileExists:   false,
				ParentExists: true,
			}, nil
		}
		return transport.StatResult{}, fmt.Errorf("os.Stat: %w", err)
	}
	sysStat, ok := stat.Sys().(*syscall.Stat_t)
	if !ok {
		return transport.StatResult{}, fmt.Errorf("os.Stat: not a posix filesystem")
	}

	result = transport.StatResult{
		Path:         realPath,
		FileExists:   true,
		ParentExists: true,
		Uid:          fmt.Sprintf("%d", sysStat.Uid),
		Gid:          fmt.Sprintf("%d", sysStat.Gid),
	}

	mode := stat.Mode()
	switch {
	case mode.IsDir():
		result.Type = transport.FtDirectory
	case mode.IsRegular():
		result.Type = transport.FtFile
	case mode&os.ModeDevice != 0:
		result.Type = transport.FtBlock
	case mode&os.ModeNamedPipe != 0:
		result.Type = transport.FtFifo
	}

	return result, nil
}

func (f *file) Chown(ctx context.Context, user_ string, group string) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = f.chownSync(ctx, user_, group)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (f *file) chownSync(ctx context.Context, user_ string, group string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	uid := -1
	gid := -1
	var err error

	if user_ != "" {
		uid, err = lookupUid(user_)
		if err != nil {
			return fmt.Errorf("resolve user '%s': %w", user_, err)
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	if group != "" {
		gid, err = lookupGid(group)
		if err != nil {
			return fmt.Errorf("resolve group '%s': %w", group, err)
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: os.Chown", "path", f.path, "uid", uid, "gid", gid)

	return os.Chown(f.path, uid, gid)
}

func (f *file) Chmod(ctx context.Context, mode string) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = f.chmodSync(ctx, mode)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (f *file) chmodSync(ctx context.Context, mode string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	modeBits, err := strconv.ParseUint(mode, 8, 32)
	if err != nil {
		return fmt.Errorf("parse mode: %w", err)
	}
	mode32 := os.FileMode(modeBits)

	logs.FromCtx(ctx).Command("local exec: os.Chmod", "path", f.path, "mode", strconv.FormatUint(uint64(mode32), 8))

	return os.Chmod(f.path, mode32)
}
