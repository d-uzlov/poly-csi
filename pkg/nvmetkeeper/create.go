package nvmetkeeper

import (
	"context"
	"fmt"

	"meoe.io/poly-csi/pkg/logs"
	"meoe.io/poly-csi/pkg/utils/nvmet"
)

func (k *NvmetKeeper) PortCreate(ctx context.Context, req nvmet.Port) error {
	l := logs.FromCtx(ctx)
	l.Info("PortCreate", "name", req.Name)
	port := k.snip.Port(req.Name)
	existing, err := port.Read(ctx)
	if err != nil {
		return fmt.Errorf("read port from state: %w", err)
	}
	if existing == nil {
		l.Info("PortCreate: does not exist", "name", req.Name)
		err = port.ConfigurePort(ctx, req)
		if err != nil {
			return fmt.Errorf("configure port: %w", err)
		}
		existing, err = port.Read(ctx)
		if err != nil {
			return fmt.Errorf("re-read port from state: %w", err)
		}
	}

	if *existing != req {
		return fmt.Errorf("state does not match requested value: existing %#v != requested %#v", *existing, req)
	}

	err = k.str.savePort(ctx, *existing)
	if err != nil {
		return fmt.Errorf("save port: %w", err)
	}
	return nil
}

func (k *NvmetKeeper) SubsysCreate(ctx context.Context, req nvmet.Subsys) error {
	l := logs.FromCtx(ctx)
	l.Info("SubsysCreate", "nqn", req.Nqn)
	ss := k.snip.Subsys(req.Nqn)

	existing, err := ss.Read(ctx)
	if err != nil {
		return fmt.Errorf("read subsys from state: %w", err)
	}
	if existing == nil {
		l.Info("SubsysCreate: does not exist", "nqn", req.Nqn)
		err = ss.Configure(ctx, req)
		if err != nil {
			return fmt.Errorf("configure subsys '%s': %w", req.Nqn, err)
		}
		existing, err = ss.Read(ctx)
		if err != nil {
			return fmt.Errorf("re-read subsys from state: %w", err)
		}
	}

	if !nvmet.CheckSubsystemsEquivalent(req, *existing) {
		return fmt.Errorf("state does not match requested value: existing %#v != requested %#v", *existing, req)
	}

	err = k.str.saveSubsystem(ctx, *existing)
	if err != nil {
		return fmt.Errorf("save port: %w", err)
	}

	return nil
}

func (k *NvmetKeeper) NamespaceCreate(ctx context.Context, req nvmet.Ns) error {
	l := logs.FromCtx(ctx)
	l.Info("NamespaceCreate", "nqn", req.Nqn, "nsid", req.Nsid)
	ns := k.snip.Subsys(req.Nqn).Namespace(req.Nsid)
	existing, err := ns.Read(ctx)
	if err != nil {
		return fmt.Errorf("read namespace from state: %w", err)
	}
	if existing == nil {
		l.Info("NamespaceCreate: does not exist", "nqn", req.Nqn, "nsid", req.Nsid)
		err = ns.Configure(ctx, req)
		if err != nil {
			return fmt.Errorf("configure namespace '%s/%s': %w", req.Nqn, req.Nsid, err)
		}
		existing, err = ns.Read(ctx)
		if err != nil {
			return fmt.Errorf("re-read namespace from state: %w", err)
		}
	}

	if !nvmet.CheckNamespaceEquivalent(req, *existing) {
		return fmt.Errorf("state does not match requested value: existing %#v != requested %#v", *existing, req)
	}
	if req.Enabled != existing.Enabled {
		err = ns.SetEnabled(ctx, req.Enabled)
		if err != nil {
			return fmt.Errorf("enable namespace '%s/%s': %w", req.Nqn, req.Nsid, err)
		}
		existing.Enabled = req.Enabled
	}

	err = k.str.saveNamespace(ctx, *existing)
	if err != nil {
		return fmt.Errorf("save port: %w", err)
	}

	return nil
}

func (k *NvmetKeeper) HostCreate(ctx context.Context, req nvmet.Host) error {
	l := logs.FromCtx(ctx)
	l.Info("HostCreate", "nqn", req.Nqn)
	host := k.snip.Host(req.Nqn)
	existing, err := host.Read(ctx)
	if err != nil {
		return fmt.Errorf("read host from state: %w", err)
	}
	if existing == nil {
		l.Info("HostCreate: does not exist", "nqn", req.Nqn)
		err = host.ConfigureHost(ctx, req)
		if err != nil {
			return fmt.Errorf("configure host '%s': %w", req.Nqn, err)
		}
		existing, err = host.Read(ctx)
		if err != nil {
			return fmt.Errorf("re-read host from state: %w", err)
		}
	}

	if !existing.IsEqual(req) {
		// TODO remove secret keys from logs ??
		return fmt.Errorf("state does not match requested value: existing %#v != requested %#v", *existing, req)
	}

	err = k.str.saveHost(ctx, *existing)
	if err != nil {
		return fmt.Errorf("save host: %w", err)
	}

	return nil
}
