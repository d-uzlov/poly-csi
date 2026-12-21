package main

import (
	"fmt"

	"github.com/spf13/cobra"
	"meoe.io/poly-csi/pkg/nvmetkeeper"
)

var stateCmd = &cobra.Command{
	Use:   "state",
	Short: "bulk-manage in-memory state of nvmet",
}

func init() {
	stateCmd.AddCommand(stateShowCmd)
	stateCmd.AddCommand(stateResetAllCmd)
	stateCmd.AddCommand(stateDeleteUnusedHostsCmd)
}

var stateShowCmd = &cobra.Command{
	Use:               "show",
	Short:             "Create nvmet state with given configuration. If requested state already exists, check that existing config matches requested one",
	Args:              cobra.ExactArgs(0),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.ShowState(programCtx, cmd.OutOrStdout())
		if err != nil {
			return fmt.Errorf("ShowState: %w", err)
		}
		return nil
	},
}

var stateResetAllCmd = &cobra.Command{
	Use:               "reset-all",
	Short:             "Reset all nvmet state. Does not touch config on disk",
	Args:              cobra.ExactArgs(0),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.ResetState(programCtx)
		if err != nil {
			return fmt.Errorf("ResetState: %w", err)
		}
		fmt.Println("reset successful")
		return nil
	},
}

var stateDeleteUnusedHostsCmd = &cobra.Command{
	Use:               "delete-unused-hosts",
	Short:             "Delete hosts that are not attached to any subsystem",
	Args:              cobra.ExactArgs(0),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.DeleteUnusedHosts(programCtx)
		if err != nil {
			return fmt.Errorf("DeleteUnusedHosts: %w", err)
		}
		fmt.Println("cleanup successful")
		return nil
	},
}
