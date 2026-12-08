package shrnvmetkernel

import (
	"context"
	"encoding/json"
	"fmt"

	"meoe.io/poly-csi/pkg/controller/blockshare"
	"meoe.io/poly-csi/pkg/transport"
	"meoe.io/poly-csi/pkg/utils/nvmet"
)

type share struct {
	tr transport.Transport

	// FsPath    string `json:"fs_path"`
	Nqn       string `json:"nqn"`
	Port      int    `json:"port"`
	Transport string `json:"transport"`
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
	return nil
}

func (sh *share) PrepareShare(ctx context.Context) error {
	if !testReady(ctx, sh.tr) {
		return fmt.Errorf("nvmet is not ready")
	}
	snip := nvmet.NewSnippets(sh.tr)

	err := snip.Subsys(sh.Nqn).Configure(ctx, nvmet.Subsys{
		Nqn:          sh.Nqn,
		AllowAnyHost: false,
	})
	if err != nil {
		return fmt.Errorf("configure subsystem: %w", err)
	}
	err = snip.Port("1").AttachSubsys(ctx, sh.Nqn)
	if err != nil {
		return fmt.Errorf("attach port: %w", err)
	}
	return nil
}

func (sh *share) AttachPath(ctx context.Context, fsPath string, index int) error {
	snip := nvmet.NewSnippets(sh.tr)

	nsid := fmt.Sprintf("%d", index+1)
	err := snip.Subsys(sh.Nqn).Namespace(nsid).Configure(ctx, nvmet.Ns{
		Nqn:        sh.Nqn,
		Nsid:       nsid,
		DevicePath: fsPath,
		Enabled:    true,
	})
	if err != nil {
		return fmt.Errorf("configure namespace: %w", err)
	}
	err = saveState(ctx, sh.tr)
	if err != nil {
		return fmt.Errorf("nvmet_save: %w", err)
	}
	return nil
}

func (sh *share) AttachVolume(ctx context.Context, volume any, index int) error {
	return fmt.Errorf("unimplemented")
}

func (sh *share) DeleteShare(ctx context.Context) error {
	if !testReady(ctx, sh.tr) {
		return fmt.Errorf("nvmet is not ready")
	}

	snip := nvmet.NewSnippets(sh.tr)

	err := snip.Port("1").DetachSubsys(ctx, sh.Nqn)
	if err != nil {
		return fmt.Errorf("detach port: %w", err)
	}
	err = snip.Subsys(sh.Nqn).Namespace("1").Delete(ctx)
	if err != nil {
		return fmt.Errorf("delete namespace: %w", err)
	}
	err = snip.Subsys(sh.Nqn).Delete(ctx)
	if err != nil {
		return fmt.Errorf("delete subsys: %w", err)
	}

	err = saveState(ctx, sh.tr)
	if err != nil {
		return fmt.Errorf("nvmet_save: %w", err)
	}

	return nil
}
