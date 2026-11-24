package executils

import (
	"context"
	"fmt"
	"strings"

	"meoe.io/poly-csi/pkg/transport"
)

type dir struct {
	tr   transport.Transport
	ec   *ExecCommands
	sudo bool
	path string
}

func (d *dir) ListFiles(ctx context.Context) ([]string, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	cmd := []string{"/bin/ls", d.path}
	runResult, err := d.tr.RunCommand(ctx, cmd, transport.WithSudo(d.sudo))
	if err != nil {
		return nil, err
	}
	if runResult.ExitCode != 0 {
		if strings.Contains(string(runResult.Stderr), "No such file or directory") {
			return nil, nil
		}
		return nil, transport.FormatRunError(runResult)
	}
	return strings.Fields(string(runResult.Stdout)), nil
}

func (d *dir) Create(ctx context.Context, parents bool) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	cmd := []string{"mkdir", d.path}
	if parents {
		cmd = append(cmd, "-p")
	}
	runResult, err := d.tr.RunCommand(ctx, cmd, transport.WithSudo(d.sudo), transport.WithoutStdout())
	if err != nil {
		return err
	}
	if runResult.ExitCode != 0 {
		if strings.Contains(string(runResult.Stderr), "File exists") {
			return nil
		}
		return transport.FormatRunError(runResult)
	}
	return nil
}

func (d *dir) RemoveRecursive(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	cmd := []string{"rm", "-r", d.path}
	runResult, err := d.tr.RunCommand(ctx, cmd, transport.WithSudo(d.sudo), transport.WithoutStdout())
	if err != nil {
		return err
	}
	if runResult.ExitCode != 0 {
		if strings.Contains(string(runResult.Stderr), "No such file or directory") {
			return nil
		}
		return transport.FormatRunError(runResult)
	}
	return nil
}

func (d *dir) RemoveSafe(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	cmd := []string{"rmdir", d.path}
	runResult, err := d.tr.RunCommand(ctx, cmd, transport.WithSudo(d.sudo), transport.WithoutStdout())
	if err != nil {
		return err
	}
	if runResult.ExitCode != 0 {
		if strings.Contains(string(runResult.Stderr), "No such file or directory") {
			return nil
		}
		return transport.FormatRunError(runResult)
	}
	return nil
}

func (d *dir) Chown(ctx context.Context, user string, group string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if user == "" && group == "" {
		return fmt.Errorf("user and group are empty")
	}

	// -L : dereference all symlinks
	// -R : recursive
	cmd := []string{"chown", "-L", "-R", fmt.Sprintf("%s:%s", user, group), d.path}
	return transport.CheckedRun(ctx, d.tr, cmd, transport.WithSudo(d.sudo))
}

func (d *dir) Chmod(ctx context.Context, mode string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if mode == "" {
		return fmt.Errorf("mode is empty")
	}

	cmd := []string{"chmod", "-R", mode, d.path}
	return transport.CheckedRun(ctx, d.tr, cmd, transport.WithSudo(d.sudo))
}
