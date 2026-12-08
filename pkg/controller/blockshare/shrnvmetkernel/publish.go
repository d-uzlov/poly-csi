package shrnvmetkernel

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
	if !testReady(ctx, sh.tr) {
		return nil, fmt.Errorf("nvmet is not ready")
	}

	snip := nvmet.NewSnippets(sh.tr)

	hostNqn := sh.Nqn + ":" + req.NodeName
	hostId := uuid.NewSHA1(uuid.Max, []byte(hostNqn)).String()

	err := snip.Host(hostNqn).ConfigureHost(ctx, nvmet.Host{
		Nqn: hostNqn,
	})
	if err != nil {
		return nil, fmt.Errorf("configure host: %w", err)
	}
	err = snip.Subsys(sh.Nqn).AllowHost(ctx, hostNqn)
	if err != nil {
		return nil, fmt.Errorf("allow host: %w", err)
	}

	err = saveState(ctx, sh.tr)
	if err != nil {
		return nil, fmt.Errorf("nvmet_save: %w", err)
	}

	pc := blockspec.NvmeShare{
		TargetNqn:     sh.Nqn,
		HostNqn:       hostNqn,
		HostId:        hostId,
		AuthType:      blockspec.NvmeAuthNqn,
		ConnectPort:   sh.Port,
		TransportType: sh.Transport,
		ServerAddress: req.AddressList,
	}

	return &blockshare.PublishContext{
		Protocol: pc,
		LocalData: &publishData{
			HostNqn: hostNqn,
		},
	}, nil
}

func (sh *share) Unpublish(ctx context.Context, serialized json.RawMessage) error {
	if !testReady(ctx, sh.tr) {
		return fmt.Errorf("nvmet is not ready")
	}
	pd, err := parsePublishData(serialized)
	if err != nil {
		return fmt.Errorf("parse publish data: %w", err)
	}

	snip := nvmet.NewSnippets(sh.tr)

	err = snip.Subsys(sh.Nqn).DisallowHost(ctx, pd.HostNqn)
	if err != nil {
		return fmt.Errorf("disallow host: %w", err)
	}

	err = saveState(ctx, sh.tr)
	if err != nil {
		return fmt.Errorf("nvmet_save: %w", err)
	}

	return nil
}

func (sh *share) UnpublishAll(ctx context.Context) error {
	return fmt.Errorf("UnpublishAll is not implemented")
}
