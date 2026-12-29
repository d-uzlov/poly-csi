package shrnbdkit

import (
	"context"
	"encoding/json"
	"fmt"

	"meoe.io/poly-csi/pkg/controller/blockshare"
	"meoe.io/poly-csi/pkg/transport"
)

type share struct {
	tr transport.Transport `json:"-"`
	gp globalParams        `json:"-"`

	SharesDirectory string `json:""`
	ConnectPort     int    `json:"connect_port"`
	ExportName      string `json:"export_name"`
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
	if sh.ExportName == "" {
		return fmt.Errorf("missing ExportName")
	}
	if sh.SharesDirectory == "" {
		return fmt.Errorf("missing ExportName")
	}
	// if sh.DevicePath == "" {
	// 	return fmt.Errorf("missing DevicePath")
	// }
	return nil
}

func (sh *share) PrepareShare(ctx context.Context) error {
	return nil
}

func (sh *share) AttachPath(ctx context.Context, fsPath string, index int) error {
	linkPath := sh.SharesDirectory + "/" + sh.ExportName
	return sh.tr.SudoCmds().MakeSymlink(ctx, linkPath, fsPath)
}

func (sh *share) AttachVolume(ctx context.Context, volume any, index int) error {
	return fmt.Errorf("unimplemented")
}

func (sh *share) DeleteShare(ctx context.Context) error {
	linkPath := sh.SharesDirectory + "/" + sh.ExportName
	return sh.tr.SudoCmds().File(linkPath).Remove(ctx)
}
