package shrnvmetkeeper

import (
	"context"

	"meoe.io/poly-csi/pkg/transport"
	"meoe.io/poly-csi/pkg/utils/nvmet"
)

var nvmetKeeperCmd = []string{"nvmet_keeper"}

type Snippets struct {
	tr transport.Transport
}

func NewSnippets(tr transport.Transport) *Snippets {
	return &Snippets{
		tr: tr,
	}
}

func (s *Snippets) SubsysCreate(ctx context.Context, c nvmet.Subsys) error {
	cmd := append(nvmetKeeperCmd, "subsys", "create", "--subsys-nqn", c.Nqn)
	if c.AllowAnyHost {
		cmd = append(cmd, "--allow-any-host")
	}
	return transport.CheckedRun(ctx, s.tr, cmd)
}

func (s *Snippets) SubsysPublish(ctx context.Context, nqn string, port string) error {
	cmd := append(nvmetKeeperCmd, "subsys", "publish", "--subsys-nqn", nqn, "--port", port)
	return transport.CheckedRun(ctx, s.tr, cmd)
}

func (s *Snippets) SubsysAddNs(ctx context.Context, c nvmet.Ns) error {
	cmd := append(nvmetKeeperCmd, "subsys", "add-ns", "--subsys-nqn", c.Nqn, "--nsid", c.Nsid, "--device-path", c.DevicePath)
	return transport.CheckedRun(ctx, s.tr, cmd)
}

func (s *Snippets) SubsysUnpublish(ctx context.Context, nqn string, port string) error {
	cmd := append(nvmetKeeperCmd, "subsys", "unpublish", "--subsys-nqn", nqn, "--port", port)
	return transport.CheckedRun(ctx, s.tr, cmd)
}

func (s *Snippets) SubsysDelete(ctx context.Context, nqn string) error {
	cmd := append(nvmetKeeperCmd, "subsys", "delete", "--subsys-nqn", nqn)
	return transport.CheckedRun(ctx, s.tr, cmd)
}

func (s *Snippets) SubsysAllow(ctx context.Context, subsysNqn string, hostNqn string) error {
	cmd := append(nvmetKeeperCmd, "subsys", "allow", "--subsys-nqn", subsysNqn, "--host-nqn", hostNqn)
	return transport.CheckedRun(ctx, s.tr, cmd)
}

func (s *Snippets) SubsysDisallow(ctx context.Context, subsysNqn string, hostNqn string) error {
	cmd := append(nvmetKeeperCmd, "subsys", "disallow", "--subsys-nqn", subsysNqn, "--host-nqn", hostNqn)
	return transport.CheckedRun(ctx, s.tr, cmd)
}

func (s *Snippets) HostCreateFree(ctx context.Context, nqn string) error {
	cmd := append(nvmetKeeperCmd, "host", "create-no-auth", "--host-nqn", nqn)
	return transport.CheckedRun(ctx, s.tr, cmd)
}

func (s *Snippets) HostCreateWithAuth(ctx context.Context, c nvmet.Host) error {
	cmd := append(nvmetKeeperCmd, "host", "create-auth",
		"--host-nqn", c.Nqn,
		"--host-key", c.HostKey,
		"--controller-key", c.ControllerKey,
		"--hash-type", c.HashType,
		"--dh-group", c.DhGroup,
	)
	return transport.CheckedRun(ctx, s.tr, cmd)
}

func (s *Snippets) HostDelete(ctx context.Context, nqn string) error {
	cmd := append(nvmetKeeperCmd, "host", "delete", "--host-nqn", nqn)
	return transport.CheckedRun(ctx, s.tr, cmd)
}
