// Package cmd holds the program's run modes.
package cmd

import "github.com/spf13/cobra"

// Execute runs the command named on the command line.
func Execute() error {
	root := &cobra.Command{
		Use:          "alert-engine",
		Short:        "Watches the market for traders' rules and tells each of them once",
		SilenceUsage: true,
	}
	root.AddCommand(serveCommand(), keepCommand())
	return root.Execute()
}
