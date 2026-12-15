package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/guanzilan/openwith/internal/domain"
)

var (
	styleTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	styleSelected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	styleDim      = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	styleFaint    = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	styleErr      = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	styleOK       = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	styleKey      = lipgloss.NewStyle().Foreground(lipgloss.Color("231")).Background(lipgloss.Color("238")).Padding(0, 1)
	styleKeyDesc  = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	styleHelpKey  = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
)

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// clip 按显示宽度裁剪（lipgloss 内部处理 ANSI，不会破坏样式）。
func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	return lipgloss.NewStyle().MaxWidth(w).Render(s)
}

// padRight 按显示宽度补空格（中文是双宽字符，不能用 %-Ns 对齐）。
func padRight(s string, w int) string {
	gap := w - lipgloss.Width(s)
	if gap <= 0 {
		return s
	}
	return s + strings.Repeat(" ", gap)
}

// shortPath 只保留应用所在目录名（Applications / Utilities …），避免把表格撑爆。
func shortPath(p string) string {
	if p == "" {
		return "-"
	}
	dir := filepath.Dir(p)
	base := filepath.Base(dir)
	if base == "" || base == "/" || base == "." {
		if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home) {
			return "~" + strings.TrimPrefix(p, home)
		}
		return p
	}
	return base
}

// joinFields 按顺序拼接字段，超出 width 就停（不产生半截字段）。
func joinFields(fields []string, width int) string {
	sep := styleFaint.Render("  ·  ")
	out := ""
	for i, f := range fields {
		cand := f
		if i > 0 {
			cand = out + sep + f
		}
		if lipgloss.Width(cand) > width {
			break
		}
		out = cand
	}
	if out == "" && len(fields) > 0 {
		return clip(fields[0], width)
	}
	return out
}

func displayApp(b domain.Binding) string {
	if b.AppName != "" {
		return b.AppName
	}
	if b.BundleID != "" {
		return b.BundleID
	}
	return "(无)"
}

// candCols 是候选列表的列宽布局（窄终端自动丢掉 WHERE 列）。
type candCols struct {
	name  int
	bid   int
	where int
}

// candLayout 按终端内容宽度分配列宽：前缀固定 4 列（mark 2 + 当前标记 1 + 空格 1）。
// width >= 16 时保证 4 + name + 1 + bid (+ 1 + where) <= width；
// 更窄时各列取下限，输出由行级 clip 兜底（不会超出终端可见宽度）。
func candLayout(width int) candCols {
	avail := width - 4
	if avail < 8 {
		avail = 8
	}
	where := 0
	if avail >= 62 {
		where = 14
	}
	name := avail / 3
	if name < 4 {
		name = 4
	}
	if name > 24 {
		name = 24
	}
	sep := 1
	if where > 0 {
		sep = 2
	}
	bid := avail - name - where - sep
	if bid > 40 {
		bid = 40
	}
	if bid < 4 {
		bid = 4
	}
	return candCols{name: name, bid: bid, where: where}
}

func firstExt(b domain.Binding) string {
	if len(b.Extensions) > 0 && b.Extensions[0] != "" {
		return b.Extensions[0]
	}
	return ""
}

// renderHints 把提示渲染成「[键] 说明 · [键] 说明」，宽度不够时从尾部裁剪。
func renderHints(hints []hint, width int) string {
	sep := styleFaint.Render("  ·  ")
	parts := make([]string, 0, len(hints))
	for _, h := range hints {
		parts = append(parts, clip(styleKey.Render(h.key)+" "+styleKeyDesc.Render(h.desc), width))
	}
	// 太窄时从倒数第二项开始删，保留第一项与最后一项（通常是「退出」）。
	for len(parts) > 2 && lipgloss.Width(strings.Join(parts, sep)) > width {
		parts = append(parts[:len(parts)-2], parts[len(parts)-1])
	}
	return clip(strings.Join(parts, sep), width)
}

// twoCols 左对齐 + 右对齐，宽度不足时只返回左侧。
func twoCols(left, right string, width int) string {
	lw, rw := lipgloss.Width(left), lipgloss.Width(right)
	if lw+rw+2 > width {
		return clip(left, width)
	}
	return left + strings.Repeat(" ", width-lw-rw) + right
}

