package nvmet

import (
	"context"
	"fmt"
	"strconv"

	"meoe.io/poly-csi/pkg/transport"
)

type Port struct {
	// name must be a valid integer, but it's stored as string for convenience
	Name          string `json:"name"`
	AddressFamily string `json:"address_family"`
	ListenAddr    string `json:"listen_addr"`
	ListenPort    int    `json:"listen_port"`
	TransportType string `json:"transport_type"`
}

func (c Port) Validate() error {
	if c.Name == "" {
		return fmt.Errorf("name is empty")
	}
	if c.AddressFamily == "" {
		return fmt.Errorf("address_family is empty")
	}
	if c.ListenAddr == "" {
		return fmt.Errorf("listen_addr is empty")
	}
	if c.ListenPort == 0 {
		return fmt.Errorf("listen_port is empty")
	}
	if c.TransportType == "" {
		return fmt.Errorf("transport_type is empty")
	}
	return nil
}

func (s Snippets) ListPorts(ctx context.Context) ([]string, error) {
	return s.conf.At("ports").ListItems(ctx)
}

type PortSnippets struct {
	tr   transport.Transport
	name  string
	conf KernelConfig
}

func (s Snippets) Port(name string) *PortSnippets {
	return &PortSnippets{
		tr:   s.tr,
		name: name,
		conf: s.conf.At("ports").At(name),
	}
}

func (s PortSnippets) Read(ctx context.Context) (*Port, error) {
	exists, err := s.conf.CheckExists(ctx)
	if err != nil {
		return nil, fmt.Errorf("CheckExists: %w", err)
	}
	if !exists {
		return nil, nil
	}

	addrFam, err := s.conf.At("addr_adrfam").Read(ctx)
	if err != nil {
		return nil, err
	}
	listenAddr, err := s.conf.At("addr_traddr").Read(ctx)
	if err != nil {
		return nil, err
	}
	listenPortRaw, err := s.conf.At("addr_trsvcid").Read(ctx)
	if err != nil {
		return nil, err
	}
	transportType, err := s.conf.At("addr_trtype").Read(ctx)
	if err != nil {
		return nil, err
	}

	listenPort, err := strconv.Atoi(string(listenPortRaw))
	if err != nil {
		return nil, fmt.Errorf("parse port '%s' as int: %w", listenPortRaw, err)
	}

	return &Port{
		Name:          s.name,
		AddressFamily: addrFam,
		ListenAddr:    listenAddr,
		ListenPort:    listenPort,
		TransportType: transportType,
	}, nil
}

func (s PortSnippets) ConfigurePort(ctx context.Context, c Port) error {
	err := c.Validate()
	if err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	err = s.conf.MakeDirectory(ctx)
	if err != nil {
		return err
	}
	err = s.conf.SetAll(ctx, map[string]string{
		"addr_adrfam":  c.AddressFamily,
		"addr_traddr":  c.ListenAddr,
		"addr_trsvcid": strconv.FormatInt(int64(c.ListenPort), 10),
		"addr_trtype":  c.TransportType,
	})
	if err != nil {
		return fmt.Errorf("set attributes: %w", err)
	}

	return nil
}

func (s PortSnippets) Delete(ctx context.Context) error {
	return s.conf.DeleteDir(ctx)
}

func (s PortSnippets) ListSubsystems(ctx context.Context) ([]string, error) {
	return s.conf.At("subsystems").ListItems(ctx)
}

func (s PortSnippets) AttachSubsys(ctx context.Context, subsysNqn string) error {
	path := fmt.Sprintf("/sys/kernel/config/nvmet/subsystems/%s", subsysNqn)
	link := fmt.Sprintf("/sys/kernel/config/nvmet/ports/%s/subsystems/%s", s.name, subsysNqn)
	err := transport.EnsureSymlink(ctx, s.tr, link, path)
	if err != nil {
		return err
	}
	return nil
}

func (s PortSnippets) DetachSubsys(ctx context.Context, subsysNqn string) error {
	return s.conf.At("subsystems").At(subsysNqn).DeleteFile(ctx)
}
