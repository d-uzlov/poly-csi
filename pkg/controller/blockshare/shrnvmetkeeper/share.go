package shrnvmetkeeper

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"

	"meoe.io/poly-csi/pkg/controller/blockshare"
	"meoe.io/poly-csi/pkg/transport"
	"meoe.io/poly-csi/pkg/utils/nvmet"
)

type share struct {
	tr transport.Transport `json:"-"`

	Nqn          string `json:"nqn"`
	TcpPort      int    `json:"tcp_port"`
	NvmePortName string `json:"nvme_port_name"`
	Transport    string `json:"transport"`
	AuthType     string `json:"auth_type"`
	Secret       []byte `json:"secret"`
}

var _ blockshare.Share = &share{}

func parseShare(data json.RawMessage) (*share, error) {
	var result share
	err := json.Unmarshal([]byte(data), &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (sh *share) Serialize() (json.RawMessage, error) {
	return json.Marshal(sh)
}

func (sh *share) Validate() error {
	if sh.tr == nil {
		return fmt.Errorf("transport is nil")
	}
	if sh.Nqn == "" {
		return fmt.Errorf("missing nqn")
	}
	if sh.Transport == "" {
		return fmt.Errorf("missing transport")
	}
	if sh.AuthType == "" {
		return fmt.Errorf("missing auth_type")
	}
	return nil
}

func (sh *share) PrepareShare(ctx context.Context) error {
	allowAnyHost := false
	if sh.AuthType == authTypeNone {
		allowAnyHost = true
	}

	sh.Secret = make([]byte, 32)
	_, err := rand.Read(sh.Secret)
	if err != nil {
		return err
	}

	snip := NewSnippets(sh.tr)

	err = snip.SubsysCreate(ctx, nvmet.Subsys{
		Nqn:          sh.Nqn,
		AllowAnyHost: allowAnyHost,
	})
	if err != nil {
		return fmt.Errorf("subsys create: %w", err)
	}

	err = snip.SubsysPublish(ctx, sh.Nqn, sh.NvmePortName)
	if err != nil {
		return fmt.Errorf("subsys publish: %w", err)
	}

	return nil
}

func (sh *share) AttachPath(ctx context.Context, fsPath string, index int) error {
	snip := NewSnippets(sh.tr)

	err := snip.SubsysAddNs(ctx, nvmet.Ns{
		Nqn:        sh.Nqn,
		Nsid:       fmt.Sprintf("%d", index+1),
		DevicePath: fsPath,
		Enabled:    true,
	})
	if err != nil {
		return fmt.Errorf("create namespace: %w", err)
	}

	return nil
}

func (sh *share) AttachVolume(ctx context.Context, volume any, index int) error {
	return fmt.Errorf("unimplemented")
}

func (sh *share) DeleteShare(ctx context.Context) error {
	snip := NewSnippets(sh.tr)

	err := snip.SubsysUnpublish(ctx, sh.Nqn, sh.NvmePortName)
	if err != nil {
		return fmt.Errorf("subsys unpublish: %w", err)
	}

	err = snip.SubsysDelete(ctx, sh.Nqn)
	if err != nil {
		return fmt.Errorf("subsys delete: %w", err)
	}

	return nil
}
