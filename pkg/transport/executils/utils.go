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
	return &file{
		tr:   ec.tr,
		ec:   ec,
		sudo: ec.sudo,
		path: path,
	}
}

func (ec *ExecCommands) Dir(path string) transport.Dir {
	return &dir{
		tr:   ec.tr,
		ec:   ec,
		sudo: ec.sudo,
		path: path,
	}
}

func (ec *ExecCommands) ReadLink(ctx context.Context, path string) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	// -f means follow symlinks and print same filename for non-existent files
	// -n no newline
	// can't use proper --canonicalize and --no-newline because we need to support busybox version of readlink
	cmd := []string{"readlink", "-f", "-n", path}
	runResult, err := ec.tr.RunCommand(ctx, cmd, transport.WithSudo(ec.sudo))
	if err != nil {
		return "", err
	}
	if runResult.ExitCode != 0 {
		if runResult.ExitCode == 1 && len(runResult.Stdout) == 0 && len(runResult.Stderr) == 0 {
			// it's arguable if we should return nil value or an error here
			// TODO change interface?
			return "", nil
		}
		return "", transport.FormatRunError(runResult)
	}
	if len(runResult.Stdout) == 0 {
		return "", fmt.Errorf("readlink gave empty result")
	}
	return string(runResult.Stdout), nil
}

func (ec *ExecCommands) Stat(ctx context.Context, path string) (transport.StatResult, error) {
	return ec.File(path).Stat(ctx)
}

func (ec *ExecCommands) Df(ctx context.Context, path string) (*transport.FsSizeInfo, error) {
	cmd := []string{"stat", "--file-system", "--printf=%S %a %b", path}
	stdout, err := transport.CheckedRunStdout(ctx, ec.tr, cmd)
	if err != nil {
		return nil, fmt.Errorf("stat fs: %w", err)
	}

	fields := strings.Fields(stdout)
	if len(fields) != 3 {
		return nil, fmt.Errorf("expected 3 fields in stat fs stdout: %s", stdout)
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

func (ec *ExecCommands) EnsureSymlink(ctx context.Context, link string, target string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if link == target {
		return nil
	}

	sr, err := ec.Stat(ctx, link)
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
	cmd := []string{"ln", "--symbolic", "--no-target-directory", target, link}
	return transport.CheckedRun(ctx, ec.tr, cmd, transport.WithSudo(ec.sudo))
}

func (ec *ExecCommands) MkFifo(ctx context.Context, path string) (alreadyExists bool, err error) {
	if ctx.Err() != nil {
		return false, ctx.Err()
	}

	cmd := []string{"mkfifo", path}
	runResult, err := ec.tr.RunCommand(ctx, cmd, transport.WithSudo(ec.sudo), transport.WithoutStdout())
	if err != nil {
		return false, err
	}
	if runResult.ExitCode != 0 {
		if strings.Contains(string(runResult.Stderr), "File exists") {
			sr, err := ec.Stat(ctx, path)
			if err != nil {
				return true, err
			}
			if !sr.IsFifo() {
				return true, fmt.Errorf("file already exists but it has different type: %v", sr.Type)
			}
			return true, nil
		}
		return false, transport.FormatRunError(runResult)
	}
	return false, nil
}
