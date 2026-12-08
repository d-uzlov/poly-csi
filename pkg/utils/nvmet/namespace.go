package nvmet

import (
	"context"
	"encoding/json"
	"fmt"

	"meoe.io/poly-csi/pkg/transport"
)

type Ns struct {
	Nqn        string `json:"nqn"`
	Nsid       string `json:"nsid"`
	DevicePath string `json:"device_path"`
	DeviceUuid string `json:"device_uuid"`
	DeviceGuid string `json:"device_guid"`
	Enabled    bool   `json:"enabled"`
}

func (c Ns) Json() string {
	encoded, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func (c Ns) Validate() error {
	if c.Nqn == "" {
		return fmt.Errorf("nqn is empty")
	}
	if c.Nsid == "" {
		return fmt.Errorf("nsid is empty")
	}
	if c.DevicePath == "" {
		return fmt.Errorf("device_path is empty")
	}
	return nil
}

func CheckNamespaceEquivalent(requested Ns, existing Ns) bool {
	if requested.Nqn != existing.Nqn {
		return false
	}
	if requested.Nsid != existing.Nsid {
		return false
	}
	if requested.DevicePath != existing.DevicePath {
		return false
	}
	if requested.DeviceUuid != "" && requested.DeviceUuid != existing.DeviceUuid {
		return false
	}
	if requested.DeviceGuid != "" && requested.DeviceGuid != existing.DeviceGuid {
		return false
	}
	return true
}

type NsSnippets struct {
	tr        transport.Transport
	subsysNqn string
	nsid      string
	conf      KernelConfig
}

func (s NsSnippets) Read(ctx context.Context) (*Ns, error) {
	exists, err := s.conf.CheckExists(ctx)
	if err != nil {
		return nil, fmt.Errorf("CheckExists: %w", err)
	}
	if !exists {
		return nil, nil
	}

	devicePath, err := s.conf.At("device_path").Read(ctx)
	if err != nil {
		return nil, err
	}

	deviceUuid, err := s.conf.At("device_uuid").Read(ctx)
	if err != nil {
		return nil, err
	}

	deviceGuid, err := s.conf.At("device_nguid").Read(ctx)
	if err != nil {
		return nil, err
	}

	enabled, err := s.conf.At("enable").ReadBool(ctx)
	if err != nil {
		return nil, err
	}

	return &Ns{
		Nqn:        s.subsysNqn,
		Nsid:       s.nsid,
		DevicePath: devicePath,
		DeviceUuid: deviceUuid,
		DeviceGuid: deviceGuid,
		Enabled:    enabled,
	}, nil
}

func (s NsSnippets) SetEnabled(ctx context.Context, value bool) error {
	enable := "0"
	if value {
		enable = "1"
	}
	return s.conf.At("enable").Set(ctx, enable)
}

func (s NsSnippets) Configure(ctx context.Context, c Ns) (err error) {
	err = c.Validate()
	if err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	err = s.conf.MakeDirectory(ctx)
	if err != nil {
		return err
	}

	err = s.conf.SetAll(ctx, map[string]string{
		"device_path":  c.DevicePath,
		"device_uuid":  c.DeviceUuid,
		"device_nguid": c.DeviceGuid,
	})
	if err != nil {
		return fmt.Errorf("set attributes: %w", err)
	}
	err = s.SetEnabled(ctx, c.Enabled)
	if err != nil {
		return err
	}
	return nil
}

func (s NsSnippets) Delete(ctx context.Context) error {
	return s.conf.DeleteDir(ctx)
}
