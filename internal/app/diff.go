package app

import (
	"encoding/json"
	"os"

	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/config"
	"github.com/vinsmoke-sanji59/openwith/internal/engine"
	"github.com/vinsmoke-sanji59/openwith/internal/report"
)

func newDiffCmd(g *globals) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "diff [config.yaml]",
		Short: "显示配置期望状态与系统当前状态的差异（只读）",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := g.configFile()
			if len(args) == 1 {
				path = args[0]
			}
			cfg, err := config.Load(path)
			if err != nil {
				return Exit(ExitUsage, err)
			}
			plan, err := engine.Planner{Mgr: g.manager()}.Build(cmd.Context(), cfg, engine.PlanOptions{Force: force})
			if err != nil {
				return Exit(ExitUsage, err)
			}
			if g.jsonOut {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(plan)
			}
			if plan.Empty() {
				os.Stdout.WriteString("配置与系统一致。\n")
				for _, w := range plan.Warnings {
					os.Stdout.WriteString("注意：" + w + "\n")
				}
				return nil
			}
			return report.Plan(os.Stdout, plan)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "允许目标 app 不在候选列表内")
	return cmd
}
