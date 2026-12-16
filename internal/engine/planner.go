package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/vinsmoke-sanji59/openwith/internal/config"
	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/platform"
)

type Planner struct {
	Mgr platform.HandlerManager
}

type PlanOptions struct {
	// Force 允许目标 app 不在候选列表内时仍然生成变更。
	Force bool
	// SkipCandidateCheck 跳过候选校验（URL scheme 没有候选 API）。
	SkipCandidateCheck bool
}

// Build 计算配置文件与系统现状的差异。不修改任何系统状态。
func (p Planner) Build(ctx context.Context, cfg *config.Config, opts PlanOptions) (*domain.Plan, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	plan := &domain.Plan{}
	needsConsent := 0

	for i, e := range cfg.Handlers {
		kind, ok := domain.ParseTargetKind(e.Type)
		if !ok {
			plan.Skipped = append(plan.Skipped, domain.Skip{Target: domain.Target{Kind: kind, Value: e.Value}, Reason: fmt.Sprintf("handlers[%d]: 未知 type", i)})
			continue
		}
		t := domain.Target{Kind: kind, Value: strings.TrimPrefix(e.Value, ".")}

		if domain.IsSensitiveScheme(t) && !opts.Force {
			plan.Skipped = append(plan.Skipped, domain.Skip{Target: t, Reason: "敏感 URL scheme（http/https/mailto 等）默认拒绝写入，确认要改请加 --force"})
			continue
		}

		cur, err := p.Mgr.Get(ctx, t)
		if err != nil {
			plan.Skipped = append(plan.Skipped, domain.Skip{Target: t, Reason: err.Error()})
			continue
		}
		if cur.BundleID == e.App {
			continue
		}

		app := domain.App{BundleID: e.App}
		if !opts.SkipCandidateCheck && t.Kind != domain.KindURLScheme {
			cands, err := p.Mgr.Candidates(ctx, t)
			if err != nil {
				plan.Skipped = append(plan.Skipped, domain.Skip{Target: t, Reason: "候选查询失败: " + err.Error()})
				continue
			}
			found := false
			for _, c := range cands {
				if c.BundleID == e.App {
					app, found = c, true
					break
				}
			}
			if !found && !opts.Force {
				plan.Skipped = append(plan.Skipped, domain.Skip{Target: t, Reason: fmt.Sprintf("%s 不是可打开该类型的应用（用 --force 强制）", e.App)})
				continue
			}
		}

		plan.Changes = append(plan.Changes, domain.Change{Target: t, Before: cur, After: app})
		needsConsent++
	}

	if needsConsent > 0 {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("将修改 %d 项（首次可能需要你在系统弹窗中允许一次）", needsConsent))
	}
	return plan, nil
}
