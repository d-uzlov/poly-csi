package nvmet

import (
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

func (s Snippets) ListHosts() ([]string, error) {
	path := "/sys/kernel/config/nvmet/hosts"
	return s.tr.Cmds().Dir(path).ListFiles(s.ctx)
}

func (s Snippets) ListHostAttachments(subsysNqn string) ([]string, error) {
	path := fmt.Sprintf("/sys/kernel/config/nvmet/subsystems/%s/allowed_hosts", subsysNqn)
	return s.tr.Cmds().Dir(path).ListFiles(s.ctx)
}

func (s Snippets) ReadHost(hostNqn string) (*Host, error) {
	cmds := s.tr.Cmds()

	path := fmt.Sprintf("/sys/kernel/config/nvmet/hosts/%s", hostNqn)
	stat, err := cmds.File(path).Stat(s.ctx)
	if err != nil {
		return nil, fmt.Errorf("stat '%s': %w", path, err)
	}
	if !stat.ParentExists {
		return nil, fmt.Errorf("folder /sys/kernel/config/nvmet/hosts does not exist")
	}
	if !stat.FileExists {
		// host does not exist in nvmet
		return nil, nil
	}

	// debian 12 linux 6.1 doesn't seem to have DH-CHAP enabled by default
	// debian 13 linux 6.12 and debian 13 linux 6.16 both have this on by default
	attrPath := fmt.Sprintf("%s/dhchap_key", path)
	stat, err = cmds.File(attrPath).Stat(s.ctx)
	if err != nil {
		return nil, fmt.Errorf("stat '%s': %w", attrPath, err)
	}
	if !stat.FileExists {
		// this server does not support auth
		return &Host{
			Nqn:      hostNqn,
			NeedAuth: false,
		}, nil
	}

	attrPath = fmt.Sprintf("%s/dhchap_key", path)
	dhChapKey, err := cmds.File(attrPath).ReadString(s.ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", attrPath, err)
	}
	attrPath = fmt.Sprintf("%s/dhchap_ctrl_key", path)
	dhChapControllerKey, err := cmds.File(attrPath).ReadString(s.ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", attrPath, err)
	}
	attrPath = fmt.Sprintf("%s/dhchap_hash", path)
	hashType, err := cmds.File(attrPath).ReadString(s.ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", attrPath, err)
	}
	attrPath = fmt.Sprintf("%s/dhchap_dhgroup", path)
	dhGroup, err := cmds.File(attrPath).ReadString(s.ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", attrPath, err)
	}
	if dhGroup == "null" {
		dhGroup = ""
	}

	needAuth := false
	if dhChapKey != "" {
		needAuth = true
	}

	return &Host{
		Nqn:           hostNqn,
		NeedAuth:      needAuth,
		HostKey:       dhChapKey,
		ControllerKey: dhChapControllerKey,
		HashType:      hashType,
		DhGroup:       dhGroup,
	}, nil
}

func (s Snippets) ConfigureHost(c Host) error {
	err := c.Validate()
	if err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	path := fmt.Sprintf("/sys/kernel/config/nvmet/hosts/%s", c.Nqn)
	err = s.tr.SudoCmds().Dir(path).Create(s.ctx, false)
	if err != nil {
		return fmt.Errorf("mkdir %s: %w", path, err)
	}
	if !c.NeedAuth {
		return nil
	}

	// debian 12 linux 6.1 doesn't seem to have DH-CHAP enabled by default
	// debian 13 linux 6.12 and debian 13 linux 6.16 both have this on by default
	attrPath := fmt.Sprintf("%s/dhchap_key", path)
	stat, err := s.tr.Cmds().File(attrPath).Stat(s.ctx)
	if err != nil {
		return fmt.Errorf("stat '%s': %w", attrPath, err)
	}
	if !stat.FileExists {
		return fmt.Errorf("kernel does not support DH-CHAP: missing file %s", attrPath)
	}

	err = s.WriteAttributes(path, map[string]string{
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

func (s Snippets) AllowHost(subsysNqn string, hostNqn string) error {
	path := fmt.Sprintf("/sys/kernel/config/nvmet/hosts/%s", hostNqn)
	link := fmt.Sprintf("/sys/kernel/config/nvmet/subsystems/%s/allowed_hosts/%s", subsysNqn, hostNqn)
	err := transport.EnsureSymlink(s.ctx, s.tr, link, path)
	if err != nil {
		return err
	}
	return nil
}

func (s Snippets) DisallowHost(subsysNqn string, hostNqn string) error {
	subsysHostLink := fmt.Sprintf("/sys/kernel/config/nvmet/subsystems/%s/allowed_hosts/%s", subsysNqn, hostNqn)
	err := s.tr.SudoCmds().File(subsysHostLink).Remove(s.ctx)
	if err != nil {
		return fmt.Errorf("rm '%s': %w", subsysHostLink, err)
	}
	return nil
}

func (s Snippets) DeleteHost(hostNqn string) error {
	path := fmt.Sprintf("/sys/kernel/config/nvmet/hosts/%s", hostNqn)
	err := s.tr.SudoCmds().Dir(path).RemoveSafe(s.ctx)
	if err != nil {
		return fmt.Errorf("rmdir '%s': %w", path, err)
	}
	return nil
}
