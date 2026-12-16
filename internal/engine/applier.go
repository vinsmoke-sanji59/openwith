package engine

import (
	"context"
	"errors"
	"time"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/platform"
)

type Applier struct {
	Mgr platform.HandlerManager
}

type ApplyOptions struct {
	StopOnDenied bool
	Verify       bool
}

// Apply 串行执行计划，逐项返回结果。系统确认框无法并行交互。
func (a Applier) Apply(ctx context.Context, plan *domain.Plan, opts ApplyOptions, progress func(domain.Result)) []domain.Result {
	results := make([]domain.Result, 0, len(plan.Changes))
	for _, ch := range plan.Changes {
		if err := ctx.Err(); err != nil {
			results = append(results, domain.Result{Change: ch, Outcome: domain.OutcomeSkipped, Err: errors.New("已中断")})
			continue
		}
		r := a.applyOne(ctx, ch, opts)
		results = append(results, r)
		if progress != nil {
			progress(r)
		}
		if opts.StopOnDenied && (r.Outcome == domain.OutcomeDenied || r.Outcome == domain.OutcomeTimeout) {
			reason := errors.New("已被之前的拒绝中止")
			if ctx.Err() != nil {
				reason = errors.New("已中断")
			}
			for _, rest := range plan.Changes[len(results):] {
				results = append(results, domain.Result{Change: rest, Outcome: domain.OutcomeSkipped, Err: reason})
			}
			break
		}
	}
	return results
}

// ApplyOne 执行单项变更（含读回验证），供 `set` 命令与批量流程共用同一套结果语义。
func (a Applier) ApplyOne(ctx context.Context, ch domain.Change, opts ApplyOptions) domain.Result {
	return a.applyOne(ctx, ch, opts)
}

func (a Applier) applyOne(ctx context.Context, ch domain.Change, opts ApplyOptions) domain.Result {
	start := time.Now()
	res := domain.Result{Change: ch}

	setCtx, cancel := platform.WithConsentTimeout(ctx)
	err := a.Mgr.Set(setCtx, ch.Target, ch.After)
	cancel()
	res.Duration = time.Since(start)

	switch {
	case err == nil:
		a.verify(ctx, &res, opts)
	case errors.Is(err, platform.ErrDenied):
		res.Outcome = domain.OutcomeDenied
		res.Err = err
	case errors.Is(err, platform.ErrConsentTimeout):
		// 中断（Ctrl-C）或超时时，系统侧可能已经完成修改：读回确认，避免把「已生效」误报成未生效。
		if a.verify(ctx, &res, opts) {
			res.Err = nil
			return res
		}
		// 系统可能仍在提交，稍等再确认一次。
		time.Sleep(500 * time.Millisecond)
		if a.verify(ctx, &res, opts) {
			res.Err = nil
			return res
		}
		res.Outcome = domain.OutcomeTimeout
		res.Err = err
	default:
		res.Outcome = domain.OutcomeFailed
		res.Err = err
	}
	return res
}

// verify 读回当前状态并写入 res.Outcome；返回是否验证一致。
// 使用脱离取消的上下文：中断后仍然需要读一次真实状态。
func (a Applier) verify(ctx context.Context, res *domain.Result, opts ApplyOptions) bool {
	if !opts.Verify {
		res.Outcome = domain.OutcomeAppliedUnverified
		return false
	}
	vctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	cur, err := a.Mgr.Get(vctx, res.Change.Target)
	if err != nil {
		res.Outcome = domain.OutcomeAppliedUnverified
		res.Err = err
		return false
	}
	if cur.BundleID == res.Change.After.BundleID {
		res.Outcome = domain.OutcomeAppliedVerified
		res.Verified = true
		return true
	}
	res.Outcome = domain.OutcomeAppliedUnverified
	return false
}
