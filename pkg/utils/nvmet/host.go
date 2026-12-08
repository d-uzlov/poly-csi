package nvmet

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"meoe.io/poly-csi/pkg/transport"
)

type Host struct {
	Nqn           string `json:"nqn"`
	NeedAuth      bool   `json:"need_auth"`
	HostKey       string `json:"host_key"`
	ControllerKey string `json:"controller_key"`
	HashType      string `json:"hash_type"`
	DhGroup       string `json:"dh_group"`
}

const (
	HashTypeHmacSha256 = "hmac(sha256)"
	HashTypeHmacSha384 = "hmac(sha384)"
	HashTypeHmacSha512 = "hmac(sha512)"

	DhGroupEmpty = "0"
	DhGroup2048  = "ffdhe2048"
	DhGroup3072  = "ffdhe3072"
	DhGroup4096  = "ffdhe4096"
	DhGroup6144  = "ffdhe6144"
	DhGroup8192  = "ffdhe8192"
)

func (c Host) Json() string {
	encoded, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func (c Host) IsEqual(other Host) bool {
	if c.Nqn != other.Nqn {
		return false
	}
	if c.NeedAuth != other.NeedAuth {
		return false
	}
	if !c.NeedAuth && !other.NeedAuth {
		return true
	}
	// rest of the fields can be compared literally
	return c == other
}

func (c Host) Validate() error {
	if c.Nqn == "" {
		return fmt.Errorf("nqn is empty")
	}
	if c.Nqn != strings.TrimSpace(c.Nqn) {
		return fmt.Errorf("nqn has spaces")
	}
	if c.NeedAuth {
		if c.HostKey == "" {
			return fmt.Errorf("host_key is empty")
		}
		if c.HostKey != strings.TrimSpace(c.HostKey) {
			return fmt.Errorf("host_key has spaces")
		}
		if c.ControllerKey == "" {
			return fmt.Errorf("controller_key is empty")
		}
		if c.ControllerKey != strings.TrimSpace(c.ControllerKey) {
			return fmt.Errorf("controller_key has spaces")
		}
		if c.HashType == "" {
			return fmt.Errorf("hash_type is empty")
		}
		if c.DhGroup == "" {
			return fmt.Errorf("dh_group is empty")
		}
	}
	return nil
}

type HostSnippets struct {
	tr   transport.Transport
	nqn  string
	conf KernelConfig
}

func (s Snippets) ListHosts(ctx context.Context) ([]string, error) {
	return s.conf.At("hosts").ListItems(ctx)
}

func (s Snippets) Host(hostNqn string) *HostSnippets {
	return &HostSnippets{
		tr:   s.tr,
		nqn:  hostNqn,
		conf: s.conf.At("hosts").At(hostNqn),
	}
}

func (s HostSnippets) CheckDhchap(ctx context.Context) (hasSupport bool, err error) {
	// debian 12 linux 6.1 doesn't seem to have DH-CHAP enabled by default
	// debian 13 linux 6.12 and debian 13 linux 6.16 both have this on by default
	return s.conf.At("dhchap_key").CheckExists(ctx)
}

func (s HostSnippets) Read(ctx context.Context) (*Host, error) {
	exists, err := s.conf.CheckExists(ctx)
	if err != nil {
		return nil, fmt.Errorf("CheckExists: %w", err)
	}
	if !exists {
		return nil, nil
	}

	hasDhchap, err := s.CheckDhchap(ctx)
	if err != nil {
		return nil, err
	}
	if !hasDhchap {
		// this server does not support host auth
		return &Host{
			Nqn:      s.nqn,
			NeedAuth: false,
		}, nil
	}

	dhChapKey, err := s.conf.At("dhchap_key").Read(ctx)
	if err != nil {
		return nil, err
	}
	dhChapControllerKey, err := s.conf.At("dhchap_ctrl_key").Read(ctx)
	if err != nil {
		return nil, err
	}
	hashType, err := s.conf.At("dhchap_hash").Read(ctx)
	if err != nil {
		return nil, err
	}
	dhGroup, err := s.conf.At("dhchap_dhgroup").Read(ctx)
	if err != nil {
		return nil, err
	}
	if dhGroup == "null" {
		dhGroup = ""
	}

	needAuth := false
	if dhChapKey != "" {
		needAuth = true
	}

	return &Host{
		Nqn:           s.nqn,
		NeedAuth:      needAuth,
		HostKey:       dhChapKey,
		ControllerKey: dhChapControllerKey,
		HashType:      hashType,
		DhGroup:       dhGroup,
	}, nil
}

func (s HostSnippets) ConfigureHost(ctx context.Context, c Host) error {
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
	if !c.NeedAuth {
		return nil
	}

	hasDhchap, err := s.CheckDhchap(ctx)
	if err != nil {
		return err
	}
	if !hasDhchap {
		return fmt.Errorf("kernel does not support DH-CHAP")
	}

	err = s.conf.SetAll(ctx, map[string]string{
		"dhchap_key":      c.HostKey,
		"dhchap_ctrl_key": c.ControllerKey,
		"dhchap_hash":     c.HashType,
		"dhchap_dhgroup":  c.DhGroup,
	})
	if err != nil {
		return fmt.Errorf("set attributes: %w", err)
	}

	return nil
}

func (s HostSnippets) Delete(ctx context.Context) error {
	return s.conf.DeleteDir(ctx)
}
