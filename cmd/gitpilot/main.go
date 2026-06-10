package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/viduragunawardana/gitpilot/internal/session"
	"github.com/viduragunawardana/gitpilot/internal/tui"
)

func main() {
	root := &cobra.Command{
		Use:   "gitpilot",
		Short: "AI-aware git auto-branching and audit trail",
		RunE: func(cmd *cobra.Command, args []string) error {
			return tui.Run()
		},
	}

	startCmd := &cobra.Command{
		Use:   "start",
		Short: "Start a new session and create an gitpilot/* branch",
		RunE: func(cmd *cobra.Command, args []string) error {
			name, _ := cmd.Flags().GetString("name")
			sess, err := session.Start(".", name)
			if err != nil {
				return err
			}
			fmt.Printf("Session started on branch: %s\n", sess.Branch)
			return nil
		},
	}
	startCmd.Flags().StringP("name", "n", "", "Branch name (default: timestamp)")

	endCmd := &cobra.Command{
		Use:   "end",
		Short: "End the current session",
		RunE: func(cmd *cobra.Command, args []string) error {
			return session.End(".")
		},
	}

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show current session info",
		RunE: func(cmd *cobra.Command, args []string) error {
			return session.Status(".")
		},
	}

	runCmd := &cobra.Command{
		Use:   "run",
		Short: "Start a session and watch for changes (auto-commit)",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := session.Load(".")
			if err != nil {
				sess, err := session.Start(".", "")
				if err != nil {
					return err
				}
				fmt.Printf("Session started on branch: %s\n", sess.Branch)
			}
			return session.Watch(".", func(sha string, files, ins, del int) {})
		},
	}

	root.AddCommand(startCmd, endCmd, statusCmd, runCmd)

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
