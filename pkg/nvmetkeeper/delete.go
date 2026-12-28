package nvmetkeeper

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"meoe.io/poly-csi/pkg/utils/nvmet"
)

func (k *NvmetKeeper) PortDelete(ctx context.Context, portName string) error {
	snip := nvmet.NewSnippets(k.tr)
	err := snip.Port(portName).Delete(ctx)
	if err != nil {
		return fmt.Errorf("delete port: %w", err)
	}
	err = k.str.deletePortConfig(ctx, portName)
	if err != nil {
		return fmt.Errorf("delete port config: %w", err)
	}
	return nil
}

func (k *NvmetKeeper) SubsysDelete(ctx context.Context, subsysNqn string, force bool) error {
	snip := nvmet.NewSnippets(k.tr)

	ports, err := snip.ListPorts(ctx)
	if err != nil {
		return fmt.Errorf("list ports: %w", err)
	}

	relevantPorts := []string{}

	for _, v := range ports {
		port := snip.Port(v)
		p, err := port.Read(ctx)
		if err != nil {
			return fmt.Errorf("read port %s: %w", v, err)
		}
		if p == nil {
			return fmt.Errorf("read port %s: not found", v)
		}

		attachments, err := port.ListSubsystems(ctx)
		if err != nil {
			return fmt.Errorf("list port %s subsys attachments: %w", v, err)
		}
		if slices.Contains(attachments, subsysNqn) {
			relevantPorts = append(relevantPorts, v)
		}
	}

	if len(relevantPorts) != 0 {
		if !force {
			return fmt.Errorf("subsystem '%s' is still attached to ports: %v", subsysNqn, relevantPorts)
		}

		for _, p := range relevantPorts {
			err = snip.Port(p).DetachSubsys(ctx, subsysNqn)
			if err != nil {
				return fmt.Errorf("detach from port '%s': %w", p, err)
			}
		}
	}

	subsys := snip.Subsys(subsysNqn)

	hostList, err := subsys.ListAttachedHosts(ctx)
	if err != nil {
		return fmt.Errorf("list namespaces for '%s': %w", subsysNqn, err)
	}
	for _, v := range hostList {
		err = subsys.DisallowHost(ctx, v)
		if err != nil {
			return fmt.Errorf("delete host attachment '%s/%s': %w", subsysNqn, v, err)
		}
		err = k.str.deleteHostAttachment(ctx, subsysNqn, v)
		if err != nil {
			return fmt.Errorf("delete host attachment '%s/%s': %w", subsysNqn, v, err)
		}
	}

	nsList, err := subsys.ListNamespaces(ctx)
	if err != nil {
		return fmt.Errorf("list namespaces for '%s': %w", subsysNqn, err)
	}
	for _, v := range nsList {
		err = subsys.Namespace(v).Delete(ctx)
		if err != nil {
			return fmt.Errorf("delete namespace '%s/%s': %w", subsysNqn, v, err)
		}
		err = k.str.deleteNamespace(ctx, subsysNqn, v)
		if err != nil {
			return fmt.Errorf("delete namespace '%s/%s': %w", subsysNqn, v, err)
		}
	}

	err = subsys.Delete(ctx)
	if err != nil {
		return fmt.Errorf("delete subsystem '%s': %w", subsysNqn, err)
	}
	err = k.str.deleteSubsystem(ctx, subsysNqn)
	if err != nil {
		return fmt.Errorf("delete subsys '%s': %w", subsysNqn, err)
	}

	return nil
}

func (k *NvmetKeeper) HostDelete(ctx context.Context, hostNqn string, force bool) error {
	snip := nvmet.NewSnippets(k.tr)

	err := snip.Host(hostNqn).Delete(ctx)
	if err == nil {
		return nil
	}
	if !strings.Contains(err.Error(), "device or resource busy") {
		return err
	}
	if !force {
		return fmt.Errorf("host is still used, can't delete it")
	}

	subsysList, err := snip.ListSubsys(ctx)
	if err != nil {
		return err
	}

	for _, v := range subsysList {
		err := snip.Subsys(v).DisallowHost(ctx, hostNqn)
		if err != nil {
			return fmt.Errorf("remove host from '%s': %w", v, err)
		}
	}

	return snip.Host(hostNqn).Delete(ctx)
}
