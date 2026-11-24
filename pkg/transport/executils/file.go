package executils

import (
	"context"
	"fmt"
	"strings"

	"meoe.io/poly-csi/pkg/transport"
)

type file struct {
	tr   transport.Transport
	ec   *ExecCommands
	sudo bool
	path string
}

func (f *file) ReadBytes(ctx context.Context) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	cmd := []string{"cat", f.path}
	runResult, err := f.tr.RunCommand(ctx, cmd, transport.WithSudo(f.sudo))
	if err != nil {
		return nil, err
	}
	if runResult.ExitCode != 0 {
		if strings.Contains(string(runResult.Stderr), "No such file or directory") {
			return nil, nil
		}
		return nil, transport.FormatRunError(runResult)
	}
	return runResult.Stdout, nil
}

func (f *file) ReadString(ctx context.Context) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	cmd := []string{"cat", f.path}
	runResult, err := f.tr.RunCommand(ctx, cmd, transport.WithSudo(f.sudo))
	if err != nil {
		return "", err
	}
	if runResult.ExitCode != 0 {
		if strings.Contains(string(runResult.Stderr), "No such file or directory") {
			return "", nil
		}
		return "", transport.FormatRunError(runResult)
	}
	return strings.TrimSpace(string(runResult.Stdout)), nil
}

func (f *file) WriteDirect(ctx context.Context, data []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	cmd := []string{"tee", f.path}
	runResult, err := f.tr.RunCommand(ctx, cmd, transport.WithSudo(f.sudo), transport.WithStdinBytes(data), transport.WithoutStdout())
	if err != nil {
		return err
	}
	if runResult.ExitCode != 0 {
		return transport.FormatRunError(runResult)
	}
	return nil
}

func (f *file) WriteSafe(ctx context.Context, data []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	tmpFile := f.ec.File(f.path + ".~tmp")

	err := tmpFile.WriteDirect(ctx, data)
	if err != nil {
		return err
	}
	return tmpFile.Move(ctx, f.path)
}

func (f *file) Move(ctx context.Context, dest string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if f.path == dest {
		return nil
	}

	cmd := []string{"mv", f.path, dest}
	runResult, err := f.tr.RunCommand(ctx, cmd, transport.WithSudo(f.sudo), transport.WithoutStdout())
	if err != nil {
		return err
	}
	if runResult.ExitCode != 0 {
		if strings.Contains(string(runResult.Stderr), "are the same file") {
			return nil
		}
		return transport.FormatRunError(runResult)
	}
	return nil
}

func (f *file) Remove(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	cmd := []string{"rm", f.path}
	runResult, err := f.tr.RunCommand(ctx, cmd, transport.WithSudo(f.sudo), transport.WithoutStdout())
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

// readLink reads a path in filesystem, following symlinks.
// Returns same filename if last part does not exist.
// Returns empty value if parent paths don't exist.
func (f *file) readLink(ctx context.Context) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	// -f means follow symlinks and print same filename for non-existent files
	// -n no newline
	// can't use proper --canonicalize and --no-newline because we need to support busybox version of readlink
	cmd := []string{"readlink", "-f", "-n", f.path}
	runResult, err := f.tr.RunCommand(ctx, cmd, transport.WithSudo(f.sudo))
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

func (f *file) Stat(ctx context.Context) (transport.StatResult, error) {
	if ctx.Err() != nil {
		return transport.StatResult{}, ctx.Err()
	}

	realPath, err := f.readLink(ctx)
	if err != nil {
		return transport.StatResult{}, fmt.Errorf("readlink: %w", err)
	}
	if realPath == "" {
		return transport.StatResult{
			Type:         0,
			Path:         "",
			FileExists:   false,
			ParentExists: false,
		}, nil
	}
	
	// %F : file type
	// %u : numeric user id
	// %g : numeric group id
	format := strings.Join([]string{"%F", "%u", "%g"}, "\n")

	// -c FMT  Use the specified format
	// can't use proper --printf because we need to support busybox version of stat
	cmd := []string{"stat", realPath, "-c", format}
	runResult, err := f.tr.RunCommand(ctx, cmd, transport.WithSudo(f.sudo))
	if err != nil {
		return transport.StatResult{}, fmt.Errorf("stat: %w", err)
	}
	if runResult.ExitCode != 0 {
		if strings.Contains(string(runResult.Stderr), "No such file or directory") {
			return transport.StatResult{
				Type:         0,
				Path:         realPath,
				FileExists:   false,
				ParentExists: true,
			}, nil
		}
		return transport.StatResult{}, transport.FormatRunError(runResult)
	}
	statStdout := strings.TrimSpace(string(runResult.Stdout))
	if statStdout == "" {
		return transport.StatResult{}, fmt.Errorf("stat gave empty result")
	}
	lines := strings.Split(statStdout, "\n")
	if len(lines) != 3 {
		return transport.StatResult{}, fmt.Errorf("stat gave unexpected result: '%s', expected 3 values but got %d values", string(runResult.Stdout), len(lines))
	}
	fileType := lines[0]

	result := transport.StatResult{
		Path:         realPath,
		FileExists:   true,
		ParentExists: true,
		Uid:          lines[1],
		Gid:          lines[2],
	}
	switch fileType {
	case "directory":
		result.Type = transport.FtDirectory
	// case "symbolic link":
	// 	result.Type = transport.FtLink
	// 	linkInfo := strings.SplitN(lines[1], " -> ", 2)
	// 	if len(linkInfo) != 2 {
	// 		return nil, fmt.Errorf("unexpected link format from stat: %s", lines[1])
	// 	}
	// 	linkInfo[0] = strings.Trim(linkInfo[0], "'")
	// 	linkInfo[1] = strings.Trim(linkInfo[1], "'")
	// 	result.Path = filepath.Clean(filepath.Dir(linkInfo[0]) + "/" + linkInfo[1])
	case "block special file":
		result.Type = transport.FtBlock
	case "regular file", "regular empty file":
		result.Type = transport.FtFile
	case "fifo":
		result.Type = transport.FtFifo
	default:
		return transport.StatResult{}, fmt.Errorf("unknown file type: '%s'", fileType)
	}
	return result, nil
}

func (f *file) Chown(ctx context.Context, user string, group string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if user == "" && group == "" {
		return fmt.Errorf("user and group are empty")
	}

	// -L : dereference all symlinks
	cmd := []string{"chown", "-L", fmt.Sprintf("%s:%s", user, group), f.path}
	return transport.CheckedRun(ctx, f.tr, cmd, transport.WithSudo(f.sudo))
}

func (f *file) Chmod(ctx context.Context, mode string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if mode == "" {
		return fmt.Errorf("mode is empty")
	}

	cmd := []string{"chmod", mode, f.path}
	return transport.CheckedRun(ctx, f.tr, cmd, transport.WithSudo(f.sudo))
}
