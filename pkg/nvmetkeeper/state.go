package nvmetkeeper

import (
	"context"
	"fmt"
	"io"
	"slices"

	"meoe.io/poly-csi/pkg/utils/nvmet"
	"meoe.io/poly-csi/pkg/utils/set"
)

func (k *NvmetKeeper) ResetState(ctx context.Context) error {
	ports, err := k.snip.ListPorts(ctx)
	if err != nil {
		return fmt.Errorf("list ports: %w", err)
	}

	for _, v := range ports {
		port := k.snip.Port(v)
		attachments, err := port.ListSubsystems(ctx)
		if err != nil {
			return fmt.Errorf("list port %s subsys attachments: %w", v, err)
		}
		for _, a := range attachments {
			err = port.DetachSubsys(ctx, a)
			if err != nil {
				return fmt.Errorf("detach '%s' from port '%s': %w", a, v, err)
			}
		}

		err = port.Delete(ctx)
		if err != nil {
			return fmt.Errorf("delete port '%s': %w", v, err)
		}
	}

	subsystems, err := k.snip.ListSubsys(ctx)
	if err != nil {
		return fmt.Errorf("list subsystems: %w", err)
	}

	for _, v := range subsystems {
		subsys := k.snip.Subsys(v)
		namespaces, err := subsys.ListNamespaces(ctx)
		if err != nil {
			return fmt.Errorf("list namespaces: %w", err)
		}
		for _, nsid := range namespaces {
			err = subsys.Namespace(nsid).Delete(ctx)
			if err != nil {
				return fmt.Errorf("delete namespace '%s/%s': %w", v, nsid, err)
			}
		}

		err = subsys.Delete(ctx)
		if err != nil {
			return fmt.Errorf("delete subsys '%s': %w", v, err)
		}
	}

	hosts, err := k.snip.ListHosts(ctx)
	if err != nil {
		return fmt.Errorf("list hosts: %w", err)
	}
	for _, v := range hosts {
		err = k.snip.Host(v).Delete(ctx)
		if err != nil {
			return fmt.Errorf("delete subsys '%s': %w", v, err)
		}
	}

	return nil
}

func (k *NvmetKeeper) DeleteUnusedHosts(ctx context.Context) error {
	hostsList, err := k.snip.ListHosts(ctx)
	if err != nil {
		return fmt.Errorf("list hosts: %w", err)
	}
	hosts := set.Set[string]{}
	for _, v := range hostsList {
		hosts.Add(v)
	}

	subsystems, err := k.snip.ListSubsys(ctx)
	if err != nil {
		return fmt.Errorf("list subsystems: %w", err)
	}

	for _, v := range subsystems {
		subsys := k.snip.Subsys(v)
		subsysHosts, err := subsys.ListAttachedHosts(ctx)
		if err != nil {
			return fmt.Errorf("list allowed hosts: %w", err)
		}
		for _, v := range subsysHosts {
			hosts.Remove(v)
		}
	}

	for v := range hosts {
		err = k.snip.Host(v).Delete(ctx)
		if err != nil {
			return fmt.Errorf("delete host '%s': %w", v, err)
		}
	}
	return nil
}

