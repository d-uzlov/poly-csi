package jsonfiledb

import (
	"context"
	"fmt"
	"strings"

	"meoe.io/poly-csi/pkg/transport"
)

type Entry struct {
	tr           transport.Transport
	configFolder string
	id           string
}

func newEntry(tr transport.Transport, configFolder string, id string) *Entry {
	return &Entry{
		tr:           tr,
		configFolder: configFolder,
		id:           strings.TrimSuffix(id, "/"),
	}
}

func (e Entry) CheckValid(ctx context.Context) (empty bool, err error) {
	cmds := e.tr.Cmds()

	path := fmt.Sprintf("%s/%s", e.configFolder, e.id)
	sr, err := cmds.File(path).Stat(ctx)
	if err != nil {
		return false, fmt.Errorf("stat %s: %w", path, err)
	}
	if !sr.FileExists {
		// return true, fmt.Errorf("stat %s: directory is not found", e.directory)
		return true, nil
	}
	if !sr.IsFile() {
		return false, fmt.Errorf("path '%s' is not a regular file", e.id)
	}

	return false, nil
}

func (e Entry) SetData(ctx context.Context, data []byte) error {
	cmds := e.tr.Cmds()

	path := fmt.Sprintf("%s/%s", e.configFolder, e.id)
	err := cmds.File(path).WriteSafe(ctx, data)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

func (e Entry) GetData(ctx context.Context) ([]byte, error) {
	cmds := e.tr.Cmds()

	path := fmt.Sprintf("%s/%s", e.configFolder, e.id)
	content, err := cmds.File(path).ReadBytes(ctx)
	if err != nil {
		return nil, err
	}
	if content == nil {
		return nil, nil
	}
	return content, nil
}

func (e Entry) Delete(ctx context.Context) error {
	cmds := e.tr.Cmds()

	path := fmt.Sprintf("%s/%s", e.configFolder, e.id)
	err := cmds.File(path).Remove(ctx)
	if err != nil {
		return fmt.Errorf("delete %s: %w", path, err)
	}

	return nil
}
