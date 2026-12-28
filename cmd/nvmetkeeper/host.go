package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"meoe.io/poly-csi/pkg/nvmetkeeper"
	"meoe.io/poly-csi/pkg/utils/nvmet"
)

var hostCmd = &cobra.Command{
	Use:   "host",
	Short: "manage nvmet hosts",
	Long: `Hosts are expected to be immutable most of the time, so there are currently no commands to alter host state or delete them.
Separate commands for host state update and deletion may be added in the future.`,
}

var hostOpts = HostAuthOptions{
	HashType: "hmac(sha256)",
	DhGroup:  "ffdhe2048",
}

func init() {
	hostCreateNoAuthCmd.PersistentFlags().StringVar(&hostOpts.Nqn, "host-nqn", "", "")
	Check(hostCreateNoAuthCmd.MarkPersistentFlagRequired("host-nqn"))
	Check(hostCreateNoAuthCmd.RegisterFlagCompletionFunc("host-nqn", singleCompletion(listHosts)))

	hostDeleteCmd.PersistentFlags().StringVar(&hostOpts.Nqn, "host-nqn", "", "")
	Check(hostDeleteCmd.MarkPersistentFlagRequired("host-nqn"))
	Check(hostDeleteCmd.RegisterFlagCompletionFunc("host-nqn", singleCompletion(listHosts)))
	hostDeleteCmd.PersistentFlags().BoolVar(&force, "force", false, "delete even if still used")

	hostShowCmd.PersistentFlags().StringVar(&hostOpts.Nqn, "host-nqn", "", "")
	Check(hostShowCmd.MarkPersistentFlagRequired("host-nqn"))
	Check(hostShowCmd.RegisterFlagCompletionFunc("host-nqn", singleCompletion(listHosts)))

	BindFlags(hostCreateSecureCmd, &hostOpts)
	Check(hostCreateSecureCmd.RegisterFlagCompletionFunc("host-nqn", singleCompletion(listHosts)))
	Check(hostCreateSecureCmd.RegisterFlagCompletionFunc("hash-type", cobra.FixedCompletions([]cobra.Completion{"hmac(sha256)", "hmac(sha384)", "hmac(sha512)"}, cobra.ShellCompDirectiveNoFileComp)))
	Check(hostCreateSecureCmd.RegisterFlagCompletionFunc("dh-group", cobra.FixedCompletions([]cobra.Completion{"0", "ffdhe2048", "ffdhe3072", "ffdhe4096", "ffdhe6144", "ffdhe8192"}, cobra.ShellCompDirectiveNoFileComp)))

	hostCmd.AddCommand(hostCreateNoAuthCmd)
	hostCmd.AddCommand(hostCreateSecureCmd)
	hostCmd.AddCommand(hostShowCmd)
	hostCmd.AddCommand(hostDeleteCmd)
}

func listHosts(toComplete string) ([]string, error) {
	snip := nvmet.NewSnippets(localExec)

	list, err := snip.ListHosts(programCtx)
	if err != nil {
		return nil, err
	}
	result := []string{}
	for _, v := range list {
		if strings.HasPrefix(v, toComplete) {
			result = append(result, v)
		}
	}
	return result, nil
}

type HostAuthOptions struct {
	Nqn           string `flag:"host-nqn" usage:"" required:"true" complete:"-"`
	HostKey       string `flag:"host-key" usage:"" required:"true"`
	ControllerKey string `flag:"controller-key" usage:"" required:"true"`
	HashType      string `flag:"hash-type" usage:"" required:"true" complete:"-"`
	DhGroup       string `flag:"dh-group" usage:"" required:"true" complete:"-"`
}

var hostCreateNoAuthCmd = &cobra.Command{
	Use:               "create-no-auth --host-nqn nqn",
	Short:             "Create nvmet host with given name. If requested host already exists, check that existing config matches requested one",
	Example:           `nvmet_keeper host create --host-nqn nqn.2014-08.org.com.example:machine`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		c := nvmet.Host{
			Nqn:      hostOpts.Nqn,
			NeedAuth: false,
		}
		err := c.Validate()
		if err != nil {
			return fmt.Errorf("input validation: %w", err)
		}
		err = k.HostCreate(programCtx, c)
		if err != nil {
			return fmt.Errorf("HostCreate: %w", err)
		}
		fmt.Println("created host", c.Nqn)
		return nil
	},
}

var hostCreateSecureCmd = &cobra.Command{
	Use:   "create-auth --host-nqn nqn --host-key key --controller-key key --hash-type type --dh-group group",
	Short: "Create nvmet host with given auth configuration. If requested host already exists, check that existing config matches requested one",
	Example: `
nvmet_keeper host create --host-nqn nqn.2014-08.org.com.example:machine --host-key qwe --controller-key key --hash-type type --dh-group group

- host_key and controller_key can be generated using 'nvme gen-dhchap-key'.
- hash_type must be a value supported by your Linux kernel. For example: hmac(sha256), hmac(sha384), hmac(sha512)
- dh_group must be a value supported by your Linux kernel. For example: 0, ffdhe2048, ffdhe3072, ffdhe4096, ffdhe6144, ffdhe8192
`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		c := nvmet.Host{
			Nqn:           hostOpts.Nqn,
			NeedAuth:      true,
			HostKey:       hostOpts.HostKey,
			ControllerKey: hostOpts.ControllerKey,
			HashType:      hostOpts.HashType,
			DhGroup:       hostOpts.DhGroup,
		}
		err := c.Validate()
		if err != nil {
			return fmt.Errorf("input validation: %w", err)
		}
		err = k.HostCreate(programCtx, c)
		if err != nil {
			return fmt.Errorf("HostCreate: %w", err)
		}
		fmt.Println("created host", c.Nqn)
		return nil
	},
}

var hostShowCmd = &cobra.Command{
	Use:               "show --host-nqn nqn",
	Short:             "Show detailed info about host",
	Example:           `nvmet_keeper host show --host-nqn nqn.2014-08.org.com.example:machine`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.ShowHost(programCtx, hostOpts.Nqn, cmd.OutOrStdout())
		if err != nil {
			return fmt.Errorf("ShowHost: %w", err)
		}
		return nil
	},
}

var hostDeleteCmd = &cobra.Command{
	Use:               "delete --host-nqn nqn",
	Short:             "Delete nvmet host with given name. If host does not exist, command finished without an error.",
	Example:           `nvmet_keeper host delete --host-nqn nqn.2014-08.org.com.example:machine`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.HostDelete(programCtx, hostOpts.Nqn, force)
		if err != nil {
			return fmt.Errorf("HostDelete: %w", err)
		}
		fmt.Println("deleted host", hostOpts.Nqn)
		return nil
	},
}
