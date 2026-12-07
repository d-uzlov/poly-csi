package dispatcher

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"meoe.io/poly-csi/pkg/api/publishcontext"
	"meoe.io/poly-csi/pkg/api/volumecontext"
	"meoe.io/poly-csi/pkg/controller/blockshare"
	"meoe.io/poly-csi/pkg/controller/blockshare/blkshrfactory"
	"meoe.io/poly-csi/pkg/controller/blockvolume"
	"meoe.io/poly-csi/pkg/controller/blockvolume/blkvolfactory"
	"meoe.io/poly-csi/pkg/controller/voldbwrapper"
	"meoe.io/poly-csi/pkg/logs"
	"meoe.io/poly-csi/pkg/node/filecon"
	"meoe.io/poly-csi/pkg/node/filecon/fsfactory"
	"meoe.io/poly-csi/pkg/utils/serialmaps"
)

type DispatchBlockFs struct {
	conf    *DispatcherConf
	dbSrv   *parsedServer
	dbEntry voldbwrapper.Wrapper

	rawName string
	uuid    string

	idHelper IdHelper
	parser   *serialmaps.Parser

	serverName string

	FsType string
	FsMeta filecon.Metadata

	blockParams DispatchBlockParams

	// block_name -> info
	Volumes map[string]BlockInfo
	// node_name -> block_name -> info
	nodes map[string]map[string]BlockNodeData
}

type DispatchBlockParams struct {
	ServerName        string `map:"server" validate:"required" json:"serverName"`
	StorageIdTemplate string `map:"storage.id" json:"storageIdTemplate"`
	StorageType       string `map:"storage.type" validate:"required" json:"storageType"`
	ShareType         string `map:"share.type" json:"shareType"`
	ShareIdTemplate   string `map:"share.id" json:"shareIdTemplate"`
	AddressNames      string `map:"address" validate:"required" json:"addressNames"`
	ConnectorId       string `map:"connector.id" validate:"required" json:"connectorId"`
	BlockPreset       string `map:"connector.preset" json:"blockPreset"`
	CgroupPreset      string `map:"cgroupPreset" json:"cgroupPreset"`
}

var _ VolumeDriver = &DispatchBlockFs{}

type BlockInfo struct {
	Req            filecon.BlockDeviceRequirement
	srv            *parsedServer
	storageManager blockvolume.Manager
	storageHandle  blockvolume.Volume
	p              DispatchBlockParams
	primaryShare   string
	shares         map[string]BlockShare
}

type BlockShare struct {
	manager blockshare.Manager
	handle  blockshare.Share
	p       DispatchBlockParams
	addrOpt []AddressOption
}

type BlockNodeData struct {
	ActiveShare string          `json:"activeShare"`
	PublishData json.RawMessage `json:"publishData"`
}

func NewDispatchBlockFs(conf *DispatcherConf, uuid string) VolumeDriver {
	return &DispatchBlockFs{
		conf:  conf,
		uuid:  uuid,
		Volumes: map[string]BlockInfo{},
	}
}

func (df *DispatchBlockFs) makeEntryId() string {
	return fmt.Sprintf("block-vol-%s", df.rawName)
}

func (df *DispatchBlockFs) MakeVolumeId() string {
	return createVolumeId(df.dbSrv.Conf.StableId, df.makeEntryId())
}

func (df *DispatchBlockFs) ParseRequest(req *csi.CreateVolumeRequest, parser *serialmaps.Parser) error {
	df.rawName = req.Name
	df.parser = parser
	df.idHelper = NewIdHelper(req.Name, req.Parameters)
	df.serverName = parser.WithPrefix(dispatchPrefix).Take("server")
	df.FsType = parser.Take("fs.type")
	df.nodes = map[string]map[string]BlockNodeData{}

	fsInfo, err := fsfactory.GetByType(df.FsType)
	if err != nil {
		return fmt.Errorf("get metadata for filesystem '%s': %w", df.FsType, err)
	}

	err = parser.WithPrefix("block").Parse(&df.blockParams)
	if err != nil {
		return fmt.Errorf("parse block params: %w", err)
	}

	if fsInfo.Meta == nil {
		return fmt.Errorf("fsInfo.Meta == nil")
	}

	df.FsMeta = fsInfo.Meta()
	err = df.FsMeta.Configure(req.CapacityRange.RequiredBytes, df.parser)
	if err != nil {
		return fmt.Errorf("configure fs: %w", err)
	}

	for k, v := range df.FsMeta.RequestBlockDevices() {
		prefix := "block." + k
		params := df.blockParams
		err = parser.WithPrefix("block").WithPrefix(k).Parse(&params)
		if err != nil {
			return fmt.Errorf("block '%s': parse params: %w", prefix, err)
		}
		shares := map[string]BlockShare{}
		shares[params.ShareType] = BlockShare{
			p: params,
		}
		df.Volumes[k] = BlockInfo{
			Req:          v,
			p:            params,
			primaryShare: params.ShareType,
			shares:       shares,
		}
	}

	return nil
}

