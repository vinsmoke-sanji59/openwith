package app

import (
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/report"
)

func newLsCmd(g *globals) *cobra.Command {
	var (
		kindFlag  string
		appFilter string
		extOnly   bool
		showUTI   bool
	)
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "列出所有有默认处理程序的关联",
		RunE: func(cmd *cobra.Command, args []string) error {
			bs, err := g.manager().ListBindings(cmd.Context())
			if err != nil {
				return Exit(ExitUnsupported, err)
			}
			out := make([]domain.Binding, 0, len(bs))
			for _, b := range bs {
				if kindFlag != "" && !strings.EqualFold(kindFlag, b.Kind) {
					continue
				}
				if appFilter != "" && !strings.Contains(strings.ToLower(b.BundleID), strings.ToLower(appFilter)) {
					continue
				}
				if extOnly && len(b.Extensions) == 0 {
					continue
				}
				out = append(out, b)
			}
			extOf := func(b domain.Binding) string {
				if len(b.Extensions) > 0 {
					return b.Extensions[0]
				}
				return ""
			}
			sort.Slice(out, func(i, j int) bool {
				ei, ej := extOf(out[i]), extOf(out[j])
				if (ei == "") != (ej == "") {
					return ei != "" // 有扩展名的排在前面
				}
				if ei != ej {
					return ei < ej
				}
				return out[i].UTI < out[j].UTI
			})
			if g.jsonOut {
				return report.BindingsJSON(os.Stdout, out)
			}
			return report.Bindings(os.Stdout, out, showUTI)
		},
	}
	cmd.Flags().StringVar(&kindFlag, "kind", "", "按类型过滤：extension / uti / url_scheme")
	cmd.Flags().StringVar(&appFilter, "app", "", "按 bundle id 片段过滤")
	cmd.Flags().BoolVar(&extOnly, "ext-only", false, "只显示有扩展名映射的项")
	cmd.Flags().BoolVar(&showUTI, "uti", false, "显示 UTI 列")
	return cmd
}
