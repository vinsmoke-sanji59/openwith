package app

import (
	"encoding/json"
	"os"
	"sort"

	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/report"
)

func newAuditCmd(g *globals) *cobra.Command {
	var topN int
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "统计默认关联分布，并列出指向已不可用应用的绑定",
		RunE: func(cmd *cobra.Command, args []string) error {
			bs, err := g.manager().ListBindings(cmd.Context())
			if err != nil {
				return Exit(ExitUnsupported, err)
			}
			counts := map[string]*report.AppCount{}
			var stale []domain.Binding
			for _, b := range bs {
				c, ok := counts[b.BundleID]
				if !ok {
					c = &report.AppCount{BundleID: b.BundleID, AppName: b.AppName}
					counts[b.BundleID] = c
				}
				c.Count++
				if b.Stale {
					stale = append(stale, b)
				}
			}
			top := make([]report.AppCount, 0, len(counts))
			for _, c := range counts {
				top = append(top, *c)
			}
			sort.Slice(top, func(i, j int) bool { return top[i].Count > top[j].Count })
			if topN > 0 && len(top) > topN {
				top = top[:topN]
			}
			sum := report.AuditSummary{
				TotalBindings: len(bs),
				TotalApps:     len(counts),
				Stale:         stale,
				Top:           top,
			}
			if g.jsonOut {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(sum)
			}
			return report.Audit(os.Stdout, sum)
		},
	}
	cmd.Flags().IntVar(&topN, "top", 10, "显示覆盖最多的 N 个应用")
	return cmd
}
