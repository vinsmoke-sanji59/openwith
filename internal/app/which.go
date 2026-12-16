package app

import (
	"fmt"
	"os"

	"encoding/json"
	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

func newWhichCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "which <ext|uti|scheme>",
		Short: "查看某个目标当前的默认处理程序",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := domain.ParseTargetArg(args[0])
			if err != nil {
				return Exit(ExitUsage, err)
			}
			ctx := cmd.Context()
			h, err := g.manager().Get(ctx, t)
			if err != nil {
				return Exit(ExitUnsupported, err)
			}
			cands, candErr := g.manager().Candidates(ctx, t)
			if g.jsonOut {
				payload := map[string]any{
					"target":     t.String(),
					"bundle_id":  h.BundleID,
					"app_name":   h.AppName,
					"app_path":   h.AppPath,
					"source":     string(h.Source),
					"candidates": cands,
				}
				if candErr != nil {
					payload["candidates_error"] = candErr.Error()
				}
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(payload)
			}
			if h.IsNone() {
				fmt.Fprintf(os.Stdout, "%s → (无默认处理程序)\n", t.String())
			} else {
				fmt.Fprintf(os.Stdout, "%s → %s (%s)\n", t.String(), h.AppName, h.BundleID)
				if h.AppPath != "" {
					fmt.Fprintf(os.Stdout, "  path   : %s\n", h.AppPath)
				}
			}
			switch {
			case candErr != nil:
				fmt.Fprintf(os.Stdout, "  候选   : 无法查询（%v）\n", candErr)
			default:
				fmt.Fprintf(os.Stdout, "  候选   : %d 个（openwith candidates %s）\n", len(cands), args[0])
			}
			return nil
		},
	}
}
