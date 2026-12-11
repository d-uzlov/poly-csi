package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"meoe.io/poly-csi/pkg/logs"
	"meoe.io/poly-csi/pkg/transport/localexec"
)

var (
	configFolder   string
	force          bool
	verbose        bool
	useSudo        bool
	loggerInstance *logs.Instance

	localExec  = localexec.New(localexec.Config{})
	programCtx context.Context
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	programCtx = logs.NewCtx(ctx, loggerInstance)

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var rootCmd = &cobra.Command{
	Use:           "nvmet_keeper",
	Short:         "nvmet_keeper CLI",
	Long:          "",
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return nil
	},
}

func init() {
	// flags that should be available to all subcommands
	rootCmd.PersistentFlags().StringVar(&configFolder, "config-folder", "/etc/nvmet_keeper", "path to config folder")
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "enable verbose logs")
	// users must invoke nvmet_keeper using sudo instead of requesting per-operation sudo
	// rootCmd.PersistentFlags().BoolVar(&useSudo, "use-sudo", false, "run commands with sudo")

	logLevel := "none"
	if verbose {
		logLevel = "debug"
	}
	loggerInstance = logs.Config{
		LogLevel:        logLevel,
		EchoCommands:    true,
		ConfirmMicroOps: true,
	}.MakeInstance()

	rootCmd.AddCommand(portCmd)
	rootCmd.AddCommand(subsysCmd)
	rootCmd.AddCommand(namespaceCmd)
	rootCmd.AddCommand(configCmd)
	rootCmd.AddCommand(hostCmd)
	rootCmd.AddCommand(stateCmd)
	rootCmd.AddCommand(compareCmd)
}