func (m Model) contentWidth() int {
	w := m.width - 2
	if w < 10 {
		w = 10
	}
	return w
}

// helpLineCount 与 helpLines 的行数保持一致（不含样式渲染，供滚动用）。
func helpLineCount() int {
	n := 2 // 标题 + 空行
	for _, sec := range helpSections {
		n += 1 + len(sec.items) + 1 // 分组标题 + 条目 + 空行
	}
	return n
}

// helpVisible 返回帮助面板一屏能放下的行数（预留滚动提示、分隔线、提示行）。
func (m Model) helpVisible() int {
	// 预留：滚动提示 + 分隔线 + 提示行（共 3 行）；极矮终端至少保留 1 行内容。
	v := m.height - 3
	if v < 1 {
		v = 1
	}
	return v
}

func (m *Model) clampHelp() {
	maxOffset := helpLineCount() - m.helpVisible()
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.helpOffset > maxOffset {
		m.helpOffset = maxOffset
	}
	if m.helpOffset < 0 {
		m.helpOffset = 0
	}
}

func helpLines() []string {
	lines := []string{styleTitle.Render("OpenWith · 快捷键"), ""}
	for _, sec := range helpSections {
		lines = append(lines, styleHelpKey.Render(sec.title))
		for _, it := range sec.items {
			lines = append(lines, "   "+padRight(it[0], 12)+" "+styleKeyDesc.Render(it[1]))
		}
		lines = append(lines, "")
	}
	return lines
}

func (m Model) View() string {
	switch {
	case m.showHelp:
		return m.viewHelp()
	case m.mode == modeCandidates:
		return m.viewCandidates()
	}
	return m.viewList()
}

func (m Model) viewList() string {
	var b strings.Builder
	width := m.contentWidth()

	// 标题行
	title := styleTitle.Render("OpenWith")
	if m.caps.EnumerateMode != "" {
		title += "  " + styleDim.Render(string(m.caps.EnumerateMode))
	}
	right := styleDim.Render("/ 搜索   ? 帮助")
	b.WriteString(twoCols(title, right, width) + "\n\n")

	// 搜索输入（占一行，避免与标题挤在一起）
	if m.mode == modeSearch {
		b.WriteString(clip("搜索  "+m.search.View(), width) + "\n")
	} else if m.query != "" {
		b.WriteString(clip(styleDim.Render("过滤  "+m.query+"   (/ 修改，Esc 清空)"), width) + "\n")
	}

	// 列表
	rows := m.visibleRows()
	end := m.offset + rows
	if end > len(m.items) {
		end = len(m.items)
	}
	extW, appW := 12, width-16
	if width < 34 {
		extW, appW = 8, width-12
	}
	if appW < 8 {
		appW = 8
	}
	b.WriteString(clip(styleFaint.Render("  "+padRight("EXT", extW)+" "+padRight("APP", appW)), width) + "\n")
	for i := m.offset; i < end; i++ {
		bb := m.items[i]
		ext := "-"
		if e := firstExt(bb); e != "" {
			ext = "." + e
		}
		prefix := "  "
		if i == m.cursor {
			prefix = "▶ "
		}
		line := prefix + padRight(ext, extW) + " " + padRight(displayApp(bb), appW)
		if i == m.cursor {
			b.WriteString(styleSelected.Render(clip(line, width)) + "\n")
		} else {
			b.WriteString(clip(line, width) + "\n")
		}
	}
	if len(m.items) == 0 {
		b.WriteString(clip(styleDim.Render("  (没有匹配项 — 按 / 换个关键词，或 Esc 清空)"), width) + "\n")
	}

	b.WriteString(styleFaint.Render(strings.Repeat("─", width)) + "\n")

	// 详情行
	if bb, ok := m.current(); ok {
		exts := strings.Join(bb.Extensions, ", ")
		if exts == "" {
			exts = "-"
		}
		expect := "未声明"
		if app, ok := m.expectedFor(bb); ok {
			expect = app
			if bb.BundleID == app {
				expect += "（一致）"
			}
		}
		// 按「重要 → 次要」顺序拼字段，放不下的直接不显示（避免在中间被截断成半个词）。
		fields := []string{
			"详情",
			orDash("." + firstExt(bb)),
			displayApp(bb) + " (" + orDash(bb.BundleID) + ")",
			"期望 " + expect,
			bb.UTI,
			"扩展名 " + exts,
			"来源 " + orDash(bb.Source),
		}
		b.WriteString(joinFields(fields, width) + "\n")
	} else {
		b.WriteString(styleDim.Render("详情  -") + "\n")
	}

	// 状态行：左=最近操作结果，右=计数
	left := m.status
	if left == "" {
		left = "就绪"
	}
	if m.loading || m.syncing {
		left = m.spin.View() + " " + left
	}
	switch {
	case m.statusErr:
		left = styleErr.Render(left)
	case strings.HasPrefix(m.status, "✅"):
		left = styleOK.Render(left)
	}
	writeStr := "只读"
	if m.caps.WriteSupported {
		writeStr = "写入可用"
	}
	stat := fmt.Sprintf("共 %d · 显示 %d · %s · %d/%d",
		len(m.all), len(m.items), writeStr, min(m.cursor+1, len(m.items)), len(m.items))
	b.WriteString(twoCols(left, styleDim.Render(stat), width) + "\n")

	// 提示行
	b.WriteString(renderHints(listHints, width))
	return b.String()
}

