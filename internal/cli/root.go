package cli

import (
	"context"
	stderrors "errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	mcerrors "github.com/WillcolsonRx/microcompute/internal/errors"
	"github.com/spf13/cobra"
)

var (
	appVersion = "0.1.0-dev"
	appCommit  = "none"
	appDate    = "unknown"

	flagConfig string
	flagJSON   bool
)

// SetVersionInfo injects build-time version metadata.
func SetVersionInfo(version, commit, date string) {
	appVersion = version
	appCommit = commit
	appDate = date
}

// NewRootCmd constructs the root Cobra command tree.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "microcompute",
		Short: "Your devices. One compute pool.",
		Long: `MicroCompute is a miniature, hardware-aware computational execution layer
that decides whether a workload should execute locally or on one of your
trusted remote devices based on capability, load, network, and transfer cost.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.PersistentFlags().StringVar(&flagConfig, "config", "", "Path to global config file (default ~/.microcompute/config.yaml)")
	root.PersistentFlags().BoolVar(&flagJSON, "json", false, "Emit machine-readable JSON output")

	root.AddCommand(
		newVersionCmd(),
		newDemoCmd(),
		newInitCmd(),
		newDeviceCmd(),
		newDevicesCmd(),
		newDoctorCmd(),
		newBenchmarkCmd(),
		newPlanCmd(),
		newRunCmd(),
		newStatsCmd(),
		newCompletionCmd(),
	)
	return root
}

// Execute runs the CLI with signal-aware cancellation and returns the process exit code.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := NewRootCmd()
	if err := cmd.ExecuteContext(ctx); err != nil {
		var exitErr *mcerrors.ExitError
		if stderrors.As(err, &exitErr) {
			return exitErr.Code
		}
		fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	return 0
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print MicroCompute version information",
		Run: func(cmd *cobra.Command, args []string) {
			if flagJSON {
				_ = writeJSON(cmd.OutOrStdout(), map[string]string{
					"version": appVersion,
					"commit":  appCommit,
					"date":    appDate,
				})
				return
			}
			fmt.Fprintf(cmd.OutOrStdout(), "microcompute %s (commit=%s, built=%s)\n", appVersion, appCommit, appDate)
		},
	}
}

func newCompletionCmd() *cobra.Command {
	return &cobra.Command{
		Use:       "completion [bash|zsh|fish|powershell]",
		Short:     "Generate shell autocompletion scripts",
		ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			root := cmd.Root()
			switch args[0] {
			case "bash":
				return root.GenBashCompletionV2(out, true)
			case "zsh":
				return root.GenZshCompletion(out)
			case "fish":
				return root.GenFishCompletion(out, true)
			case "powershell":
				return root.GenPowerShellCompletionWithDesc(out)
			}
			return nil
		},
	}
}