func (k *NvmetKeeper) ShowState(ctx context.Context, w io.Writer) error {
	snip := k.snip
	ports, err := snip.ListPorts(ctx)
	if err != nil {
		return fmt.Errorf("list ports: %w", err)
	}

	fmt.Fprintf(w, "ports:\n")
	for _, v := range ports {
		port := snip.Port(v)
		p, err := port.Read(ctx)
		if err != nil {
			return fmt.Errorf("read port %s: %w", v, err)
		}
		if p == nil {
			return fmt.Errorf("read port %s: not found", v)
		}
		fmt.Fprintf(w, "  %s: %#v\n", p.Name, p)

		attachments, err := port.ListSubsystems(ctx)
		if err != nil {
			return fmt.Errorf("list port %s subsys attachments: %w", v, err)
		}
		if len(attachments) != 0 {
			for _, a := range attachments {
				fmt.Fprintf(w, "    %s\n", a)
			}
		} else {
			fmt.Fprintf(w, "    no subsystems attached\n")
		}
	}

	hosts, err := snip.ListHosts(ctx)
	if err != nil {
		return fmt.Errorf("list hosts: %w", err)
	}

	fmt.Fprintf(w, "hosts:\n")
	for _, v := range hosts {
		p, err := snip.Host(v).Read(ctx)
		if err != nil {
			return fmt.Errorf("read host %s: %w", v, err)
		}
		if p == nil {
			return fmt.Errorf("read host %s: not found", v)
		}
		fmt.Fprintf(w, "  %s: auth=%v\n", p.Nqn, p.NeedAuth)
	}

	subsystems, err := snip.ListSubsys(ctx)
	if err != nil {
		return fmt.Errorf("list subsystems: %w", err)
	}

	fmt.Fprintf(w, "subsystems:\n")
	for _, v := range subsystems {
		subsys := snip.Subsys(v)
		s, err := subsys.Read(ctx)
		if err != nil {
			return fmt.Errorf("read subsys %s: %w", v, err)
		}
		if s == nil {
			return fmt.Errorf("read subsys %s: not found", v)
		}
		fmt.Fprintf(w, "  subsys %s: \n", s.Nqn)
		fmt.Fprintf(w, "    properties: allow_any_host=%v, serial=%s, model=%s\n", s.AllowAnyHost, s.Serial, s.Model)

		namespaces, err := subsys.ListNamespaces(ctx)
		if err != nil {
			return fmt.Errorf("list namespaces: %w", err)
		}

		if len(namespaces) != 0 {
			fmt.Fprintf(w, "    namespaces:\n")
			for _, nsid := range namespaces {
				n, err := snip.Subsys(s.Nqn).Namespace(nsid).Read(ctx)
				if err != nil {
					return fmt.Errorf("read namespace %s: %w", nsid, err)
				}
				if n == nil {
					return fmt.Errorf("read namespace %s: not found", nsid)
				}
				fmt.Fprintf(w, "      %s: enabled=%v, device=%s uuid=%s\n", n.Nsid, n.Enabled, n.DevicePath, n.DeviceUuid)
			}
		} else {
			fmt.Fprintf(w, "    namespaces: []\n")
		}

		subsysHosts, err := snip.Subsys(s.Nqn).ListAttachedHosts(ctx)
		if err != nil {
			return fmt.Errorf("list subsys host: %w", err)
		}
		if len(subsysHosts) != 0 {
			fmt.Fprintf(w, "    allowed hosts:\n")
			for _, h := range subsysHosts {
				fmt.Fprintf(w, "      %s\n", h)
			}
		} else if s.AllowAnyHost {
			// fmt.Fprintf(w, "    allowed hosts: any\n")
		} else {
			fmt.Fprintf(w, "    allowed hosts: []\n")
		}
	}

	return nil
}

