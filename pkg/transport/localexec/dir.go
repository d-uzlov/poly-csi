package localexec

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"meoe.io/poly-csi/pkg/logs"
	"meoe.io/poly-csi/pkg/transport"
)

type dir struct {
	tr   transport.Transport
	s    *nativeCommands
	path string
}

func (d *dir) ListFiles(ctx context.Context) ([]string, error) {
	finishCh := make(chan struct{})
	var result []string
	var err error
	go func() {
		defer close(finishCh)
		result, err = d.lsSync(ctx)
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-finishCh:
		return result, err
	}
}

func (d *dir) lsSync(ctx context.Context) ([]string, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("ls %s", d.path))

	entries, err := os.ReadDir(d.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("os.ReadDir: %w", err)
	}
	var result []string
	for _, v := range entries {
		result = append(result, v.Name())
	}
	return result, nil
}

func (d *dir) Create(ctx context.Context, parents bool) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = d.mkdirSync(ctx, parents)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (d *dir) mkdirSync(ctx context.Context, parents bool) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if parents {
		logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("mkdir with parents %s", d.path))

		return os.MkdirAll(d.path, 0777)
	}
	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("mkdir %s", d.path))

	err := os.Mkdir(d.path, 0777)
	if !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}

func (d *dir) RemoveRecursive(ctx context.Context) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = d.rmDirRecursiveSync(ctx)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (d *dir) rmDirRecursiveSync(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("rmdir recursive %s", d.path))

	return os.RemoveAll(d.path)
}

func (d *dir) RemoveSafe(ctx context.Context) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = d.rmDirSync(ctx)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (d *dir) rmDirSync(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	logs.FromCtx(ctx).Command("local exec: running command (optimized)", "cmd", fmt.Sprintf("rmdir %s", d.path))

	err := os.Remove(d.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return nil
}

func (d *dir) Chown(ctx context.Context, user_ string, group string) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = d.chownSync(ctx, user_, group)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (d *dir) chownSync(ctx context.Context, user_ string, group string) error {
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

	logs.FromCtx(ctx).Command("local exec: os.Chown", "path", d.path, "uid", uid, "gid", gid)

	return filepath.WalkDir(d.path, func(curPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return os.Chown(curPath, uid, gid)
	})
}

func (d *dir) Chmod(ctx context.Context, mode string) error {
	finishCh := make(chan struct{})
	var err error
	go func() {
		defer close(finishCh)
		err = d.chmodSync(ctx, mode)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-finishCh:
		return err
	}
}

func (d *dir) chmodSync(ctx context.Context, mode string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	modeBits, err := strconv.ParseUint(mode, 8, 32)
	if err != nil {
		return fmt.Errorf("parse mode: %w", err)
	}
	mode32 := os.FileMode(modeBits)

	logs.FromCtx(ctx).Command("local exec: os.Chmod", "path", d.path, "mode", strconv.FormatUint(uint64(mode32), 8))

	return filepath.WalkDir(d.path, func(curPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chmod(curPath, mode32)
	})
}
