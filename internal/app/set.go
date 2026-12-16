package app

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/engine"
	"github.com/vinsmoke-sanji59/openwith/internal/platform"
)

func newSetCmd(g *globals) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "set <ext|uti|scheme> <bundle-id|app-path>",
		Short: "修改单个目标的默认打开方式（首次可能需要系统授权）",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := domain.ParseTargetArg(args[0])
			if err != nil {
				return Exit(ExitUsage, err)
			}
			if domain.IsSensitiveScheme(t) && !force {
				return Exit(ExitUsage,
					fmt.Errorf("%s 是敏感 URL scheme（防误改浏览器/邮件等），默认拒绝；确认要改请加 --force", t.String()))
			}
			ctx := cmd.Context()
			mgr := g.manager()

			app, err := resolveApp(ctx, mgr, t, args[1], force)
			if err != nil {
				return Exit(ExitUsage, err)
			}
			before, gerr := mgr.Get(ctx, t)
			if gerr != nil {
				return Exit(ExitUnsupported, fmt.Errorf("查询当前处理程序失败: %w", gerr))
			}
			if before.BundleID == app.BundleID {
				fmt.Fprintf(os.Stdout, "已一致：%s 已经是 %s，无需修改。\n", t.String(), app.BundleID)
				return nil
			}
			fmt.Fprintf(os.Stderr, "将把 %s 从 %s 改为 %s\n", t.String(), orNone(before.BundleID), app.BundleID)
			fmt.Fprintln(os.Stderr, "若系统弹出确认框，请点击允许（首次写入通常需要，之后同一 helper 会静默）。")

			res := engine.Applier{Mgr: mgr}.ApplyOne(ctx, domain.Change{Target: t, Before: before, After: app},
				engine.ApplyOptions{Verify: true})
			dur := res.Duration.Round(time.Millisecond)

			switch res.Outcome {
			case domain.OutcomeAppliedVerified:
				fmt.Fprintf(os.Stdout, "✅ 已生效并验证（%s）\n", dur)
				return nil
			case domain.OutcomeAppliedUnverified:
				cur, _ := mgr.Get(ctx, t)
				fmt.Fprintf(os.Stdout, "⚠️  已提交但未能确认一致（当前 %s，耗时 %s）\n", orNone(cur.BundleID), dur)
				return Exit(ExitPartialFail, nil)
			case domain.OutcomeDenied:
				fmt.Fprintln(os.Stderr, "✋ 你在系统弹窗中拒绝了本次修改，系统状态未改变。")
				return Exit(ExitDenied, nil)
			case domain.OutcomeTimeout:
				fmt.Fprintln(os.Stderr, "⏱  等待确认超时：结果未确认（系统可能已改）。用 `openwith which` 复核。")
				return Exit(ExitDenied, nil)
			default:
				if errors.Is(res.Err, platform.ErrUnsupported) {
					return Exit(ExitUnsupported, res.Err)
				}
				return Exit(ExitPartialFail, res.Err)
			}
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "跳过候选校验，并允许修改敏感 URL scheme")
	return cmd
}

func orNone(s string) string {
	if s == "" {
		return "(无)"
	}
	return s
}
