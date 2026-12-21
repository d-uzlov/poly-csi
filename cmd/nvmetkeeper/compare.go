package main

import (
	"fmt"

	"github.com/spf13/cobra"
	"meoe.io/poly-csi/pkg/nvmetkeeper"
)

var compareCmd = &cobra.Command{
	Use:   "compare",
	Short: "bulk-manage in-memory state of nvmet",
}

func init() {
	compareCmd.AddCommand(compareHostCmd)
	compareCmd.AddCommand(comparePortCmd)
	compareCmd.AddCommand(compareSubsysCmd)
	compareCmd.AddCommand(compareAllCmd)
}

var compareHostCmd = &cobra.Command{
	Use:               "host",
	Aliases:           []string{"hosts"},
	Short:             "Compare current nvmet state with values saved in config",
	Args:              cobra.ExactArgs(0),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.CompareHostState(programCtx, cmd.OutOrStdout())
		if err != nil {
			return fmt.Errorf("CompareHostState: %w", err)
		}
		return nil
	},
}

var comparePortCmd = &cobra.Command{
	Use:               "port",
	Aliases:           []string{"ports"},
	Short:             "Compare current nvmet state with values saved in config",
	Args:              cobra.ExactArgs(0),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.ComparePortState(programCtx, cmd.OutOrStdout())
		if err != nil {
			return fmt.Errorf("ComparePortState: %w", err)
		}
		return nil
	},
}

var compareSubsysCmd = &cobra.Command{
	Use:               "subsys",
	Aliases:           []string{"subsystems"},
	Short:             "Compare current nvmet state with values saved in config",
	Args:              cobra.ExactArgs(0),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.CompareSubsysState(programCtx, cmd.OutOrStdout())
		if err != nil {
			return fmt.Errorf("CompareSubsysState: %w", err)
		}
		return nil
	},
}

var compareAllCmd = &cobra.Command{
	Use:               "all",
	Short:             "Compare current nvmet state with values saved in config",
	Args:              cobra.ExactArgs(0),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.ComparePortState(programCtx, cmd.OutOrStdout())
		if err != nil {
			return fmt.Errorf("ComparePortState: %w", err)
		}
		err = k.CompareHostState(programCtx, cmd.OutOrStdout())
		if err != nil {
			return fmt.Errorf("CompareHostState: %w", err)
		}
		err = k.CompareSubsysState(programCtx, cmd.OutOrStdout())
		if err != nil {
			return fmt.Errorf("CompareSubsysState: %w", err)
		}
		return nil
	},
}
