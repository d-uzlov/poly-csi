package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"meoe.io/poly-csi/pkg/logs"
	"meoe.io/poly-csi/pkg/nvmetkeeper"
	"meoe.io/poly-csi/pkg/transport/localexec"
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
		ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer cancel()

		localExec := localexec.New(localexec.Config{})

		ctx = logs.NewCtx(ctx, loggerInstance)

		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.ShowState(ctx, os.Stdout)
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
		ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer cancel()

		localExec := localexec.New(localexec.Config{})

		ctx = logs.NewCtx(ctx, loggerInstance)

		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.ResetState(ctx)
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
		ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer cancel()

		localExec := localexec.New(localexec.Config{})

		ctx = logs.NewCtx(ctx, loggerInstance)

		saveState := true
		k := nvmetkeeper.New(localExec, configFolder, useSudo, saveState)
		err := k.DeleteUnusedHosts(ctx)
		if err != nil {
			return fmt.Errorf("DeleteUnusedHosts: %w", err)
		}
		fmt.Println("cleanup successful")
		return nil
	},
}
