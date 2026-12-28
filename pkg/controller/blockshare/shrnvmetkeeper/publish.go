package shrnvmetkeeper

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"meoe.io/poly-csi/pkg/api/blockspec"
	"meoe.io/poly-csi/pkg/controller/blockshare"
	"meoe.io/poly-csi/pkg/utils/nvmet"
)

type publishData struct {
	HostNqn string `json:"host_nqn"`
}

func (d *publishData) Serialize() (string, error) {
	err := d.validate()
	if err != nil {
		return "", err
	}

	encoded, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func (d publishData) validate() error {
	if d.HostNqn == "" {
		return fmt.Errorf("missing host_nqn")
	}
	return nil
}

func parsePublishData(serialized json.RawMessage) (publishData, error) {
	var result publishData
	err := json.Unmarshal([]byte(serialized), &result)
	if err != nil {
		return result, err
	}
	err = result.validate()
	if err != nil {
		return result, err
	}
	return result, nil
}

func (sh *share) Publish(ctx context.Context, req blockshare.PublishRequest) (*blockshare.PublishContext, error) {
	snip := NewSnippets(sh.tr)

	hostNqn := sh.Nqn + ":" + req.NodeName
	hostId := uuid.NewSHA1(uuid.Max, []byte(hostNqn)).String()

	pc := blockspec.NvmeShare{
		TargetNqn:     sh.Nqn,
		HostNqn:       hostNqn,
		HostId:        hostId,
		ConnectPort:   sh.TcpPort,
		TransportType: sh.Transport,
		ServerAddress: req.AddressList,
	}

	switch sh.AuthType {
	case authTypeNone:
		pc.AuthType = ""
	case authTypeNqn:
		pc.AuthType = blockspec.NvmeAuthNqn

		err := snip.HostCreateFree(ctx, hostNqn)
		if err != nil {
			return nil, fmt.Errorf("host create: %w", err)
		}
	case authTypeChapProvision:
		pc.AuthType = blockspec.NvmeAuthDhChap

		if sh.Secret == nil {
			panic("sh.Secret == nil")
		}

		hostKey := nvmet.GenerateSha256(sh.Secret, hostNqn+":host_key")
		controllerKey := nvmet.GenerateSha256(sh.Secret, hostNqn+":controller_key")

		host := nvmet.Host{
			Nqn:           hostNqn,
			NeedAuth:      true,
			HostKey:       hostKey,
			ControllerKey: controllerKey,
			HashType:      nvmet.HashTypeHmacSha256,
			DhGroup:       nvmet.DhGroup2048,
		}

		err := snip.HostCreateWithAuth(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("host create: %w", err)
		}
		pc.HostKey = host.HostKey
		pc.ControllerKey = host.ControllerKey
	}

	err := snip.SubsysAllow(ctx, sh.Nqn, hostNqn)
	if err != nil {
		return nil, fmt.Errorf("subsys allow: %w", err)
	}

	return &blockshare.PublishContext{
		Protocol: pc,
		LocalData: &publishData{
			HostNqn: hostNqn,
		},
	}, nil
}

func (sh *share) Unpublish(ctx context.Context, serialized json.RawMessage) error {
	snip := NewSnippets(sh.tr)

	pd, err := parsePublishData(serialized)
	if err != nil {
		return fmt.Errorf("parse publish data: %w", err)
	}

	err = snip.SubsysDisallow(ctx, sh.Nqn, pd.HostNqn)
	if err != nil {
		return fmt.Errorf("subsys disallow: %w", err)
	}

	err = snip.HostDelete(ctx, pd.HostNqn)
	if err != nil {
		return fmt.Errorf("delete host: %w", err)
	}

	return nil
}

func (sh *share) UnpublishAll(ctx context.Context) error {
	return fmt.Errorf("UnpublishAll is not implemented")
}
