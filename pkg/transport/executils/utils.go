package executils

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"meoe.io/poly-csi/pkg/transport"
)

var _ transport.Commands = &ExecCommands{}

type ExecCommands struct {
	tr   transport.Transport
	sudo bool
}

func New(tr transport.Transport, sudo bool) *ExecCommands {
	return &ExecCommands{tr: tr, sudo: sudo}
}

func (ec *ExecCommands) File(path string) transport.File {
	if path[0] != '/' {
		panic("file path must have absolute path, but got: " + path)
	}
	return &file{
		tr:   ec.tr,
		ec:   ec,
		sudo: ec.sudo,
		path: path,
	}
}

func (ec *ExecCommands) Dir(path string) transport.Dir {
	if path[0] != '/' {
		panic("file path must have absolute path, but got: " + path)
	}
	return &dir{
		tr:   ec.tr,
		ec:   ec,
		sudo: ec.sudo,
		path: path,
	}
}

func (ec *ExecCommands) StatFs(ctx context.Context, path string) (*transport.FsSizeInfo, error) {
	if path[0] != '/' {
		return nil, fmt.Errorf("file path must have absolute path, but got: %s'", path)
	}
	cmd := []string{"stat", "--file-system", "--printf=%S %a %b", path}
	stdout, err := transport.CheckedRunStdout(ctx, ec.tr, cmd, transport.WithSudo(ec.sudo))
	if err != nil {
		return nil, fmt.Errorf("stat fs: %w", err)
	}

	fields := strings.Fields(string(stdout))
	if len(fields) != 3 {
		return nil, fmt.Errorf("expected 3 fields in stat fs stdout: %s", string(stdout))
	}

	blockSize, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("parse block size '%s': %w", fields[0], err)
	}
	availBlocks, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("parse avail blocks '%s': %w", fields[1], err)
	}
	totalBlocks, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("parse total blocks '%s': %w", fields[2], err)
	}

	return &transport.FsSizeInfo{
		Size:      totalBlocks * blockSize,
		Available: availBlocks * blockSize,
		Used:      (totalBlocks - availBlocks) * blockSize,
	}, nil
}

func (ec *ExecCommands) MakeSymlink(ctx context.Context, link string, target string) error {
	if link[0] != '/' {
		return fmt.Errorf("link path must have absolute path, but got: %s'", link)
	}
	cmd := []string{"ln", "--symbolic", "--no-target-directory", target, link}
	return transport.CheckedRun(ctx, ec.tr, cmd, transport.WithSudo(ec.sudo), transport.WithoutStdout())
}

func (ec *ExecCommands) MkFifo(ctx context.Context, path string) error {
	if path[0] != '/' {
		return fmt.Errorf("file path must have absolute path, but got: %s'", path)
	}
	cmd := []string{"mkfifo", path}
	return transport.CheckedRun(ctx, ec.tr, cmd, transport.WithSudo(ec.sudo), transport.WithoutStdout())
}
