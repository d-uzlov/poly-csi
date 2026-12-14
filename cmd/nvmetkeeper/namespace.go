package main

import (
	"fmt"
	"reflect"
	"strconv"

	"github.com/spf13/cobra"
	"meoe.io/poly-csi/pkg/nvmetkeeper"
	"meoe.io/poly-csi/pkg/utils/nvmet"
)

type namespaceOptions struct {
	Nsid          int    `flag:"nsid" usage:"" required:"true"`
	DevicePath    string `flag:"device-path" usage:"" required:"true"`
	NamespaceUuid string `flag:"uuid" usage:"[optional] Predefined UUID value for namespace" required:"false"`
	NamespaceGuid string `flag:"guid" usage:"[optional] Predefined GUID value for namespace" required:"false"`
}

var nsOpts = namespaceOptions{
	Nsid: 1,
}

func init() {
	BindFlags(namespaceCreateCmd, &nsOpts)
	registerStringFlag(namespaceCreateCmd, &subsysNqn, "subsys-nqn", "", singleCompletion(listSubsys))
}

func BindFlags(cmd *cobra.Command, opts any) {
	v := reflect.ValueOf(opts).Elem()
	t := v.Type()

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		name := field.Tag.Get("flag")
		if name == "" {
			continue
		}
		usage := field.Tag.Get("usage")

		switch ptr := v.Field(i).Addr().Interface().(type) {
		case *string:
			cmd.PersistentFlags().StringVar(ptr, name, *ptr, usage)
		case *bool:
			cmd.PersistentFlags().BoolVar(ptr, name, *ptr, usage)
		case *int:
			cmd.PersistentFlags().IntVar(ptr, name, *ptr, usage)
		}

		if field.Tag.Get("required") == "true" {
			_ = cmd.MarkPersistentFlagRequired(name)
		}
	}
}

var namespaceCreateCmd = &cobra.Command{
	Use:               "add-ns --subsys-nqn nqn --device-path path --uuid uuid --guid uuid",
	Short:             "Create nvmet namespace with given configuration. If requested namespace already exists, check that existing config matches requested one",
	Example:           `nvmet_keeper subsys add-ns --subsys-nqn nqn.2014-08.org.com.example:subsys --nsid 1 device-path /dev/null --uuid dbf6502b-6dc5-49ec-b983-791c8e05311b`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		c := nvmet.Ns{
			Nqn:        subsysNqn,
			Nsid:       strconv.Itoa(nsOpts.Nsid),
			DevicePath: nsOpts.DevicePath,
			DeviceUuid: nsOpts.NamespaceUuid,
			DeviceGuid: nsOpts.NamespaceGuid,
			Enabled:    true,
		}
		err := c.Validate()
		if err != nil {
			return fmt.Errorf("input validation: %w", err)
		}
		err = k.NamespaceCreate(programCtx, c)
		if err != nil {
			return fmt.Errorf("CreateNamespace: %w", err)
		}
		fmt.Println("created namespace", c.Nqn)
		return nil
	},
}
