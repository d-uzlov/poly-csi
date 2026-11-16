package jsonfiledb

import (
	"context"
	"fmt"
	"strings"

	"meoe.io/poly-csi/pkg/controller/voldb"
	"meoe.io/poly-csi/pkg/transport"
)

type JsonFileDatabase struct {
	tr     transport.Transport
	config JsonFileInfoManagerConfig
}

func New(tr transport.Transport, config JsonFileInfoManagerConfig) voldb.VolumeDatabase {
	config.Directory = strings.TrimSuffix(config.Directory, "/")
	return &JsonFileDatabase{
		tr:     tr,
		config: config,
	}
}

func validateId(id string) bool {
	const charset = ":/"
	// TODO make it more strict?
	return !strings.ContainsAny(id, charset)
}

func (m *JsonFileDatabase) Cleanup() error {
	return nil
}

func (m *JsonFileDatabase) CreateEntry(ctx context.Context, name string) (voldb.Entry, error) {
	if !validateId(name) {
		return nil, fmt.Errorf("entry name '%s' is invalid", name)
	}

	entry := newEntry(m.tr, m.config.Directory, name)

	return entry, nil
}

func (m *JsonFileDatabase) FindEntry(ctx context.Context, name string) (voldb.Entry, error) {
	if !validateId(name) {
		return nil, fmt.Errorf("entry name '%s' is invalid", name)
	}

	folder := fmt.Sprintf("%s/%s", m.config.Directory, name)
	entry := newEntry(m.tr, folder, "")
	empty, err := entry.CheckValid(ctx)
	if empty {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("check db entry: %w", err)
	}

	return entry, nil
}