func (df *DispatchBlockFs) InitHandles() error {
	df.dbSrv = df.conf.FindServerByName(df.serverName)
	if df.dbSrv == nil {
		return fmt.Errorf("server not found: '%s'", df.serverName)
	}

	for k, v := range df.Volumes {
		srv := df.conf.FindServerByName(v.p.ServerName)
		if srv == nil {
			return fmt.Errorf("block '%s': server not found: '%s'", k, v.p.ServerName)
		}
		v.srv = srv
		tr := srv.trInstance

		str, err := blkvolfactory.StorageFromType(tr, v.p.StorageType, srv.Conf.GlobalParams)
		if err != nil {
			return fmt.Errorf("block '%s': find storage: %w", k, err)
		}
		v.storageManager = str

		storageId := df.rawName + "-" + k
		if v.p.StorageIdTemplate != "" {
			storageId, err = df.idHelper.Generate(v.p.StorageIdTemplate)
			if err != nil {
				return fmt.Errorf("block '%s': generate storage id: %w", k, err)
			}
		}

		vol, err := str.CreateVolume(blockvolume.CreateRequest{
			Id:     storageId,
			Parser: df.parser.WithPrefix("block.storage").WithOverride("block." + k + ".storage"),
		})
		if err != nil {
			return fmt.Errorf("block '%s': CreateVolume: %w", k, err)
		}
		v.storageHandle = vol

		share, ok := v.shares[v.primaryShare]
		if !ok {
			return fmt.Errorf("block '%s': primary share '%s' data is not found", k, v.primaryShare)
		}
		for name := range strings.SplitSeq(share.p.AddressNames, ",") {
			found := false
			for _, a := range srv.Conf.AddressList {
				if a.Name == name {
					share.addrOpt = append(share.addrOpt, a)
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("address '%s' is not found", name)
			}
		}

		shr, err := blkshrfactory.ShareFromType(tr, share.p.ShareType, srv.Conf.GlobalParams)
		if err != nil {
			return fmt.Errorf("block '%s': find share: %w", k, err)
		}
		share.manager = shr

		strCaps := str.GetCapabilities()
		shrCaps := shr.GetCapabilities()

		if shrCaps.OpaqueVolume != "" && shrCaps.OpaqueVolume != strCaps.OpaqueType {
			return fmt.Errorf("share %s accepts volumes %v but storage %s provides %s", share.p.ShareType, shrCaps.OpaqueVolume, share.p.StorageType, strCaps.OpaqueType)
		}

		shareId := df.rawName + "-" + k
		if share.p.ShareIdTemplate != "" {
			id, err := df.idHelper.Generate(share.p.ShareIdTemplate)
			if err != nil {
				return fmt.Errorf("generate share id: %w", err)
			}
			shareId = id
		}

		shareHandle, err := shr.CreateShare(blockshare.CreateShareRequest{
			ShareId: shareId,
			Parser:  df.parser.WithPrefix("block.share").WithOverride("block." + k + ".share"),
		})
		if err != nil {
			return fmt.Errorf("block '%s': CreateShare: %w", k, err)
		}
		share.handle = shareHandle
		v.shares[v.primaryShare] = share

		df.Volumes[k] = v
	}

	return nil
}

func (df *DispatchBlockFs) Create(ctx context.Context) error {
	dbEntry, err := df.dbSrv.dbInstance.CreateEntry(ctx, df.makeEntryId())
	if err != nil {
		return fmt.Errorf("create db entry: %w", err)
	}
	df.dbEntry = voldbwrapper.New(dbEntry)

	props := map[string]filecon.StorageProperties{}
	for kb, vb := range df.Volumes {
		strCaps := vb.storageManager.GetCapabilities()
		err := vb.storageHandle.CreateState(ctx, vb.Req.MinSize)
		if err != nil {
			return fmt.Errorf("block '%s': storageHandle.CreateState: %w", kb, err)
		}
		err = df.Save(ctx)
		if err != nil {
			return fmt.Errorf("save after storageHandle.CreateState: %w", err)
		}
		state, err := vb.storageHandle.ReadState(ctx)
		if err != nil {
			return fmt.Errorf("block '%s': storageHandle.ReadState: %w", kb, err)
		}
		props[kb] = filecon.StorageProperties{
			Size:             state.Size,
			InitialEmpty:     strCaps.BlockInitialEmpty,
			RMWSize:          state.RMWSize,
			OptimalWriteSize: state.OptimalWriteSize,
			AtomicSize:       state.AtomicSize,
		}

		share, ok := vb.shares[vb.primaryShare]
		if !ok {
			return fmt.Errorf("block '%s': primary share '%s' data is not found", kb, vb.primaryShare)
		}
		if share.handle == nil {
			return fmt.Errorf("block '%s': share.handle is not initialized", kb)
		}
		err = share.handle.PrepareShare(ctx)
		if err != nil {
			return fmt.Errorf("block '%s': shareHandle.PrepareShare: %w", kb, err)
		}
		shrCaps := share.manager.GetCapabilities()
		if shrCaps.OpaqueVolume != "" {
			err = share.handle.AttachVolume(ctx, vb.storageHandle, 0)
		} else {
			err = share.handle.AttachPath(ctx, state.FsPath, 0)
		}
		if err != nil {
			return fmt.Errorf("block '%s': shareHandle.AttachPath: %w", kb, err)
		}
		err = df.Save(ctx)
		if err != nil {
			return fmt.Errorf("save after shareHandle.AttachPath: %w", err)
		}
	}

	err = df.FsMeta.SetVolumeProps(props)
	if err != nil {
		return fmt.Errorf("FsMeta.SetVolumeProps: %w", err)
	}
	err = df.Save(ctx)
	if err != nil {
		return fmt.Errorf("save after FsMeta.SetVolumeProps: %w", err)
	}

	return nil
}

func (df *DispatchBlockFs) GetVolumeContext() volumecontext.VolumeContext {
	return volumecontext.VolumeContext{
		Uuid:        df.uuid,
		ServerName:  df.blockParams.ServerName,
		StorageType: df.blockParams.StorageType,
		ShareType:   df.blockParams.ShareType,
		FsType:      df.FsType,
		// TODO customize
		FsRootDirMode: "2777",
	}
}

func (df *DispatchBlockFs) GetSize() int64 {
	return df.FsMeta.GetSize()
}

func (df *DispatchBlockFs) SetSize(ctx context.Context, newSize int64) error {
	err := df.FsMeta.Configure(newSize, df.parser)
	if err != nil {
		return fmt.Errorf("configure fs: %w", err)
	}

	devices := df.FsMeta.RequestBlockDevices()
	for k, v := range devices {
		block, ok := df.Volumes[k]
		if !ok {
			return fmt.Errorf("fs requested block '%s' which was not present before resize", k)
		}
		err = block.storageHandle.SetSize(ctx, v.MinSize)
		if err != nil {
			return fmt.Errorf("block '%s': resize: %w", k, err)
		}
		err = df.Save(ctx)
		if err != nil {
			return fmt.Errorf("save after storageHandle.SetSize: %w", err)
		}
	}
	return nil
}

func (df *DispatchBlockFs) Publish(ctx context.Context, nodeName string) (publishcontext.PublishContext, error) {
	req := blockshare.PublishRequest{
		NodeName: nodeName,
	}
	result := publishcontext.PublishContext{
		BlockDevices: map[string]publishcontext.Block{},
		Filesystem:   df.FsMeta.GetData(),
	}
	nodeData := df.nodes[nodeName]
	if nodeData == nil {
		nodeData = map[string]BlockNodeData{}
		df.nodes[nodeName] = nodeData
	}
	for kb, vb := range df.Volumes {
		activeShare := vb.primaryShare
		if nodeBlockData, ok := nodeData[kb]; ok {
			activeShare = nodeBlockData.ActiveShare
		}
		share, ok := vb.shares[activeShare]
		if !ok {
			return result, fmt.Errorf("block '%s': primary share '%s' data is not found", kb, vb.primaryShare)
		}

		var addrOpt []string
		for _, a := range share.addrOpt {
			addrOpt = append(addrOpt, a.Address)
		}
		req.AddressList = addrOpt
		logs.FromCtx(ctx).MicroOp("publish block", "name", kb, "request", req)
		sharePc, err := share.handle.Publish(ctx, req)
		if err != nil {
			return result, fmt.Errorf("block '%s': shareHandle.Publish: %w", kb, err)
		}
		logs.FromCtx(ctx).MicroOp("publish block (result)", "name", kb, "result", sharePc)
		result.BlockDevices[kb] = publishcontext.Block{
			ConnectorId:     share.p.ConnectorId,
			Data:            sharePc.Protocol,
			ConnectorPreset: share.p.BlockPreset,
			CgroupPreset:    share.p.CgroupPreset,
		}
		if sharePc.LocalData == nil {
			return result, fmt.Errorf("block '%s': nil local data", kb)
		}

		serializedData, err := json.Marshal(sharePc.LocalData)
		if err != nil {
			return result, fmt.Errorf("block '%s': serialize local data: %w", kb, err)
		}

		nodeData[kb] = BlockNodeData{
			ActiveShare: activeShare,
			PublishData: serializedData,
		}
		err = df.Save(ctx)
		if err != nil {
			return result, fmt.Errorf("save after shareHandle.Publish: %w", err)
		}
	}

	return result, nil
}

func (df *DispatchBlockFs) Unpublish(ctx context.Context, nodeName string) error {
	nodeData, ok := df.nodes[nodeName]
	if !ok {
		return nil
	}
	for kb, vn := range nodeData {
		blockInfo, ok := df.Volumes[kb]
		if !ok {
			return fmt.Errorf("block '%s': block is listed in node data but does not exist in main volume data", kb)
		}
		share, ok := blockInfo.shares[vn.ActiveShare]
		if !ok {
			return fmt.Errorf("block '%s': node data references share '%s' which does not exist in main volume data", kb, vn.ActiveShare)
		}

		err := share.handle.Unpublish(ctx, vn.PublishData)
		if err != nil {
			return fmt.Errorf("block '%s': shareHandle.Unpublish: %w", kb, err)
		}
		delete(nodeData, kb)
		err = df.Save(ctx)
		if err != nil {
			return fmt.Errorf("save: %w", err)
		}
	}
	delete(df.nodes, nodeName)
	err := df.Save(ctx)
	if err != nil {
		return fmt.Errorf("save: %w", err)
	}
	return nil
}

func (df *DispatchBlockFs) UnpublishAll(ctx context.Context) error {
	for kb, vb := range df.Volumes {
		for ks, vs := range vb.shares {
			if vs.handle == nil {
				continue
			}
			caps := vs.manager.GetCapabilities()
			if caps.UnpublishAll {
				err := vs.handle.UnpublishAll(ctx)
				if err != nil {
					return fmt.Errorf("native UnpublishAll: block '%s': share '%s': %w", kb, ks, err)
				}
				for _, vn := range df.nodes {
					for kns, vns := range vn {
						if vns.ActiveShare == ks {
							delete(vn, kns)
						}
					}
				}
				err = df.Save(ctx)
				if err != nil {
					return fmt.Errorf("save: %w", err)
				}
				continue
			}
		}
	}
	for kn := range df.nodes {
		err := df.Unpublish(ctx, kn)
		if err != nil {
			return fmt.Errorf("iterative unpublish all: node '%s': %w", kn, err)
		}
	}
	return nil
}

func (df *DispatchBlockFs) Destroy(ctx context.Context) error {
	err := df.UnpublishAll(ctx)
	if err != nil {
		return fmt.Errorf("unpublishAll: %w", err)
	}
	err = df.Save(ctx)
	if err != nil {
		return fmt.Errorf("save: %w", err)
	}
	for kb, vb := range df.Volumes {
		for ks, vs := range vb.shares {
			if vs.handle != nil {
				err := vs.handle.DeleteShare(ctx)
				if err != nil {
					return fmt.Errorf("block '%s': share '%s': shareHandle.DeleteShare: %w", kb, ks, err)
				}
				vs.handle = nil
				err = df.Save(ctx)
				if err != nil {
					return fmt.Errorf("save: %w", err)
				}
			}
		}

		if vb.storageHandle != nil {
			err := vb.storageHandle.DeleteState(ctx)
			if err != nil {
				return fmt.Errorf("block '%s': storageHandle.DeleteState: %w", kb, err)
			}
			vb.storageHandle = nil
			err = df.Save(ctx)
			if err != nil {
				return fmt.Errorf("save: %w", err)
			}
		}
		df.Volumes[kb] = vb
	}

	return df.dbEntry.Delete(ctx)
}

type SerializedDispatchBlockFs struct {
	RawName string `json:"rawName"`
	Uuid    string `json:"uuid"`

	IdHelper IdHelper `json:"idHelper"`

	FsType string          `json:"fsType"`
	FsMeta json.RawMessage `json:"fsMeta"`

	ServerName  string              `json:"serverName"`
	BlockParams DispatchBlockParams `json:"parameters"`

	Volumes map[string]SerializedBlockInfo      `json:"volumes"`
	Nodes map[string]map[string]BlockNodeData `json:"nodes"`
}

type SerializedBlockInfo struct {
	ServerId     string                              `json:"serverId"`
	Req          filecon.BlockDeviceRequirement      `json:"req"`
	StorageData  json.RawMessage                     `json:"storageData"`
	P            DispatchBlockParams                 `json:"parameters"`
	PrimaryShare string                              `json:"primaryShare"`
	Shares       map[string]SerializedBlockShareData `json:"shares"`
}

type SerializedBlockShareData struct {
	ShareData json.RawMessage     `json:"shareData"`
	P         DispatchBlockParams `json:"parameters"`
	AddrOpt   []string            `json:"addrOpt"`
}

func (df *DispatchBlockFs) Save(ctx context.Context) error {
	result := SerializedDispatchBlockFs{
		RawName:     df.rawName,
		Uuid:        df.uuid,
		IdHelper:    df.idHelper,
		FsType:      df.FsType,
		ServerName:  df.serverName,
		BlockParams: df.blockParams,
		Volumes:       map[string]SerializedBlockInfo{},
		Nodes:       df.nodes,
	}
	if df.FsMeta != nil {
		fsMetaSerialized, err := df.FsMeta.Serialize()
		if err != nil {
			return err
		}
		result.FsMeta = fsMetaSerialized
	}

	for kb, vb := range df.Volumes {
		var storageData json.RawMessage
		var err error
		if vb.storageHandle != nil {
			storageData, err = vb.storageHandle.Serialize()
			if err != nil {
				return fmt.Errorf("block '%s': serialize storage: %w", kb, err)
			}
		}
		shares := map[string]SerializedBlockShareData{}
		for ks, vs := range vb.shares {
			var shareData json.RawMessage
			if vs.handle != nil {
				shareData, err = vs.handle.Serialize()
				if err != nil {
					return fmt.Errorf("block '%s': serialize share: %w", kb, err)
				}
			}
			var addrOpt []string
			for _, a := range vs.addrOpt {
				addrOpt = append(addrOpt, a.StableId)
			}
			if vb.srv == nil {
				return fmt.Errorf("block '%s': server is not initialized", kb)
			}
			shares[ks] = SerializedBlockShareData{
				P:         vs.p,
				ShareData: json.RawMessage(shareData),
				AddrOpt:   addrOpt,
			}
		}
		result.Volumes[kb] = SerializedBlockInfo{
			ServerId:     vb.srv.Conf.StableId,
			Req:          vb.Req,
			StorageData:  storageData,
			P:            vb.p,
			PrimaryShare: vb.primaryShare,
			Shares:       shares,
		}
	}

	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	err = df.dbEntry.SetVolumeInfo(ctx, voldbwrapper.VolumeInfo{
		VolumeType: "block-fs",
		Data:       data,
	})
	if err != nil {
		return fmt.Errorf("SetVolumeInfo: %w", err)
	}

	return nil
}

func (ds *SerializedDispatchBlockFs) parse(ctx context.Context, conf *DispatcherConf, dbSrv *parsedServer, dbEntry voldbwrapper.Wrapper) (DispatchBlockFs, error) {
	result := DispatchBlockFs{
		conf:        conf,
		dbSrv:       dbSrv,
		rawName:     ds.RawName,
		idHelper:    ds.IdHelper,
		uuid:        ds.Uuid,
		FsType:      ds.FsType,
		serverName:  ds.ServerName,
		blockParams: ds.BlockParams,
		Volumes:       map[string]BlockInfo{},
		nodes:       ds.Nodes,
	}

	if result.nodes == nil {
		result.nodes = map[string]map[string]BlockNodeData{}
	}

	result.dbEntry = dbEntry

	fsInfo, err := fsfactory.GetByType(result.FsType)
	if err != nil {
		return result, fmt.Errorf("fs: %w", err)
	}
	if fsInfo.Meta == nil {
		return result, fmt.Errorf("fs: no metadata")
	}
	result.FsMeta = fsInfo.Meta()
	if result.FsMeta == nil {
		return result, fmt.Errorf("fs: nil metadata")
	}
	if len(ds.FsMeta) > 0 && string(ds.FsMeta) != "null" {
		err = result.FsMeta.Restore(ds.FsMeta)
		if err != nil {
			return result, fmt.Errorf("fs: restore: %w", err)
		}
	}

	for kb, vb := range ds.Volumes {
		srv := conf.FindServerById(vb.ServerId)
		if srv == nil {
			return result, fmt.Errorf("block '%s': server is missing: '%s'", kb, vb.P.ServerName)
		}
		tr := srv.trInstance

		str, err := blkvolfactory.StorageFromType(tr, vb.P.StorageType, srv.Conf.GlobalParams)
		if err != nil {
			return result, fmt.Errorf("block '%s': find storage: %w", kb, err)
		}

		var vol blockvolume.Volume
		if len(vb.StorageData) > 0 && string(vb.StorageData) != "null" {
			vol, err = str.ParseVolume(vb.StorageData)
			if err != nil {
				logs.FromCtx(ctx).MicroOp("failed to parse volume", "raw-data-len", "raw-data", vb.StorageData)
				return result, fmt.Errorf("block '%s': ParseVolume: %w", kb, err)
			}
		}

		shares := map[string]BlockShare{}
		for ks, vs := range vb.Shares {
			shr, err := blkshrfactory.ShareFromType(tr, vs.P.ShareType, srv.Conf.GlobalParams)
			if err != nil {
				return result, fmt.Errorf("block '%s': find share: %w", kb, err)
			}

			var shareHandle blockshare.Share
			if len(vs.ShareData) > 0 && string(vs.ShareData) != "null" {
				shareHandle, err = shr.ParseShare(vs.ShareData)
				if err != nil {
					return result, fmt.Errorf("block '%s': ParseShare: %w", kb, err)
				}
			}

			var addrOpt []AddressOption
			for _, a := range vs.AddrOpt {
				found := false
				for _, v := range srv.Conf.AddressList {
					if v.StableId == a {
						addrOpt = append(addrOpt, v)
						found = true
						break
					}
				}
				if !found {
					return result, fmt.Errorf("address with id '%s' is not found", a)
				}
			}

			shares[ks] = BlockShare{
				manager: shr,
				handle:  shareHandle,
				p:       vs.P,
				addrOpt: addrOpt,
			}
		}

		result.Volumes[kb] = BlockInfo{
			srv:            srv,
			storageManager: str,
			storageHandle:  vol,
			p:              vb.P,
			Req:            vb.Req,
			primaryShare:   vb.PrimaryShare,
			shares:         shares,
		}
	}

	return result, nil
}
