package nvmet

import (
	"context"
	"fmt"

	"meoe.io/poly-csi/pkg/transport"
)

type KernelConfig struct {
	tr   transport.Transport
	path string
}

func NewKernelConfig(tr transport.Transport, basePath string) KernelConfig {
	return KernelConfig{
		tr:   tr,
		path: basePath,
	}
}

func (s KernelConfig) At(subPath string) KernelConfig {
	return KernelConfig{
		tr:   s.tr,
		path: fmt.Sprintf("%s/%s", s.path, subPath),
	}
}

func (s KernelConfig) CheckExists(ctx context.Context) (exists bool, err error) {
	stat, err := s.tr.Cmds().File(s.path).Stat(ctx)
	if err != nil {
		return false, fmt.Errorf("stat '%s': %w", s.path, err)
	}
	if !stat.ParentExists {
		return false, fmt.Errorf("parent does not exist")
	}
	return stat.FileExists, nil
}

func (s KernelConfig) ListItems(ctx context.Context) ([]string, error) {
	return s.tr.Cmds().Dir(s.path).ListFiles(ctx)
}

func (s KernelConfig) Read(ctx context.Context) (string, error) {
	value, err := s.tr.Cmds().File(s.path).ReadString(ctx)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", s.path, err)
	}
	return value, nil
}

func (s KernelConfig) ReadBool(ctx context.Context) (bool, error) {
	value, err := s.tr.Cmds().File(s.path).ReadString(ctx)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", s.path, err)
	}
	switch value {
	case "0":
		return false, nil
	case "1":
		return true, nil
	default:
		return false, fmt.Errorf("unknown bool state: '%s'", value)
	}
}

func (s KernelConfig) MakeDirectory(ctx context.Context) error {
	err := s.tr.Cmds().Dir(s.path).Create(ctx, false)
	if err != nil {
		return fmt.Errorf("mkdir '%s': %w", s.path, err)
	}
	return nil
}

func (s KernelConfig) Set(ctx context.Context, value string) error {
	if value == "" {
		// kernel configfs treats empty writes as no-op, no point doing them
		return nil
	}
	err := s.tr.SudoCmds().File(s.path).WriteDirect(ctx, []byte(value))
	if err != nil {
		return fmt.Errorf("write '%s' to %s: %w", value, s.path, err)
	}
	return nil
}

func (s KernelConfig) SetAll(ctx context.Context, attributes map[string]string) error {
	for k, v := range attributes {
		err := s.At(k).Set(ctx, v)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s KernelConfig) DeleteFile(ctx context.Context) error {
	err := s.tr.SudoCmds().File(s.path).Remove(ctx)
	if err != nil {
		return fmt.Errorf("rm '%s': %w", s.path, err)
	}
	return nil
}

func (s KernelConfig) DeleteDir(ctx context.Context) error {
	err := s.tr.SudoCmds().Dir(s.path).RemoveSafe(ctx)
	if err != nil {
		return fmt.Errorf("rmdir '%s': %w", s.path, err)
	}
	return nil
}
