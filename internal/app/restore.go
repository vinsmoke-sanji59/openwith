package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/engine"
	"github.com/vinsmoke-sanji59/openwith/internal/report"
	"github.com/vinsmoke-sanji59/openwith/internal/storage"
)

func newRestoreCmd(g *globals) *cobra.Command {
	var (
		only   string
		dryRun bool
		yes    bool
	)
	cmd := &cobra.Command{
		Use:   "restore <snapshot.json>",
		Short: "按快照恢复默认关联（逐条写入并验证）",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			snap, err := storage.Load(args[0])
			if err != nil {
				return Exit(ExitUsage, err)
			}
			mgr := g.manager()
			plan := &domain.Plan{}
			unrecoverable := 0

			for _, e := range snap.Entries {
				t := domain.Target{Kind: domain.TargetKind(strings.ToLower(e.Kind)), Value: strings.TrimPrefix(e.Value, ".")}
				if !matchOnly(only, t) {
					continue
				}
				if ok, reason := e.Restorable(); !ok {
					unrecoverable++
					plan.Skipped = append(plan.Skipped, domain.Skip{Target: t, Reason: reason})
					continue
				}
				cur, gerr := mgr.Get(ctx, t)
				if gerr != nil {
					plan.Skipped = append(plan.Skipped, domain.Skip{Target: t, Reason: gerr.Error()})
					continue
				}
				if cur.BundleID == e.Handler {
					continue // 已经一致
				}
				plan.Changes = append(plan.Changes, domain.Change{
					Target: t,
					Before: cur,
					After:  domain.App{BundleID: e.Handler, Name: e.AppName, Path: e.AppPath},
				})
			}

			if unrecoverable > 0 {
				plan.Warnings = append(plan.Warnings,
					fmt.Sprintf("%d 条无法自动恢复（原本无关联或备份时读取失败），需要手动处理", unrecoverable))
			}
			if plan.Empty() {
				fmt.Fprintln(os.Stdout, "无需恢复：目标状态与快照一致。")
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
			if !yes {
				fmt.Fprintf(os.Stdout, "\n将恢复 %d 项（首次可能弹出系统确认框）。继续？[y/N] ", len(plan.Changes))
				if !confirm() {
					fmt.Fprintln(os.Stdout, "已取消。")
					return nil
				}
			}

			results := engine.Applier{Mgr: mgr}.Apply(ctx, plan, engine.ApplyOptions{StopOnDenied: true, Verify: true}, func(r domain.Result) {
				fmt.Fprintf(os.Stderr, "  → %s %s\n", r.Change.Target.String(), r.Outcome)
			})
			fmt.Fprintln(os.Stdout)
			if err := report.Results(os.Stdout, results); err != nil {
				return err
			}
			fmt.Fprintf(os.Stdout, "\n汇总：%s\n", report.Summary(results))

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
			if ctx.Err() != nil {
				return Exit(ExitInterrupted, nil)
			}
			if code != ExitOK {
				return Exit(code, nil)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&only, "only", "", "只恢复匹配的目标（支持 * 通配）")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "只显示恢复计划，不写入")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "跳过交互确认")
	return cmd
}

func printSkipped(plan *domain.Plan) error {
	if len(plan.Skipped) == 0 {
		return nil
	}
	fmt.Fprintln(os.Stdout, "\n未恢复：")
	for _, s := range plan.Skipped {
		fmt.Fprintf(os.Stdout, "  %s: %s\n", s.Target.String(), s.Reason)
	}
	for _, w := range plan.Warnings {
		fmt.Fprintln(os.Stdout, "注意："+w)
	}
	return nil
}
