package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/guanzilan/openwith/internal/domain"
)

var (
	styleTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	styleSelected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	styleDim      = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	styleErr      = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	styleOK       = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
)

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func firstExt(b domain.Binding) string {
	if len(b.Extensions) > 0 && b.Extensions[0] != "" {
		return b.Extensions[0]
	}
	return ""
}

func (m Model) View() string {
	if m.mode == modeCandidates {
		return m.viewCandidates()
	}
	var b strings.Builder

	b.WriteString(styleTitle.Render("OpenWith"))
	if m.caps.EnumerateMode != "" {
		b.WriteString("  " + styleDim.Render(string(m.caps.EnumerateMode)))
	}
	b.WriteString("   ")
	switch {
	case m.mode == modeSearch:
		b.WriteString("搜索: " + m.search.View())
	case m.query != "":
		b.WriteString(styleDim.Render("搜索: " + m.query + "   (/ 修改)"))
	default:
		b.WriteString(styleDim.Render("/ 搜索"))
	}
	b.WriteString("\n\n")

	rows := m.visibleRows()
	end := m.offset + rows
	if end > len(m.items) {
		end = len(m.items)
	}
	for i := m.offset; i < end; i++ {
		bb := m.items[i]
		ext := "-"
		if e := firstExt(bb); e != "" {
			ext = "." + e
		}
		app := bb.AppName
		if app == "" {
			app = bb.BundleID
		}
		if app == "" {
			app = "(无)"
		}
		line := fmt.Sprintf("%-10s %-52s", ext, app+" ("+bb.BundleID+")")
		if i == m.cursor {
			b.WriteString(styleSelected.Render("▶ "+line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}
	if len(m.items) == 0 {
		b.WriteString(styleDim.Render("  (没有匹配项)") + "\n")
	}

	width := m.width - 2
	if width < 20 {
		width = 20
	}
	b.WriteString(styleDim.Render(strings.Repeat("─", width)) + "\n")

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
		b.WriteString(fmt.Sprintf("详情: %s | UTI: %s | 扩展名: %s | 来源: %s | 期望: %s\n",
			orDash("."+firstExt(bb)), bb.UTI, exts, bb.Source, expect))
	} else {
		b.WriteString(styleDim.Render("详情: -") + "\n")
	}

	spin := ""
	if m.loading || m.syncing {
		spin = m.spin.View() + " "
	}
	st := m.status
	if st == "" {
		st = fmt.Sprintf("共 %d 项", len(m.all))
	}
	switch {
	case m.statusErr:
		b.WriteString(spin + styleErr.Render(st) + "\n")
	case strings.HasPrefix(st, "✅"):
		b.WriteString(spin + styleOK.Render(st) + "\n")
	default:
		b.WriteString(spin + st + "\n")
	}

	writeStr := "只读"
	if m.caps.WriteSupported {
		writeStr = "可用"
	}
	b.WriteString(styleDim.Render(fmt.Sprintf("共 %d 项 / 显示 %d / 写入:%s / 选中 %d",
		len(m.all), len(m.items), writeStr, m.cursor+1)) + "\n")
	b.WriteString(styleDim.Render(keysHelp))
	return b.String()
}

func (m Model) viewCandidates() string {
	var b strings.Builder
	cur, _ := m.current()
	b.WriteString(styleTitle.Render("选择应用"))
	b.WriteString("  " + m.candTarget.String())
	b.WriteString("  " + styleDim.Render("(当前: "+orDash(cur.BundleID)+")"))
	b.WriteString("\n\n")

	rows := m.height - 10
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
		line := fmt.Sprintf("%s%s %-24s %-32s %s", mark, curMark, orDash(a.Name), a.BundleID, styleDim.Render(a.Path))
		if i == m.candCursor {
			b.WriteString(styleSelected.Render(line) + "\n")
		} else {
			b.WriteString(line + "\n")
		}
	}
	b.WriteString("\n")
	if m.syncing {
		b.WriteString(m.spin.View() + " " + m.status + "\n")
	} else {
		b.WriteString(styleDim.Render(keysHelpCandidates) + "\n")
	}
	return b.String()
}