func (m Model) viewCandidates() string {
	var b strings.Builder
	width := m.contentWidth()
	cur, _ := m.current()

	b.WriteString(clip(styleTitle.Render("选择应用")+"  "+m.candTarget.String(), width) + "\n")
	b.WriteString(clip(styleDim.Render("当前: "+orDash(cur.BundleID)), width) + "\n\n")

	rows := m.height - 12
	if rows < 3 {
		rows = 3
	}
	start := 0
	if m.candCursor >= rows {
		start = m.candCursor - rows + 1
	}
	end := start + rows
	if end > len(m.candidates) {
		end = len(m.candidates)
	}
	c := candLayout(width)
	hdr := "    " + padRight("NAME", c.name) + " " + padRight("BUNDLE ID", c.bid)
	if c.where > 0 {
		hdr += " " + padRight("WHERE", c.where)
	}
	b.WriteString(styleFaint.Render(clip(hdr, width)) + "\n")
	for i := start; i < end; i++ {
		a := m.candidates[i]
		mark := "  "
		if i == m.candCursor {
			mark = "▶ "
		}
		curMark := " "
		if cur.BundleID == a.BundleID {
			curMark = "*"
		}
		line := mark + curMark + " " + padRight(orDash(a.Name), c.name) + " " + padRight(a.BundleID, c.bid)
		if c.where > 0 {
			line += " " + padRight(styleDim.Render(shortPath(a.Path)), c.where)
		}
		if i == m.candCursor {
			b.WriteString(styleSelected.Render(clip(line, width)) + "\n")
		} else {
			b.WriteString(clip(line, width) + "\n")
		}
	}
	b.WriteString("\n")
	if m.syncing {
		b.WriteString(m.spin.View() + " " + m.status + "\n")
	} else {
		b.WriteString(renderHints(candidateHints, width))
	}
	return b.String()
}

func (m Model) viewHelp() string {
	width := m.contentWidth()
	lines := helpLines()
	visible := m.helpVisible()
	start := m.helpOffset
	if start > len(lines)-visible {
		start = len(lines) - visible
	}
	if start < 0 {
		start = 0
	}
	end := start + visible
	if end > len(lines) {
		end = len(lines)
	}

	var b strings.Builder
	// 极矮终端（<=4 行）只输出提示行，避免总行数超过终端高度。
	if m.height <= 4 {
		return clip(renderHints(helpHints, width), width)
	}
	for _, l := range lines[start:end] {
		b.WriteString(clip(l, width) + "\n")
	}
	if len(lines) > visible {
		b.WriteString(clip(styleFaint.Render(fmt.Sprintf("  %d/%d  ↑↓ 滚动", end, len(lines))), width) + "\n")
	}
	b.WriteString(styleFaint.Render(strings.Repeat("─", width)) + "\n")
	b.WriteString(renderHints(helpHints, width))
	return b.String()
}