func (k *NvmetKeeper) SaveStateToConfig(ctx context.Context) error {
	snip := k.snip

	ports, err := snip.ListPorts(ctx)
	if err != nil {
		return fmt.Errorf("list ports: %w", err)
	}
	for _, v := range ports {
		p, err := snip.Port(v).Read(ctx)
		if err != nil {
			return fmt.Errorf("read port %s: %w", v, err)
		}
		if p == nil {
			return fmt.Errorf("read port %s: not found", v)
		}
		err = k.str.savePort(ctx, *p)
		if err != nil {
			return fmt.Errorf("save port %s: %w", p.Name, err)
		}
	}

	hosts, err := snip.ListHosts(ctx)
	if err != nil {
		return fmt.Errorf("list hosts: %w", err)
	}
	for _, v := range hosts {
		p, err := snip.Host(v).Read(ctx)
		if err != nil {
			return fmt.Errorf("read host %s: %w", v, err)
		}
		if p == nil {
			return fmt.Errorf("read host %s: not found", v)
		}
		err = k.str.saveHost(ctx, *p)
		if err != nil {
			return fmt.Errorf("save host %s: %w", p.Nqn, err)
		}
	}

	subsystems, err := snip.ListSubsys(ctx)
	if err != nil {
		return fmt.Errorf("list subsystems: %w", err)
	}
	for _, v := range subsystems {
		subsys := snip.Subsys(v)
		s, err := subsys.Read(ctx)
		if err != nil {
			return fmt.Errorf("read subsys %s: %w", v, err)
		}
		if s == nil {
			return fmt.Errorf("read subsys %s: not found", v)
		}
		err = k.str.saveSubsystem(ctx, *s)
		if err != nil {
			return fmt.Errorf("save subsys %s: %w", s.Nqn, err)
		}

		namespaces, err := subsys.ListNamespaces(ctx)
		if err != nil {
			return fmt.Errorf("list namespaces: %w", err)
		}
		for _, v := range namespaces {
			n, err := snip.Subsys(s.Nqn).Namespace(v).Read(ctx)
			if err != nil {
				return fmt.Errorf("read namespace %s: %w", v, err)
			}
			if n == nil {
				return fmt.Errorf("read namespace %s: not found", v)
			}
			err = k.str.saveNamespace(ctx, *n)
			if err != nil {
				return fmt.Errorf("save namespace %s: %w", n.Nqn, err)
			}
		}

		subsysHosts, err := snip.Subsys(s.Nqn).ListAttachedHosts(ctx)
		if err != nil {
			return fmt.Errorf("list subsys host: %w", err)
		}
		for _, h := range subsysHosts {
			err = k.str.saveHostAttachment(ctx, v, h)
			if err != nil {
				return fmt.Errorf("save host attachment '%s/hosts/%s': %w", v, h, err)
			}
		}
	}

	// we can't save attachments when first iterating over ports
	// because we need subsystems to be created first
	for _, v := range ports {
		attachments, err := snip.Port(v).ListSubsystems(ctx)
		if err != nil {
			return fmt.Errorf("list port %s subsys attachments: %w", v, err)
		}
		for _, a := range attachments {
			err = k.str.saveSubsystemAttachment(ctx, a, v)
			if err != nil {
				return fmt.Errorf("save subsys %s attachment to %s: %w", a, v, err)
			}
		}
	}

	return nil
}

func (k *NvmetKeeper) ShowSubsys(ctx context.Context, nqn string, w io.Writer) error {
	snip := k.snip
	ports, err := snip.ListPorts(ctx)
	if err != nil {
		return fmt.Errorf("list ports: %w", err)
	}

	subsys := snip.Subsys(nqn)
	s, err := subsys.Read(ctx)
	if err != nil {
		return fmt.Errorf("read subsys data: %w", err)
	}
	if s == nil {
		return fmt.Errorf("subsys does not exist")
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
		if slices.Contains(attachments, nqn) {
			relevantPorts = append(relevantPorts, v)
		}
	}

	fmt.Fprintf(w, "  subsys %s: \n", s.Nqn)
	fmt.Fprintf(w, "    properties: allow_any_host=%v, serial=%s, model=%s\n", s.AllowAnyHost, s.Serial, s.Model)

	namespaces, err := subsys.ListNamespaces(ctx)
	if err != nil {
		return fmt.Errorf("list namespaces: %w", err)
	}

	if len(namespaces) != 0 {
		fmt.Fprintf(w, "    namespaces:\n")
		for _, nsid := range namespaces {
			n, err := snip.Subsys(s.Nqn).Namespace(nsid).Read(ctx)
			if err != nil {
				return fmt.Errorf("read namespace %s: %w", nsid, err)
			}
			if n == nil {
				return fmt.Errorf("read namespace %s: not found", nsid)
			}
			fmt.Fprintf(w, "      %s: enabled=%v, device=%s uuid=%s\n", n.Nsid, n.Enabled, n.DevicePath, n.DeviceUuid)
		}
	} else {
		fmt.Fprintf(w, "    namespaces: []\n")
	}

	subsysHosts, err := snip.Subsys(s.Nqn).ListAttachedHosts(ctx)
	if err != nil {
		return fmt.Errorf("list subsys host: %w", err)
	}
	if len(subsysHosts) != 0 {
		fmt.Fprintf(w, "    allowed hosts:\n")
		for _, h := range subsysHosts {
			fmt.Fprintf(w, "      %s\n", h)
		}
	} else if s.AllowAnyHost {
		fmt.Fprintf(w, "    allowed hosts: any\n")
	} else {
		fmt.Fprintf(w, "    allowed hosts: []\n")
	}

	if len(relevantPorts) != 0 {
		fmt.Fprintf(w, "    ports:\n")
		for _, h := range relevantPorts {
			fmt.Fprintf(w, "      %s\n", h)
		}
	} else {
		fmt.Fprintf(w, "    ports: []\n")
	}

	return nil
}

