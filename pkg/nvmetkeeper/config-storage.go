package nvmetkeeper

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"meoe.io/poly-csi/pkg/transport"
	"meoe.io/poly-csi/pkg/utils/nvmet"
)

type ConfigStorage struct {
	tr           transport.Transport
	configFolder string
	useSudo      bool
	saveState    bool
}

type savedSubsys struct {
	subsys        nvmet.Subsys
	namespaces    []nvmet.Ns
	attachedPorts []string
	attachedHosts []string
}

func NewConfigStorage(tr transport.Transport, configFolder string, useSudo bool, saveState bool) ConfigStorage {
	return ConfigStorage{
		tr:           tr,
		configFolder: configFolder,
		useSudo:      useSudo,
		saveState:    saveState,
	}
}

func (k *ConfigStorage) listPorts(ctx context.Context) ([]nvmet.Port, error) {
	cmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/ports/", k.configFolder)
	portsList, err := cmds.Dir(path).ListFiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("list '%s': %w", path, err)
	}

	var ports []nvmet.Port
	for _, v := range portsList {
		path := fmt.Sprintf("%s/ports/%s", k.configFolder, v)
		stdout, err := cmds.File(path).ReadBytes(ctx)
		if err != nil {
			return nil, fmt.Errorf("read '%s': %w", path, err)
		}
		if stdout == nil {
			continue
		}
		var port nvmet.Port
		err = json.Unmarshal(stdout, &port)
		if err != nil {
			return nil, fmt.Errorf("unmarshal '%s' as json: %w", v, err)
		}
		ports = append(ports, port)
	}
	return ports, nil
}

func (k *ConfigStorage) listHosts(ctx context.Context) ([]nvmet.Host, error) {
	cmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/hosts/", k.configFolder)
	hostsList, err := cmds.Dir(path).ListFiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("list '%s': %w", path, err)
	}

	var hosts []nvmet.Host
	for _, v := range hostsList {
		path := fmt.Sprintf("%s/hosts/%s", k.configFolder, v)
		stdout, err := cmds.File(path).ReadBytes(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		if stdout == nil {
			continue
		}
		var host nvmet.Host
		err = json.Unmarshal(stdout, &host)
		if err != nil {
			return nil, fmt.Errorf("unmarshal '%s' as json: %w", v, err)
		}
		// value restoration for cases when older version saved corrupted config
		host.HostKey = strings.TrimSpace(host.HostKey)
		host.ControllerKey = strings.TrimSpace(host.ControllerKey)
		hosts = append(hosts, host)
	}
	return hosts, nil
}

func (k *ConfigStorage) listSubsystems(ctx context.Context) ([]savedSubsys, error) {
	cmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/subsystems/", k.configFolder)
	subsystemsList, err := cmds.Dir(path).ListFiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("list '%s': %w", path, err)
	}

	var subsystems []savedSubsys
	for _, v := range subsystemsList {
		path := fmt.Sprintf("%s/subsystems/%s/subsys.json", k.configFolder, v)
		sr, err := cmds.File(path).Stat(ctx)
		if err != nil {
			return nil, fmt.Errorf("stat '%s': %w", path, err)
		}
		if !sr.FileExists {
			continue
		}
		stdout, err := cmds.File(path).ReadBytes(ctx)
		if err != nil {
			return nil, fmt.Errorf("read '%s': %w", path, err)
		}
		if stdout == nil {
			continue
		}
		var subsys nvmet.Subsys
		err = json.Unmarshal(stdout, &subsys)
		if err != nil {
			return nil, fmt.Errorf("unmarshal subsystem '%s' as json: %w", v, err)
		}

		path = fmt.Sprintf("%s/subsystems/%s/namespaces/", k.configFolder, v)
		namespacesList, err := cmds.Dir(path).ListFiles(ctx)
		if err != nil {
			return nil, fmt.Errorf("list '%s': %w", path, err)
		}

		var namespaces []nvmet.Ns
		for _, n := range namespacesList {
			path := fmt.Sprintf("%s/subsystems/%s/namespaces/%v", k.configFolder, v, n)
			stdout, err := cmds.File(path).ReadBytes(ctx)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", path, err)
			}
			if stdout == nil {
				continue
			}

			var ns nvmet.Ns
			err = json.Unmarshal(stdout, &ns)
			if err != nil {
				return nil, fmt.Errorf("unmarshal namespace '%s/%s' as json: %w", v, n, err)
			}
			namespaces = append(namespaces, ns)
		}

		path = fmt.Sprintf("%s/subsystems/%s/attachments/", k.configFolder, v)
		attachments, err := cmds.Dir(path).ListFiles(ctx)
		if err != nil {
			return nil, fmt.Errorf("list '%s': %w", path, err)
		}

		path = fmt.Sprintf("%s/subsystems/%s/hosts/", k.configFolder, v)
		hosts, err := cmds.Dir(path).ListFiles(ctx)
		if err != nil {
			return nil, fmt.Errorf("list '%s': %w", path, err)
		}

		subsystems = append(subsystems, savedSubsys{
			subsys:        subsys,
			namespaces:    namespaces,
			attachedPorts: attachments,
			attachedHosts: hosts,
		})
	}
	return subsystems, nil
}

