package app

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/config"
	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/engine"
	"github.com/vinsmoke-sanji59/openwith/internal/report"
)

func newApplyCmd(g *globals) *cobra.Command {
	var (
		dryRun bool
		yes    bool
		force  bool
		only   string
	)
	cmd := &cobra.Command{
		Use:   "apply [config.yaml]",
		Short: "按配置把差异逐条写入系统（首次可能需要系统授权）",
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
			ctx := cmd.Context()
			mgr := g.manager()
			plan, err := engine.Planner{Mgr: mgr}.Build(ctx, cfg, engine.PlanOptions{Force: force})
			if err != nil {
				return Exit(ExitUsage, err)
			}
			plan = filterPlan(plan, only)
			if plan.Empty() {
				fmt.Fprintln(os.Stdout, "配置与系统一致（或 --only 过滤后无变更），无需修改。")
				if err := printSkipped(plan); err != nil {
					return err
				}
				return nil
			}
			if err := report.Plan(os.Stdout, plan); err != nil {
				return err
			}
			if dryRun {
				return nil
			}
			if !yes && cfg.Defaults.RequireConfirm {
				fmt.Fprintf(os.Stdout, "\n将执行 %d 项修改（首次可能弹出系统确认框，之后静默）。继续？[y/N] ", len(plan.Changes))
				if !confirm() {
					fmt.Fprintln(os.Stdout, "已取消。")
					return nil
				}
			}

			results := engine.Applier{Mgr: mgr}.Apply(ctx, plan, engine.ApplyOptions{
				StopOnDenied: cfg.Defaults.StopOnDenied,
				Verify:       true,
			}, func(r domain.Result) {
				fmt.Fprintf(os.Stderr, "  → %s %s\n", r.Change.Target.String(), r.Outcome)
			})
			fmt.Fprintln(os.Stdout)
			if err := report.Results(os.Stdout, results); err != nil {
				return err
			}
			fmt.Fprintf(os.Stdout, "\n汇总：%s\n", report.Summary(results))

			if ctx.Err() != nil {
				done, left := 0, 0
				for _, r := range results {
					if r.Outcome == domain.OutcomeSkipped {
						left++
					} else {
						done++
					}
				}
				fmt.Fprintf(os.Stdout, "已中断：%d 项已执行，%d 项未执行（已执行的不会回滚）\n", done, left)
				return Exit(ExitInterrupted, nil)
			}

			code := ExitOK
			for _, r := range results {
				switch r.Outcome {
				case domain.OutcomeDenied, domain.OutcomeTimeout:
					code = ExitDenied
				case domain.OutcomeFailed, domain.OutcomeAppliedUnverified:
					if code == ExitOK {
						code = ExitPartialFail
					}
				}
			}
			if code != ExitOK {
				return Exit(code, nil)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "只显示计划，不执行")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "跳过交互确认")
	cmd.Flags().BoolVar(&force, "force", false, "允许目标 app 不在候选列表内")
	cmd.Flags().StringVar(&only, "only", "", "只执行匹配的目标（支持 * 通配）")
	return cmd
}

func confirm() bool {
	sc := bufio.NewScanner(os.Stdin)
	if !sc.Scan() {
		return false
	}
	ans := strings.ToLower(strings.TrimSpace(sc.Text()))
	return ans == "y" || ans == "yes"
}