func (k *NvmetKeeper) ShowHost(ctx context.Context, nqn string, w io.Writer) error {
	snip := k.snip
	subsystems, err := snip.ListSubsys(ctx)
	if err != nil {
		return fmt.Errorf("list ports: %w", err)
	}

	host := snip.Host(nqn)
	h, err := host.Read(ctx)
	if err != nil {
		return fmt.Errorf("read host data: %w", err)
	}
	if h == nil {
		return fmt.Errorf("host does not exist")
	}

	relevantSubsystems := []string{}

	for _, v := range subsystems {
		subsys := snip.Subsys(v)
		s, err := subsys.Read(ctx)
		if err != nil {
			return fmt.Errorf("read subsys %s: %w", v, err)
		}
		if s == nil {
			return fmt.Errorf("read subsys %s: not found", v)
		}

		allowedHosts, err := subsys.ListAttachedHosts(ctx)
		if err != nil {
			return fmt.Errorf("list subsys %s allowed hosts: %w", v, err)
		}
		if slices.Contains(allowedHosts, nqn) {
			relevantSubsystems = append(relevantSubsystems, v)
		}
	}

	if h.NeedAuth {
		fmt.Fprintf(w, "  host %s:\n", h.Nqn)
		fmt.Fprintf(w, "  dh_group: %s\n", h.DhGroup)
		fmt.Fprintf(w, "  hash_type: %s\n", h.HashType)
		if h.HostKey == "" {
			fmt.Fprintf(w, "  host_key: empty\n")
		} else {
			key, err := nvmet.ParseKey(h.HostKey)
			if err != nil {
				fmt.Fprintf(w, "  host_key: failed to parse: %s\n", err.Error())
			} else {
				fmt.Fprintf(w, "  host_key: type %s, hash_type %s, key_length %d\n", key.Type, key.Hash.Name, len(key.Key))
			}
		}
		if h.ControllerKey == "" {
			fmt.Fprintf(w, "  controller_key: empty\n")
		} else {
			key, err := nvmet.ParseKey(h.ControllerKey)
			if err != nil {
				fmt.Fprintf(w, "  controller_key: failed to parse: %s\n", err.Error())
			} else {
				fmt.Fprintf(w, "  controller_key: type %s, hash_type %s, key_length %d\n", key.Type, key.Hash.Name, len(key.Key))
			}
		}
	} else {
		fmt.Fprintf(w, "  host %s: no auth\n", h.Nqn)
	}

	if len(relevantSubsystems) != 0 {
		fmt.Fprintf(w, "  allowed in subsystems:\n")
		for _, h := range relevantSubsystems {
			fmt.Fprintf(w, "      %s\n", h)
		}
	} else {
		fmt.Fprintf(w, "  allowed in subsystems: []\n")
	}

	return nil
}
