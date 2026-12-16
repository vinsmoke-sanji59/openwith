package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ensureVisible()
		return m, nil

	case spinner.TickMsg:
		if m.loading || m.syncing {
			var cmd tea.Cmd
			m.spin, cmd = m.spin.Update(msg)
			return m, cmd
		}
		return m, nil

	case loadedMsg:
		m.loading = false
		if msg.err != nil {
			m.keepWriteStatus = false
			m.pendingFocus = ""
			m.statusErr = true
			m.status = "加载失败: " + msg.err.Error()
			return m, nil
		}
		m.all = msg.items
		if msg.expect != nil {
			m.expect = msg.expect
		}
		m.sortAndFilter()
		// 写入/刷新后把光标定位回原来那一项（按 target 匹配，不依赖排序后的下标）。
		if m.pendingFocus != "" {
			for i, b := range m.items {
				if b.Target.String() == m.pendingFocus {
					m.cursor = i
					break
				}
			}
			m.pendingFocus = ""
			m.ensureVisible()
		}
		// 写入结果不能被紧随其后的 reload 覆盖（否则 Denied/Timeout 一闪而过）。
		if m.keepWriteStatus {
			m.keepWriteStatus = false
		} else {
			m.statusErr = false
			m.status = fmt.Sprintf("已加载 %d 条关联（%s）", len(m.all), m.caps.EnumerateMode)
		}
		return m, nil

	case candidatesMsg:
		if msg.err != nil {
			m.statusErr = true
			m.status = "候选查询失败: " + msg.err.Error()
			return m, nil
		}
		if len(msg.apps) == 0 {
			m.statusErr = true
			m.status = "没有可选的候选应用"
			return m, nil
		}
		m.mode = modeCandidates
		m.candTarget = msg.target
		m.candidates = msg.apps
		sort.SliceStable(m.candidates, func(i, j int) bool {
			ni, nj := strings.ToLower(m.candidates[i].Name), strings.ToLower(m.candidates[j].Name)
			if (ni == "") != (nj == "") {
				return nj == ""
			}
			return ni < nj
		})
		m.candQuery = ""
		m.candFiltering = false
		m.candView = m.candidates
		m.candCursor = 0
		if cur, ok := m.current(); ok {
			for i, a := range m.candView {
				if a.BundleID == cur.BundleID {
					m.candCursor = i
					break
				}
			}
		}
		m.status = fmt.Sprintf("为 %s 选择应用", msg.target.String())
		m.statusErr = false
		return m, nil

	case setDoneMsg:
		m.syncing = false
		m.mode = modeList
		m.candidates = nil
		m.candView = nil
		m.candQuery = ""
		m.candFiltering = false
		m.keepWriteStatus = true
		m.pendingFocus = msg.target.String()
		switch msg.res.Outcome {
		case domain.OutcomeAppliedVerified:
			m.statusErr = false
			m.status = fmt.Sprintf("✅ %s → %s 已生效并验证（%s）",
				msg.target.String(), msg.app.BundleID, msg.res.Duration.Round(time.Millisecond))
		case domain.OutcomeAppliedUnverified:
			m.statusErr = true
			m.status = fmt.Sprintf("⚠️ %s 已提交但未能确认一致（用 r 重新查询核对）", msg.target.String())
		case domain.OutcomeDenied:
			m.statusErr = true
			m.status = fmt.Sprintf("✋ %s 被拒绝（系统弹窗点了保留），状态未变", msg.target.String())
		case domain.OutcomeTimeout:
			m.statusErr = true
			m.status = fmt.Sprintf("⏱ %s 结果未确认（系统可能已改），按 r 刷新复核", msg.target.String())
		case domain.OutcomeSkipped:
			m.statusErr = false
			m.status = fmt.Sprintf("已跳过 %s", msg.target.String())
		default:
			m.statusErr = true
			if msg.res.Err != nil {
				m.status = fmt.Sprintf("❌ %s 失败: %v", msg.target.String(), msg.res.Err)
			} else {
				m.status = fmt.Sprintf("❌ %s 失败", msg.target.String())
			}
		}
		m.loading = true
		return m, tea.Batch(loadBindings(m.mgr, m.configPath), m.spin.Tick)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k == "ctrl+c" {
		// 强制退出：中断等待中的系统弹窗（结果未确认，下次启动可复核）。
		return m, tea.Quit
	}
	if m.showHelp {
		switch k {
		case "?", "esc", "q":
			m.showHelp = false
		case "up", "k":
			if m.helpOffset > 0 {
				m.helpOffset--
			}
		case "down", "j":
			if m.helpOffset < m.helpLineCount() {
				m.helpOffset++
			}
			m.clampHelp()
		case "pgup":
			m.helpOffset -= m.helpVisible()
			m.clampHelp()
		case "pgdown":
			m.helpOffset += m.helpVisible()
			m.clampHelp()
		}
		return m, nil
	}

	switch m.mode {
	case modeSearch:
		switch k {
		case "esc":
			// 取消本次搜索：恢复进入搜索前的过滤词（列表态 Esc 才是清空过滤）
			m.mode = modeList
			m.query = m.searchPrev
			m.search.Blur()
			m.search.SetValue(m.query)
			m.applyFilter()
			return m, nil
		case "enter":
			m.mode = modeList
			m.query = strings.TrimSpace(m.search.Value())
			m.search.Blur()
			m.applyFilter()
			return m, nil
		}
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		m.query = strings.TrimSpace(m.search.Value())
		m.applyFilter()
		return m, cmd

	case modeCandidates:
		// 候选页内的搜索输入
		if m.candFiltering {
			switch k {
			case "esc":
				m.candFiltering = false
				m.candQuery = ""
				m.search.SetValue("")
				m.search.Blur()
				m.applyCandFilter()
				return m, nil
			case "enter":
				m.candFiltering = false
				m.candQuery = strings.TrimSpace(m.search.Value())
				m.search.Blur()
				m.candCursor = 0
				m.applyCandFilter()
				return m, nil
			}
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			m.candQuery = strings.TrimSpace(m.search.Value())
			m.candCursor = 0
			m.applyCandFilter()
			return m, cmd
		}
		switch k {
		case "/":
			m.candFiltering = true
			m.search.Focus()
			m.search.SetValue(m.candQuery)
			return m, nil
		case "esc", "q":
			if m.syncing {
				m.status = "⏳ 正在写入，请稍候（Ctrl-C 可强制退出）"
				return m, nil
			}
			m.mode = modeList
			m.candidates = nil
			m.candView = nil
			m.candQuery = ""
			return m, nil
		case "up", "k":
			if m.candCursor > 0 {
				m.candCursor--
			}
		case "down", "j":
			if m.candCursor < len(m.candView)-1 {
				m.candCursor++
			}
		case "enter":
			if m.syncing || len(m.candView) == 0 {
				return m, nil
			}
			app := m.candView[m.candCursor]
			if cur, ok := m.current(); ok && cur.BundleID == app.BundleID {
				m.mode = modeList
				m.candidates = nil
				m.candView = nil
				m.candQuery = ""
				m.status = fmt.Sprintf("已一致：%s 已经是 %s，无需修改", m.candTarget.String(), app.BundleID)
				m.statusErr = false
				return m, nil
			}
			m.syncing = true
			m.statusErr = false
			m.status = fmt.Sprintf("⏳ 正在写入 %s → %s（若弹出系统确认框请点击允许）",
				m.candTarget.String(), app.BundleID)
			return m, tea.Batch(applySet(m.mgr, m.candTarget, app), m.spin.Tick)
		}
		return m, nil

	default: // modeList
		switch k {
		case "?":
			m.showHelp = true
			m.helpOffset = 0
			return m, nil
		case "q":
			if m.syncing {
				m.status = "⏳ 写入进行中，请稍候（Ctrl-C 可强制退出）"
				return m, nil
			}
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
			m.ensureVisible()
		case "down", "j":
			if m.cursor < len(m.items)-1 {
				m.cursor++
			}
			m.ensureVisible()
		case "pgup":
			m.cursor -= m.visibleRows()
			if m.cursor < 0 {
				m.cursor = 0
			}
			m.ensureVisible()
		case "pgdown":
			m.cursor += m.visibleRows()
			if m.cursor >= len(m.items) {
				m.cursor = len(m.items) - 1
			}
			if m.cursor < 0 {
				m.cursor = 0
			}
			m.ensureVisible()
		case "esc":
			// 列表态 Esc：清空过滤（若没有过滤则无操作）
			if m.query != "" {
				m.query = ""
				m.search.SetValue("")
				m.applyFilter()
				m.status = "已清空过滤"
				m.statusErr = false
			}
			return m, nil
		case "/":
			m.mode = modeSearch
			m.searchPrev = m.query
			m.search.SetValue(m.query)
			m.search.CursorEnd()
			cmd := m.search.Focus()
			return m, cmd
		case "enter":
			if m.syncing {
				m.status = "⏳ 正在写入，请稍候（Ctrl-C 可强制退出）"
				return m, nil
			}
			b, ok := m.current()
			if !ok {
				return m, nil
			}
			m.status = fmt.Sprintf("加载 %s 的候选应用…", b.UTI)
			m.statusErr = false
			return m, loadCandidates(m.mgr, b.Target)
		case "d":
			// 只读内存里的预加载期望值：主循环不做文件/cgo 调用。
			b, ok := m.current()
			if !ok {
				return m, nil
			}
			if app, ok := m.expectedFor(b); ok {
				if b.BundleID == app {
					m.status = fmt.Sprintf("%s 与配置一致（%s）", b.UTI, app)
					m.statusErr = false
				} else {
					m.status = fmt.Sprintf("配置期望 %s → %s（当前 %s）", b.UTI, app, orDash(b.BundleID))
					m.statusErr = true
				}
			} else {
				m.status = "配置里没有声明当前项（或未找到配置文件）"
				m.statusErr = false
			}
		case "a":
			if m.syncing {
				m.status = "⏳ 正在写入，请稍候（Ctrl-C 可强制退出）"
				return m, nil
			}
			b, ok := m.current()
			if !ok {
				return m, nil
			}
			app, ok := m.expectedFor(b)
			if !ok {
				m.status = "配置里没有声明当前项"
				m.statusErr = true
				return m, nil
			}
			if b.BundleID == app {
				m.status = "已与配置一致，无需应用"
				m.statusErr = false
				return m, nil
			}
			m.syncing = true
			m.statusErr = false
			m.status = fmt.Sprintf("⏳ 正在应用配置：%s → %s", b.UTI, app)
			return m, tea.Batch(applySet(m.mgr, b.Target, domain.App{BundleID: app}), m.spin.Tick)
		case "r":
			m.loading = true
			m.status = "重新查询…"
			m.statusErr = false
			return m, tea.Batch(loadBindings(m.mgr, m.configPath), m.spin.Tick)
		}
		return m, nil
	}
}
