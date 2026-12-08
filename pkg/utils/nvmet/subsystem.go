package nvmet

import (
	"context"
	"encoding/json"
	"fmt"

	"meoe.io/poly-csi/pkg/transport"
)

type Subsys struct {
	Nqn          string `json:"nqn"`
	Model        string `json:"model"`
	Serial       string `json:"serial"`
	AllowAnyHost bool   `json:"allow_any_host"`
}

func (c Subsys) Validate() error {
	if c.Nqn == "" {
		return fmt.Errorf("nqn is empty")
	}
	return nil
}

func (c Subsys) Json() string {
	encoded, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

// Returns true when subsystems are equivalent.
// Ignores Model and Serial if they are empty in requested.
func CheckSubsystemsEquivalent(requested Subsys, existing Subsys) bool {
	if requested.Nqn != existing.Nqn {
		return false
	}
	if requested.AllowAnyHost != existing.AllowAnyHost {
		return false
	}
	if requested.Model != "" && requested.Model != existing.Model {
		return false
	}
	if requested.Serial != "" && requested.Serial != existing.Serial {
		return false
	}
	return true
}

type SubsysSnippets struct {
	tr   transport.Transport
	nqn  string
	conf KernelConfig
}

func (s Snippets) ListSubsys(ctx context.Context) ([]string, error) {
	return s.conf.At("subsystems").ListItems(ctx)
}

func (s Snippets) Subsys(subsysNqn string) *SubsysSnippets {
	return &SubsysSnippets{
		tr:   s.tr,
		nqn:  subsysNqn,
		conf: s.conf.At("subsystems").At(subsysNqn),
	}
}

func (s SubsysSnippets) Read(ctx context.Context) (*Subsys, error) {
	exists, err := s.conf.CheckExists(ctx)
	if err != nil {
		return nil, fmt.Errorf("CheckExists: %w", err)
	}
	if !exists {
		return nil, nil
	}

	model, err := s.conf.At("attr_model").Read(ctx)
	if err != nil {
		return nil, err
	}
	serial, err := s.conf.At("attr_serial").Read(ctx)
	if err != nil {
		return nil, err
	}
	allowAnyHostRaw, err := s.conf.At("attr_allow_any_host").Read(ctx)
	if err != nil {
		return nil, err
	}

	allowAnyHost := false
	if allowAnyHostRaw == "1" {
		allowAnyHost = true
	}

	return &Subsys{
		Nqn:          s.nqn,
		Model:        model,
		Serial:       serial,
		AllowAnyHost: allowAnyHost,
	}, nil
}

func (s SubsysSnippets) Configure(ctx context.Context, c Subsys) error {
	if s.nqn != c.Nqn {
		return fmt.Errorf("nqn mismatch: '%s' != '%s'", s.nqn, c.Nqn)
	}

	err := c.Validate()
	if err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	err = s.conf.MakeDirectory(ctx)
	if err != nil {
		return err
	}
	allowAnyHost := "0"
	if c.AllowAnyHost {
		allowAnyHost = "1"
	}

	err = s.conf.At("attr_allow_any_host").Set(ctx, allowAnyHost)
	if err != nil {
		return err
	}
	err = s.conf.At("attr_model").Set(ctx, c.Model)
	if err != nil {
		return err
	}
	err = s.conf.At("attr_serial").Set(ctx, c.Serial)
	if err != nil {
		return err
	}
	return nil
}

func (s SubsysSnippets) ListAttachedHosts(ctx context.Context) ([]string, error) {
	return s.conf.At("allowed_hosts").ListItems(ctx)
}

func (s SubsysSnippets) AllowHost(ctx context.Context, hostNqn string) error {
	path := fmt.Sprintf("/sys/kernel/config/nvmet/hosts/%s", hostNqn)
	link := fmt.Sprintf("/sys/kernel/config/nvmet/subsystems/%s/allowed_hosts/%s", s.nqn, hostNqn)
	err := transport.EnsureSymlink(ctx, s.tr, link, path)
	if err != nil {
		return err
	}
	return nil
}

func (s SubsysSnippets) DisallowHost(ctx context.Context, hostNqn string) error {
	return s.conf.At("allowed_hosts").At(hostNqn).DeleteFile(ctx)
}

func (s SubsysSnippets) ListNamespaces(ctx context.Context) ([]string, error) {
	return s.conf.At("namespaces").ListItems(ctx)
}

func (s SubsysSnippets) Namespace(nsid string) NsSnippets {
	return NsSnippets{
		tr:        s.tr,
		subsysNqn: s.nqn,
		nsid:      nsid,
		conf:      s.conf.At("namespaces").At(nsid),
	}
}

func (s SubsysSnippets) Delete(ctx context.Context) error {
	return s.conf.DeleteDir(ctx)
}
