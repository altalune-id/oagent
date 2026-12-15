package cli

import (
	"context"

	"github.com/spf13/cobra"

	"altalune.id/oagent/internal/boot"
)

func newMCPCmd(bootServer ServerBootFn) *cobra.Command {
	var orgID string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Serve the setup MCP tools over stdio as the system principal of one org",
		Long: "Serve the setup and read MCP tools over stdin and stdout as the system principal of one org. " +
			"Pass --org-id when several orgs exist; with one org it is picked. Run it with the same configuration as serve; " +
			"mcp.enabled is not needed. Logs and console mail go to stderr, so stdout carries JSON-RPC only.",
		GroupID: "runtime",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rt, err := runtimeFromCtx(cmd.Context())
			if err != nil {
				return err
			}
			app, err := bootServer(cmd.Context(), *rt.cfg, rt.log, boot.WithInstallURL(false), boot.WithMailOutput(cmd.ErrOrStderr()))
			if err != nil {
				return err
			}
			defer func() { _ = app.Close(context.WithoutCancel(cmd.Context())) }()
			return app.RunMCP(cmd.Context(), orgID)
		},
	}
	cmd.Flags().StringVar(&orgID, "org-id", "", "Organization public id; needed when several orgs exist")
	return cmd
}
