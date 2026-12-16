package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

var (
	headerBg      = lipgloss.Color("61")
	styleHdrTitle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(headerBg)
	styleHdrText  = lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Background(headerBg)
	styleHdrDim   = lipgloss.NewStyle().Foreground(lipgloss.Color("146")).Background(headerBg)
	styleSelected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	styleDim      = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	styleFaint    = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	styleErr      = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	styleOK       = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	styleWarn     = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))
	styleKey      = lipgloss.NewStyle().Foreground(lipgloss.Color("231")).Background(lipgloss.Color("238")).Padding(0, 1)
	styleKeyDesc  = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	styleHelpKey  = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
	styleColHdr   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(lipgloss.Color("238"))
	styleExt      = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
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

// fit 裁剪到 w 列并补齐到恰好 w 列，保证多列跨行对齐。
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) > w {
		// 按显示宽度截断到 w-1，再补一个 … 作为截断提示
		var out []rune
		cur := 0
		for _, r := range s {
			rw := lipgloss.Width(string(r))
			if cur+rw > w-1 {
				break
			}
			out = append(out, r)
			cur += rw
		}
		s = string(out) + "…"
	}
	return s + strings.Repeat(" ", w-lipgloss.Width(s))
}

// joinFields 按顺序拼接字段，超出 width 就停（不产生半截字段）。
func joinFields(fields []string, width int) string {
	sep := "   "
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

// shortPath 只保留应用所在目录名（Applications / Utilities …），避免把表格撑爆。
func shortPath(p string) string {
	if p == "" {
		return "-"
	}
	dir := filepath.Dir(p)
	base := filepath.Base(dir)
	if base == "" || base == "/" || base == "." {
		return p
	}
	return base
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

func firstExt(b domain.Binding) string {
	if len(b.Extensions) > 0 && b.Extensions[0] != "" {
		return b.Extensions[0]
	}
	return ""
}

// renderHints 把提示渲染成「[键] 说明   [键] 说明」，宽度不够时从倒数第二项开始删，
// 保留第一项与最后一项。
func renderHints(hints []hint, width int) string {
	sep := "   "
	parts := make([]string, 0, len(hints))
	for _, h := range hints {
		parts = append(parts, clip(styleKey.Render(h.key)+" "+styleKeyDesc.Render(h.desc), width))
	}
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

// headerBar 渲染一条整行的标题栏色带：左标题 + 右提示，宽度不足时只保留标题。
func headerBar(width int, left, right string) string {
	l := styleHdrTitle.Render(" OpenWith")
	if left != "" {
		l += styleHdrText.Render("   " + left)
	}
	if right == "" {
		return clip(l, width)
	}
	r := styleHdrTitle.Render(right + " ")
	gap := width - lipgloss.Width(l) - lipgloss.Width(r)
	if gap < 1 {
		return clip(l, width)
	}
	return l + styleHdrTitle.Render(strings.Repeat(" ", gap)) + r
}

func (m Model) contentWidth() int {
	w := m.width - 2
	if w < 10 {
		w = 10
	}
	return w
}

// finalize 把行数裁到终端高度，并逐行 clip 到终端宽度。
// 各视图保证在 footer 之前补齐空行，所以底栏始终贴底。
func (m Model) finalize(lines []string) string {
	if m.height > 0 && len(lines) > m.height {
		lines = lines[:m.height]
	}
	w := m.contentWidth()
	for i := range lines {
		lines[i] = clip(lines[i], w)
	}
	return strings.Join(lines, "\n")
}

// helpLineCount = 标题栏 + 空行 + 帮助正文行数（与 viewHelp 的滚动计算一致）。
func (m Model) helpLineCount() int {
	return 2 + len(m.helpBodyLines())
}

// helpVisible 返回帮助面板内容区能放下的行数（预留滚动行、分隔线、空行、提示行 = 4 行）。
func (m Model) helpVisible() int {
	v := m.height - 4
	if v < 1 {
		v = 1
	}
	return v
}

func (m *Model) clampHelp() {
	maxOffset := m.helpLineCount() - m.helpVisible()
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

func (m Model) helpBodyLines() []string {
	lines := []string{}
	for _, sec := range helpSections {
		lines = append(lines, styleHelpKey.Render(sec.title))
		for _, it := range sec.items {
			lines = append(lines, "   "+padRight(it[0], 12)+" "+styleKeyDesc.Render(it[1]))
		}
		lines = append(lines, "")
	}
	cfg := m.configPath
	if cfg == "" {
		cfg = "（未找到）"
	}
	lines = append(lines, "   "+padRight("配置文件", 12)+" "+styleKeyDesc.Render(cfg))
	return lines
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
	width := m.contentWidth()
	lines := make([]string, 0, m.height)

	lines = append(lines, clip(headerBar(width, string(m.caps.EnumerateMode), "/ 搜索   ? 帮助"), width))
	lines = append(lines, "")

	if m.mode == modeSearch {
		lines = append(lines, clip("搜索  "+m.search.View(), width))
	} else if m.query != "" {
		lines = append(lines, clip(styleDim.Render("过滤  "+m.query+"   (/ 修改，Esc 清空)"), width))
	}

	// 扩展名列宽按实际数据动态计算（上限 18），保证 APP 列在所有行同一起点
	extW := 6
	for _, b := range m.items {
		if e := firstExt(b); e != "" {
			if l := lipgloss.Width("." + e); l > extW {
				extW = l
			}
		}
	}
	if extW > 18 {
		extW = 18
	}
	appW := width - 2 - extW - 1
	if appW < 8 {
		appW = 8
	}
	// 列头：整行色带（白字深底），和内容行明显区分
	lines = append(lines, styleColHdr.Render(fit("  "+fit("EXT", extW)+" "+fit("APP", appW), width)))

	// footer = 分隔线 + 详情 + 状态 + 空行 + 提示
	const footer = 5
	avail := m.height - len(lines) - footer
	if avail < 1 {
		avail = 1
	}

	shown := 0
	if len(m.items) == 0 {
		lines = append(lines, clip(styleDim.Render("  (没有匹配项 — 按 / 换个关键词，或 Esc 清空)"), width))
		shown = 1
	} else {
		start := m.offset
		if start >= len(m.items) {
			start = 0
		}
		end := start + avail
		if end > len(m.items) {
			end = len(m.items)
		}
		for i := start; i < end; i++ {
			bb := m.items[i]
			ext := "-"
			if e := firstExt(bb); e != "" {
				ext = "." + e
			}
			if i == m.cursor {
				plain := "▶ " + fit(ext, extW) + " " + fit(displayApp(bb), appW)
				lines = append(lines, styleSelected.Render(clip(plain, width)))
			} else {
				line := "  " + styleExt.Render(fit(ext, extW)) + " " + fit(displayApp(bb), appW)
				lines = append(lines, clip(line, width))
			}
			shown++
		}
	}
	// 列表不足一屏时补空行，让 footer 贴底
	for shown < avail {
		lines = append(lines, "")
		shown++
	}

	lines = append(lines, styleFaint.Render(strings.Repeat("─", width)))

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
		appField := displayApp(bb) + " (" + orDash(bb.BundleID) + ")"
		if bb.Stale {
			appField += "  ⚠ 已失效"
		}
		fields := []string{
			"详情",
			orDash("." + firstExt(bb)),
			appField,
			"期望 " + expect,
			bb.UTI,
			"扩展名 " + exts,
			"来源 " + orDash(bb.Source),
		}
		lines = append(lines, joinFields(fields, width))
	} else {
		lines = append(lines, styleDim.Render("详情  -"))
	}

	left := m.status
	if left == "" {
		left = "就绪"
	}
	if m.loading || m.syncing {
		left = m.spin.View() + " " + left
	}
	switch {
	case m.statusErr:
		if strings.HasPrefix(m.status, "⚠") || strings.HasPrefix(m.status, "⏱") {
			left = styleWarn.Render(left)
		} else {
			left = styleErr.Render(left)
		}
	case strings.HasPrefix(m.status, "✅"):
		left = styleOK.Render(left)
	}
	writeStr := "只读"
	if m.caps.WriteSupported {
		writeStr = "写入可用"
	}
	pos := m.cursor + 1
	if pos > len(m.items) {
		pos = len(m.items)
	}
	stat := fmt.Sprintf("共 %d   显示 %d   %s   %d/%d", len(m.all), len(m.items), writeStr, pos, len(m.items))
	lines = append(lines, twoCols(left, styleDim.Render(stat), width))

	lines = append(lines, "")
	hints := listHints
	if m.mode == modeSearch {
		hints = searchHints
	}
	lines = append(lines, renderHints(hints, width))
	return m.finalize(lines)
}

func (m Model) viewCandidates() string {
	width := m.contentWidth()
	lines := make([]string, 0, m.height)
	cur, _ := m.current()

	lines = append(lines, clip(headerBar(width, "选择应用", ""), width))
	lines = append(lines, clip(styleDim.Render("目标 "+m.candTarget.String()+"   当前 "+orDash(cur.BundleID)), width))
	lines = append(lines, "")

	if m.candFiltering {
		lines = append(lines, clip("搜索  "+m.search.View(), width))
	} else if m.candQuery != "" {
		lines = append(lines, clip(styleDim.Render("过滤  "+m.candQuery+"   (/ 修改；Esc 返回列表)"), width))
	}

	// footer = 空行 + 提示/状态
	const footer = 2
	avail := m.height - len(lines) - 1 - footer
	if avail < 1 {
		avail = 1
	}

	c := candLayout(width)
	hdr := "    " + fit("NAME", c.name) + " " + fit("BUNDLE ID", c.bid)
	if c.where > 0 {
		hdr += " " + fit("WHERE", c.where)
	}
	lines = append(lines, styleColHdr.Render(fit(hdr, width)))

	shown := 0
	if len(m.candView) == 0 {
		lines = append(lines, clip(styleDim.Render("  (没有匹配的应用 — Esc 清空搜索)"), width))
		shown = 1
	} else {
		start := 0
		if m.candCursor >= avail {
			start = m.candCursor - avail + 1
		}
		end := start + avail
		if end > len(m.candView) {
			end = len(m.candView)
		}
		for i := start; i < end; i++ {
			a := m.candView[i]
			mark := "  "
			if i == m.candCursor {
				mark = "▶ "
			}
			curMark := " "
			if cur.BundleID == a.BundleID {
				curMark = "*"
			}
			line := mark + curMark + " " + fit(orDash(a.Name), c.name) + " " + fit(a.BundleID, c.bid)
			if c.where > 0 {
				line += " " + styleDim.Render(fit(shortPath(a.Path), c.where))
			}
			if i == m.candCursor {
				lines = append(lines, styleSelected.Render(clip(line, width)))
			} else {
				lines = append(lines, clip(line, width))
			}
			shown++
		}
	}
	for shown < avail {
		lines = append(lines, "")
		shown++
	}

	lines = append(lines, "")
	if m.syncing {
		lines = append(lines, clip(m.spin.View()+" "+m.status, width))
	} else {
		lines = append(lines, renderHints(candidateHints, width))
	}
	return m.finalize(lines)
}

func (m Model) viewHelp() string {
	width := m.contentWidth()
	body := m.helpBodyLines()
	all := append([]string{
		clip(headerBar(width, "快捷键", "Esc 关闭"), width),
		"",
	}, body...)
	visible := m.helpVisible()
	if visible > len(all) {
		visible = len(all)
	}
	start := m.helpOffset
	if start > len(all)-visible {
		start = len(all) - visible
	}
	if start < 0 {
		start = 0
	}
	lines := make([]string, 0, m.height)
	lines = append(lines, all[start:start+visible]...)
	// 内容区固定到 helpVisible 行，滚动条/底栏贴底
	for len(lines) < m.helpVisible() {
		lines = append(lines, "")
	}
	if len(all) > visible {
		lines = append(lines, clip(styleFaint.Render(fmt.Sprintf("  %d/%d  ↑↓ 滚动", start+visible, len(all))), width))
	} else {
		lines = append(lines, "")
	}
	lines = append(lines, styleFaint.Render(strings.Repeat("─", width)))
	if m.height > 4 {
		// 极矮终端（<=4 行）省掉这行空行，保证提示行不被裁掉
		lines = append(lines, "")
	}
	lines = append(lines, renderHints(helpHints, width))
	return m.finalize(lines)
}
