package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

func primaryExtension(b domain.Binding) string {
	if len(b.Extensions) > 0 {
		if e := b.Extensions[0]; e != "" {
			return "." + e
		}
	}
	return "-"
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// Bindings 输出列表（表格）。
func Bindings(w io.Writer, bs []domain.Binding, showUTI bool) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	if showUTI {
		fmt.Fprintln(tw, "EXT\tUTI\tAPP\tSOURCE\tSTALE")
	} else {
		fmt.Fprintln(tw, "EXT\tAPP\tSOURCE\tSTALE")
	}
	for _, b := range bs {
		stale := ""
		if b.Stale {
			stale = "stale"
		}
		app := orDash(b.AppName)
		if b.BundleID != "" && b.AppName != b.BundleID {
			app = fmt.Sprintf("%s (%s)", orDash(b.AppName), b.BundleID)
		}
		if showUTI {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", primaryExtension(b), b.UTI, app, orDash(b.Source), stale)
		} else {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", primaryExtension(b), app, orDash(b.Source), stale)
		}
	}
	return tw.Flush()
}

// BindingsJSON 输出任意切片为 JSON。
func BindingsJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// Plan 输出差异计划。
func Plan(w io.Writer, p *domain.Plan) error {
	if p == nil {
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "TARGET\tCURRENT\tDESIRED")
	for _, c := range p.Changes {
		cur := orDash(c.Before.BundleID)
		if cur == "-" {
			cur = "(无)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", c.Target.String(), cur, c.After.BundleID)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if len(p.Skipped) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "跳过：")
		for _, s := range p.Skipped {
			fmt.Fprintf(w, "  %s: %s\n", s.Target.String(), s.Reason)
		}
	}
	for _, warn := range p.Warnings {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "注意："+warn)
	}
	return nil
}

// Results 输出执行结果。
func Results(w io.Writer, rs []domain.Result) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "TARGET\tDESIRED\tOUTCOME\t耗时")
	for _, r := range rs {
		dur := "-"
		if r.Duration > 0 {
			dur = r.Duration.Round(10 * time.Millisecond).String()
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.Change.Target.String(), r.Change.After.BundleID, r.Outcome, dur)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	failed := 0
	for _, r := range rs {
		if r.Err != nil {
			failed++
		}
	}
	if failed > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "错误详情：")
		for _, r := range rs {
			if r.Err != nil {
				fmt.Fprintf(w, "  %s: %s\n", r.Change.Target.String(), r.Err)
			}
		}
	}
	return nil
}

// Summary 返回按 Outcome 分组的计数（按名称排序）。
func Summary(rs []domain.Result) string {
	counts := map[domain.Outcome]int{}
	for _, r := range rs {
		counts[r.Outcome]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, string(k))
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, counts[domain.Outcome(k)]))
	}
	return strings.Join(parts, " ")
}

// AuditSummary 是 audit 命令的输出。
type AuditSummary struct {
	TotalBindings int              `json:"total_bindings"`
	TotalApps     int              `json:"total_apps"`
	Stale         []domain.Binding `json:"stale"`
	Top           []AppCount       `json:"top"`
}

type AppCount struct {
	BundleID string `json:"bundle_id"`
	AppName  string `json:"app_name"`
	Count    int    `json:"count"`
}

// Audit 输出审计摘要。
func Audit(w io.Writer, sum AuditSummary) error {
	fmt.Fprintf(w, "关联总数：%d\n应用总数：%d\n", sum.TotalBindings, sum.TotalApps)
	if len(sum.Top) > 0 {
		fmt.Fprintln(w, "\n覆盖最多的应用：")
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		for _, a := range sum.Top {
			fmt.Fprintf(tw, "  %s\t%s\t%d\n", orDash(a.AppName), a.BundleID, a.Count)
		}
		tw.Flush()
	}
	if len(sum.Stale) > 0 {
		fmt.Fprintf(w, "\n指向已不可用应用的关联：%d 条\n", len(sum.Stale))
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		for _, b := range sum.Stale {
			fmt.Fprintf(tw, "  %s\t%s\n", primaryExtension(b), b.BundleID)
		}
		tw.Flush()
	} else {
		fmt.Fprintln(w, "\n没有指向已不可用应用的关联。")
	}
	return nil
}
