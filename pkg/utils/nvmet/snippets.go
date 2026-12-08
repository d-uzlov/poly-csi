package nvmet

import (
	"meoe.io/poly-csi/pkg/transport"
)

type Snippets struct {
	tr   transport.Transport
	conf KernelConfig
}

func NewSnippets(tr transport.Transport) Snippets {
	return Snippets{
		tr:   tr,
		conf: NewKernelConfig(tr, "/sys/kernel/config/nvmet"),
	}
}