func (k *ConfigStorage) savePort(ctx context.Context, c nvmet.Port) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/ports/", k.configFolder)
	err := sudoCmds.Dir(path).Create(ctx, true)
	if err != nil {
		return fmt.Errorf("mkdir %s: %w", path, err)
	}

	path = fmt.Sprintf("%s/ports/%s.json", k.configFolder, c.Name)
	encoded, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal port to json: %w", err)
	}
	err = sudoCmds.File(path).WriteSafe(ctx, encoded)
	if err != nil {
		return fmt.Errorf("write file '%s': %w", path, err)
	}
	return nil
}

func (k *ConfigStorage) deletePortConfig(ctx context.Context, name string) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/ports/%s.json", k.configFolder, name)
	err := sudoCmds.File(path).Remove(ctx)
	if err != nil {
		return fmt.Errorf("rm %s: %w", path, err)
	}
	return nil
}

func (k *ConfigStorage) saveNamespace(ctx context.Context, c nvmet.Ns) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/subsystems/%s/namespaces", k.configFolder, c.Nqn)
	err := sudoCmds.Dir(path).Create(ctx, false)
	if err != nil {
		return fmt.Errorf("create folder '%s': %w", path, err)
	}

	encoded, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal port to json: %w", err)
	}
	path = fmt.Sprintf("%s/%s.json", path, c.Nsid)
	err = sudoCmds.File(path).WriteSafe(ctx, encoded)
	if err != nil {
		return fmt.Errorf("write file '%s': %w", path, err)
	}

	return nil
}

func (k *ConfigStorage) deleteNamespace(ctx context.Context, subsysNqn string, nsid string) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/subsystems/%s/namespaces/%s.json", k.configFolder, subsysNqn, nsid)
	err := sudoCmds.File(path).Remove(ctx)
	if err != nil {
		return fmt.Errorf("rm %s: %w", path, err)
	}
	return nil
}

func (k *ConfigStorage) saveSubsystem(ctx context.Context, c nvmet.Subsys) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/subsystems/%s", k.configFolder, c.Nqn)
	err := sudoCmds.Dir(path).Create(ctx, true)
	if err != nil {
		return fmt.Errorf("mkdir '%s': %w", path, err)
	}

	encoded, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal port to json: %w", err)
	}
	path = fmt.Sprintf("%s/subsys.json", path)
	err = sudoCmds.File(path).WriteSafe(ctx, encoded)
	if err != nil {
		return fmt.Errorf("write file '%s': %w", path, err)
	}
	return nil
}

func (k *ConfigStorage) deleteSubsystem(ctx context.Context, subsysNqn string) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/subsystems/%s/", k.configFolder, subsysNqn)
	err := sudoCmds.Dir(path).RemoveRecursive(ctx)
	if err != nil {
		return fmt.Errorf("rm %s: %w", path, err)
	}
	return nil
}

func (k *ConfigStorage) saveSubsystemAttachment(ctx context.Context, subsysNqn string, port string) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/subsystems/%s/attachments", k.configFolder, subsysNqn)
	err := sudoCmds.Dir(path).Create(ctx, false)
	if err != nil {
		return fmt.Errorf("create folder '%s': %w", path, err)
	}

	path = fmt.Sprintf("%s/%s", path, port)
	err = sudoCmds.File(path).WriteDirect(ctx, nil)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

func (k *ConfigStorage) deleteSubsystemAttachment(ctx context.Context, subsysNqn string, port string) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/subsystems/%s/attachments/%s", k.configFolder, subsysNqn, port)
	err := sudoCmds.File(path).Remove(ctx)
	if err != nil {
		return fmt.Errorf("rm %s: %w", path, err)
	}
	return nil
}

func (k *ConfigStorage) saveHost(ctx context.Context, c nvmet.Host) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/hosts/", k.configFolder)
	err := sudoCmds.Dir(path).Create(ctx, true)
	if err != nil {
		return fmt.Errorf("mkdir %s: %w", path, err)
	}

	encoded, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal host to json: %w", err)
	}

	path = fmt.Sprintf("%s/hosts/%s.json", k.configFolder, c.Nqn)
	err = sudoCmds.File(path).WriteSafe(ctx, encoded)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

func (k *ConfigStorage) saveHostAttachment(ctx context.Context, subsysNqn string, hostNqn string) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/subsystems/%s/hosts", k.configFolder, subsysNqn)
	err := sudoCmds.Dir(path).Create(ctx, false)
	if err != nil {
		return fmt.Errorf("create folder '%s': %w", path, err)
	}

	path = fmt.Sprintf("%s/subsystems/%s/hosts/%s", k.configFolder, subsysNqn, hostNqn)
	err = sudoCmds.File(path).WriteDirect(ctx, nil)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

func (k *ConfigStorage) deleteHostAttachment(ctx context.Context, subsysNqn string, hostNqn string) error {
	if !k.saveState {
		return nil
	}

	sudoCmds := k.tr.Cmds()

	path := fmt.Sprintf("%s/subsystems/%s/hosts/%s", k.configFolder, subsysNqn, hostNqn)
	err := sudoCmds.File(path).Remove(ctx)
	if err != nil {
		return fmt.Errorf("rm %s: %w", path, err)
	}
	return nil
}
