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
	cmd := []string{"/bin/ls", d.path}
	runResult, err := d.tr.RunCommand(ctx, cmd, transport.WithSudo(d.sudo))
	if err != nil {
		return nil, err
	}
	if runResult.ExitCode == 0 {
		return strings.Fields(string(runResult.Stdout)), nil
	}

	if strings.Contains(string(runResult.Stderr), "No such file or directory") {
		return nil, nil
	}
	return nil, transport.FormatRunError(runResult)
}

func (d *dir) Create(ctx context.Context, parents bool) error {
	cmd := []string{"mkdir", d.path}
	if parents {
		cmd = append(cmd, "-p")
	}
	_, err := transport.RelaxedRun(ctx, d.tr, cmd, "File exists", transport.WithSudo(d.sudo), transport.WithoutStdout())
	return err
}

func (d *dir) RemoveRecursive(ctx context.Context) error {
	cmd := []string{"rm", "-r", d.path}
	_, err := transport.RelaxedRun(ctx, d.tr, cmd, "No such file or directory", transport.WithSudo(d.sudo), transport.WithoutStdout())
	return err
}

func (d *dir) RemoveSafe(ctx context.Context) error {
	cmd := []string{"rmdir", d.path}
	_, err := transport.RelaxedRun(ctx, d.tr, cmd, "No such file or directory", transport.WithSudo(d.sudo), transport.WithoutStdout())
	return err
}

func (d *dir) Chown(ctx context.Context, user string, group string) error {
	if user == "" && group == "" {
		return fmt.Errorf("user and group are empty")
	}

	// -L : dereference all symlinks
	// -R : recursive
	cmd := []string{"chown", "-L", "-R", fmt.Sprintf("%s:%s", user, group), d.path}
	return transport.CheckedRun(ctx, d.tr, cmd, transport.WithSudo(d.sudo), transport.WithoutStdout())
}

func (d *dir) Chmod(ctx context.Context, mode string) error {
	if mode == "" {
		return fmt.Errorf("mode is empty")
	}

	cmd := []string{"chmod", "-R", mode, d.path}
	return transport.CheckedRun(ctx, d.tr, cmd, transport.WithSudo(d.sudo), transport.WithoutStdout())
}
