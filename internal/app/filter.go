package app

import (
	"fmt"
	"path"
	"strings"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

// matchOnly 判断某个目标是否命中 --only 模式。
// 支持精确匹配（md / .md / extension:md）和通配（*.png / public.*）。
func matchOnly(pattern string, t domain.Target) bool {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return true
	}
	targets := []string{t.String(), t.Value, "." + t.Value}
	for _, s := range targets {
		if p == s {
			return true
		}
		if ok, err := path.Match(p, s); err == nil && ok {
			return true
		}
	}
	// 无通配符时退化为子串匹配，便于 --only md 命中 net.daringfireball.markdown
	if !strings.ContainsAny(p, "*?[") {
		return strings.Contains(strings.ToLower(t.String()), strings.ToLower(p))
	}
	return false
}

// filterPlan 只保留命中 --only 的变更；被过滤掉的项不进入 Skipped（用户主动排除）。
func filterPlan(plan *domain.Plan, only string) *domain.Plan {
	if only == "" || plan == nil {
		return plan
	}
	out := &domain.Plan{}
	for _, w := range plan.Warnings {
		if strings.HasPrefix(w, "将修改") {
			continue // 过滤后重新计数
		}
		out.Warnings = append(out.Warnings, w)
	}
	for _, c := range plan.Changes {
		if matchOnly(only, c.Target) {
			out.Changes = append(out.Changes, c)
		}
	}
	for _, s := range plan.Skipped {
		if matchOnly(only, s.Target) {
			out.Skipped = append(out.Skipped, s)
		}
	}
	if len(out.Changes) > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("将修改 %d 项（首次可能需要你在系统弹窗中允许一次）", len(out.Changes)))
	}
	return out
}

// filterResults 用于 restore 的 --only。
func matchEntryOnly(pattern, kind, value string) bool {
	return matchOnly(pattern, domain.Target{Kind: domain.TargetKind(kind), Value: value})
}
