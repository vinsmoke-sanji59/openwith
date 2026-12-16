package app

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/report"
)

func newCandidatesCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "candidates <ext|uti>",
		Short: "列出可以打开该目标的全部应用",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := domain.ParseTargetArg(args[0])
			if err != nil {
				return Exit(ExitUsage, err)
			}
			ctx := cmd.Context()
			cands, err := g.manager().Candidates(ctx, t)
			if err != nil {
				return Exit(ExitUnsupported, err)
			}
			cur, _ := g.manager().Get(ctx, t)
			if g.jsonOut {
				return report.BindingsJSON(os.Stdout, map[string]any{
					"target":     t.String(),
					"current":    cur.BundleID,
					"candidates": cands,
				})
			}
			tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "  NAME	BUNDLE ID	PATH")
			for _, a := range cands {
				mark := " "
				if a.BundleID == cur.BundleID {
					mark = "*"
				}
				fmt.Fprintf(tw, "%s %s	%s	%s\n", mark, orUnknown(a.Name), a.BundleID, a.Path)
			}
			return tw.Flush()
		},
	}
}
