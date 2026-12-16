package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/platform"
)

func testBindings() []domain.Binding {
	return []domain.Binding{
		{
			Target:     domain.Target{Kind: domain.KindUTI, Value: "public.plain-text"},
			Kind:       "uti",
			Value:      "public.plain-text",
			UTI:        "public.plain-text",
			Extensions: []string{"txt"},
			BundleID:   "com.apple.TextEdit",
			AppName:    "TextEdit",
			Source:     "user",
		},
		{
			Target:     domain.Target{Kind: domain.KindUTI, Value: "net.daringfireball.markdown"},
			Kind:       "uti",
			Value:      "net.daringfireball.markdown",
			UTI:        "net.daringfireball.markdown",
			Extensions: []string{"md"},
			BundleID:   "com.microsoft.VSCode",
			AppName:    "Code",
			Source:     "user",
		},
	}
}

func newTestModel() Model {
	m := NewModel(platform.NewFakeManager(), "")
	m.width, m.height = 120, 40
	return m
}

func load(m Model) Model {
	u, _ := m.Update(loadedMsg{items: testBindings()})
	return u.(Model)
}

func TestLoadedSortsByExtension(t *testing.T) {
	m := load(newTestModel())
	if len(m.items) != 2 {
		t.Fatalf("items = %d, want 2", len(m.items))
	}
	if m.items[0].Extensions[0] != "md" || m.items[1].Extensions[0] != "txt" {
		t.Fatalf("排序应按扩展名: %s, %s", m.items[0].Extensions[0], m.items[1].Extensions[0])
	}
	v := m.View()
	if !strings.Contains(v, "OpenWith") || !strings.Contains(v, ".md") || !strings.Contains(v, ".txt") {
		t.Errorf("View 缺少关键内容:\n%s", v)
	}
}

func TestSearchFilter(t *testing.T) {
	m := load(newTestModel())

	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = u.(Model)
	if m.mode != modeSearch {
		t.Fatal("按 / 应进入搜索模式")
	}

	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	m = u.(Model)
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = u.(Model)
	if len(m.items) != 1 || m.items[0].UTI != "net.daringfireball.markdown" {
		t.Fatalf("搜索 vscode 应只剩 .md，got %d", len(m.items))
	}

	// Esc 清空搜索
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = u.(Model)
	if m.mode != modeList || len(m.items) != 2 || m.query != "" {
		t.Fatalf("Esc 应回到列表并清空查询, mode=%v items=%d q=%q", m.mode, len(m.items), m.query)
	}
}

func TestCursorMoves(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = u.(Model)
	if m.cursor != 1 {
		t.Fatalf("down 后 cursor=%d, want 1", m.cursor)
	}
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = u.(Model)
	if m.cursor != 0 {
		t.Fatalf("up 后 cursor=%d, want 0", m.cursor)
	}
}

func TestCandidatesModeAndSetDone(t *testing.T) {
	m := load(newTestModel())
	// 直接注入候选结果（模拟 Enter 后的异步返回）
	u, _ := m.Update(candidatesMsg{
		target: m.items[0].Target,
		apps:   []domain.App{{BundleID: "com.microsoft.VSCode", Name: "Code"}, {BundleID: "com.apple.TextEdit", Name: "TextEdit"}},
	})
	m = u.(Model)
	if m.mode != modeCandidates || m.candCursor != 0 {
		t.Fatalf("应进入候选模式, mode=%v cursor=%d", m.mode, m.candCursor)
	}
	if v := m.View(); !strings.Contains(v, "选择应用") || !strings.Contains(v, "com.microsoft.VSCode") {
		t.Errorf("候选 View 缺内容:\n%s", v)
	}

	// 写入成功
	u, _ = m.Update(setDoneMsg{
		target: m.candTarget,
		app:    domain.App{BundleID: "com.microsoft.VSCode"},
		res:    domain.Result{Outcome: domain.OutcomeAppliedVerified},
	})
	m = u.(Model)
	if m.mode != modeList {
		t.Fatalf("写入后应回到列表, got mode=%v", m.mode)
	}
	if !strings.Contains(m.status, "已完成") && !strings.Contains(m.status, "已生效") {
		t.Errorf("状态应显示成功: %q", m.status)
	}
}

func TestOutcomeMessages(t *testing.T) {
	cases := []struct {
		outcome domain.Outcome
		want    string
		errSty  bool
	}{
		{domain.OutcomeDenied, "被拒绝", true},
		{domain.OutcomeTimeout, "未确认", true},
		{domain.OutcomeFailed, "失败", true},
		{domain.OutcomeAppliedUnverified, "未能确认", true},
		{domain.OutcomeSkipped, "已跳过", false},
	}
	for _, c := range cases {
		m := load(newTestModel())
		u, _ := m.Update(setDoneMsg{
			target: m.items[0].Target,
			app:    domain.App{BundleID: "x"},
			res:    domain.Result{Outcome: c.outcome},
		})
		m = u.(Model)
		if !strings.Contains(m.status, c.want) {
			t.Errorf("outcome %s 文案=%q, 期望包含 %q", c.outcome, m.status, c.want)
		}
		if m.statusErr != c.errSty {
			t.Errorf("outcome %s statusErr=%v, want %v", c.outcome, m.statusErr, c.errSty)
		}
	}
}

func TestWriteOutcomeSurvivesReload(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(setDoneMsg{
		target: m.items[0].Target,
		app:    domain.App{BundleID: "x"},
		res:    domain.Result{Outcome: domain.OutcomeDenied},
	})
	m = u.(Model)
	if !strings.Contains(m.status, "被拒绝") {
		t.Fatalf("status = %q", m.status)
	}
	// 写入后紧跟的 reload 不能覆盖结果
	u, _ = m.Update(loadedMsg{items: testBindings()})
	m = u.(Model)
	if !strings.Contains(m.status, "被拒绝") {
		t.Errorf("reload 覆盖了写入结果: %q", m.status)
	}
	if !m.statusErr {
		t.Error("statusErr 应保留")
	}
	// 下一次 reload 恢复正常状态
	u, _ = m.Update(loadedMsg{items: testBindings()})
	m = u.(Model)
	if !strings.Contains(m.status, "已加载") {
		t.Errorf("第二次刷新应恢复正常状态: %q", m.status)
	}
}

func TestSyncingBlocksKeys(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(candidatesMsg{
		target: m.items[0].Target,
		apps:   []domain.App{{BundleID: "other.app"}},
	})
	m = u.(Model)
	u, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = u.(Model)
	if !m.syncing {
		t.Fatal("enter 应进入 syncing")
	}
	if cmd == nil {
		t.Error("写入必须通过 tea.Cmd 异步执行")
	}
	// syncing 期间候选模式 esc 不离开
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = u.(Model)
	if m.mode != modeCandidates {
		t.Error("syncing 时不应离开候选模式")
	}
	// 列表模式：Enter / q 被拦截
	m.mode = modeList
	u, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = u.(Model)
	if cmd != nil {
		t.Error("syncing 时 Enter 不应发起候选查询")
	}
	u, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = u.(Model)
	if cmd != nil {
		t.Error("syncing 时 q 不应退出")
	}
}

func TestEmptyListAndResize(t *testing.T) {
	m := newTestModel()
	u, _ := m.Update(loadedMsg{items: nil})
	m = u.(Model)
	if len(m.items) != 0 || len(m.all) != 0 {
		t.Fatalf("items=%d all=%d", len(m.items), len(m.all))
	}
	for _, k := range []tea.KeyMsg{
		{Type: tea.KeyDown}, {Type: tea.KeyUp}, {Type: tea.KeyPgDown},
		{Type: tea.KeyPgUp}, {Type: tea.KeyEnter},
		{Type: tea.KeyRunes, Runes: []rune{'d'}},
		{Type: tea.KeyRunes, Runes: []rune{'a'}},
	} {
		u, _ = m.Update(k)
		m = u.(Model)
	}
	if v := m.View(); !strings.Contains(v, "没有匹配项") {
		t.Errorf("空列表 View 缺提示: %q", v)
	}
	u, _ = m.Update(tea.WindowSizeMsg{Width: 10, Height: 4})
	m = u.(Model)
	if m.visibleRows() < 1 {
		t.Errorf("visibleRows = %d, want >= 1", m.visibleRows())
	}
	// 极窄终端下不 panic，行宽被 clip 到终端宽度
	for _, l := range strings.Split(strings.TrimSuffix(m.View(), "\n"), "\n") {
		if lipglossWidth(l) > 10 {
			t.Errorf("10 列超宽: %q", l)
		}
	}
}

func TestPgDownClampsAtEnd(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m = u.(Model)
	if m.cursor != len(m.items)-1 {
		t.Errorf("pgdown cursor=%d, want %d", m.cursor, len(m.items)-1)
	}
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = u.(Model)
	if m.cursor != 0 {
		t.Errorf("pgup cursor=%d, want 0", m.cursor)
	}
}

func TestDiffUsesPreloadedExpectationNoIO(t *testing.T) {
	m := load(newTestModel())
	m.expect = map[string]string{"net.daringfireball.markdown": "com.microsoft.VSCode"}
	// 第一项是 .md
	u, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = u.(Model)
	if cmd != nil {
		t.Error("d 不应返回异步命令（不得在主循环做 IO）")
	}
	if !strings.Contains(m.status, "与配置一致") {
		t.Errorf("status = %q", m.status)
	}
}

func TestEnterReturnsAsyncCmd(t *testing.T) {
	m := load(newTestModel())
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter 应返回 tea.Cmd")
	}
	if _, ok := cmd().(candidatesMsg); !ok {
		t.Fatalf("期望 candidatesMsg，got %T", cmd())
	}
}

func TestInitReturnsCmd(t *testing.T) {
	m := newTestModel()
	if cmd := m.Init(); cmd == nil {
		t.Fatal("Init 应返回加载命令")
	}
}

func TestExpectationsLoadedAsync(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(loadedMsg{
		items:  testBindings(),
		expect: map[string]string{"public.plain-text": "com.microsoft.VSCode"},
	})
	m = u.(Model)
	if app, ok := m.expectedFor(m.items[1]); !ok || app != "com.microsoft.VSCode" {
		t.Errorf("expectation not applied: %q %v", app, ok)
	}
}

func TestLoadExpectations(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	body := `version: 2
handlers:
  - {type: uti, value: public.plain-text, app: com.microsoft.VSCode}
  - {type: extension, value: md, app: com.apple.dt.Xcode}
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	exp := loadExpectations(path)
	if exp["public.plain-text"] != "com.microsoft.VSCode" {
		t.Errorf("UTI 分支未生效: %v", exp)
	}
	// extension 分支需要 macOS UTI 解析；解析不到就跳过该断言（非 macOS 环境）
	if uti, err := platform.UTIForExtension("md"); err == nil && uti != "" {
		if exp[uti] != "com.apple.dt.Xcode" {
			t.Errorf("extension 分支未生效: %v", exp)
		}
	}

	// 不存在的配置 → 空 map，不 panic
	if got := loadExpectations(filepath.Join(dir, "missing.yaml")); len(got) != 0 {
		t.Errorf("缺失配置应返回空 map, got %v", got)
	}
	if got := loadExpectations(""); len(got) != 0 {
		t.Errorf("空路径应返回空 map, got %v", got)
	}
}

func TestApplyFilterKeepsCursorVisible(t *testing.T) {
	m := load(newTestModel())
	// 让光标停在末项
	m.cursor = len(m.items) - 1
	m.ensureVisible()
	m.query = ""
	m.applyFilter()
	if m.cursor != len(m.items)-1 {
		t.Fatalf("cursor 被重置: %d", m.cursor)
	}
	rows := m.visibleRows()
	if m.cursor < m.offset || m.cursor >= m.offset+rows {
		t.Errorf("选中行不在可视区: cursor=%d offset=%d rows=%d", m.cursor, m.offset, rows)
	}
}

func TestHelpPanel(t *testing.T) {
	m := load(newTestModel())
	m.width, m.height = 100, 34
	m.showHelp = true
	v := m.View()
	for _, want := range []string{"快捷键", "↑ ↓", "PgUp PgDn", "/", "Enter", "d", "a", "?", "q", "Ctrl-C", "导航", "修改", "其他", "提示"} {
		if !strings.Contains(v, want) {
			t.Errorf("帮助面板缺少 %q", want)
		}
	}
	// 打开/关闭
	m2 := load(newTestModel())
	u, _ := m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m2 = u.(Model)
	if !m2.showHelp {
		t.Fatal("? 应打开帮助")
	}
	u, _ = m2.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m2 = u.(Model)
	if m2.showHelp {
		t.Fatal("Esc 应关闭帮助")
	}
	t.Log("\n" + v)
}

func lipglossWidth(s string) int { return lipgloss.Width(s) }

func TestHintBarFitsWidth(t *testing.T) {
	for _, w := range []int{20, 24, 40, 60, 80, 120} {
		m := newTestModel()
		m.width = w
		line := renderHints(listHints, m.contentWidth())
		if lipglossWidth(line) > m.contentWidth() {
			t.Errorf("width %d: 提示行超过内容宽 (%d > %d)", w, lipglossWidth(line), m.contentWidth())
		}
		if lipglossWidth(line) > w {
			t.Errorf("width %d: 提示行超过终端宽 (%d)", w, lipglossWidth(line))
		}
	}
}

func TestHelpFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{40, 24}, {80, 24}, {110, 30}, {30, 20}, {40, 8}, {40, 5}, {40, 4}} {
		m := load(newTestModel())
		m.width, m.height = size[0], size[1]
		m.showHelp = true
		v := strings.TrimSuffix(m.View(), "\n")
		lines := strings.Split(v, "\n")
		if len(lines) > m.height {
			t.Errorf("%dx%d: %d 行超过终端高度", size[0], size[1], len(lines))
		}
		for i, l := range lines {
			if lipglossWidth(l) > m.contentWidth() {
				t.Errorf("%dx%d: 第 %d 行超宽 %d > %d", size[0], size[1], i, lipglossWidth(l), m.contentWidth())
			}
		}
		if !strings.Contains(v, "快捷键") {
			t.Errorf("%dx%d: 首屏应包含标题", size[0], size[1])
		}
	}
}

func TestHelpScrollClamps(t *testing.T) {
	m := load(newTestModel())
	m.width, m.height = 80, 20
	m.showHelp = true

	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = u.(Model)
	if m.helpOffset != 1 {
		t.Fatalf("down 后 offset=%d, want 1", m.helpOffset)
	}
	for i := 0; i < 20; i++ {
		u, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
		m = u.(Model)
	}
	maxOffset := m.helpLineCount() - m.helpVisible()
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.helpOffset != maxOffset {
		t.Errorf("offset=%d, want clamp %d", m.helpOffset, maxOffset)
	}
	for i := 0; i < 20; i++ {
		u, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
		m = u.(Model)
	}
	if m.helpOffset != 0 {
		t.Errorf("pgup 应回到 0, got %d", m.helpOffset)
	}
}

func TestHelpBlocksWriteKeys(t *testing.T) {
	m := load(newTestModel())
	m.showHelp = true
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("帮助面板内 Enter 不应发起候选查询")
	}
	u, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = u.(Model)
	if cmd != nil || m.syncing {
		t.Error("帮助面板内 a 不应发起写入")
	}
	if m.mode != modeList {
		t.Errorf("帮助面板内不应切换模式, mode=%v", m.mode)
	}
}

func TestQuestionMarkTypableInSearch(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = u.(Model)
	if m.mode != modeSearch {
		t.Fatal("应进入搜索模式")
	}
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = u.(Model)
	if m.showHelp {
		t.Error("搜索模式下 ? 应作为输入，而不是打开帮助")
	}
	if !strings.Contains(m.search.Value(), "?") {
		t.Errorf("搜索框应包含 ?, got %q", m.search.Value())
	}
}

func TestDetailRowHasSource(t *testing.T) {
	m := load(newTestModel())
	m.width = 160 // 宽终端：所有字段都能放下
	if v := m.View(); !strings.Contains(v, "来源 user") {
		t.Errorf("详情行缺少来源:\n%s", v)
	}
	// 90 列时至少要保住「期望」这个最有用的字段
	m.width = 90
	v := m.View()
	if !strings.Contains(v, "期望") {
		t.Errorf("90 列时详情行应保留期望字段:\n%s", v)
	}
	for _, l := range strings.Split(v, "\n") {
		if lipglossWidth(l) > m.width {
			t.Errorf("90 列下有行超宽: %q", l)
		}
	}
}

func TestJoinFieldsNeverOverflows(t *testing.T) {
	fields := []string{"详情", ".md", "Code (com.microsoft.VSCode)", "期望 com.microsoft.VSCode（一致）", "net.daringfireball.markdown", "扩展名 md", "来源 user"}
	for w := 10; w <= 200; w += 7 {
		got := joinFields(fields, w)
		if lipglossWidth(got) > w {
			t.Errorf("w=%d: 输出 %q 超宽 (%d)", w, got, lipglossWidth(got))
		}
	}
	// 宽到足够时所有字段都在
	wide := joinFields(fields, 200)
	for _, f := range fields {
		if !strings.Contains(wide, f) {
			t.Errorf("宽终端缺少字段 %q: %q", f, wide)
		}
	}
}

func TestPadRightWideChars(t *testing.T) {
	cases := []struct {
		s string
		w int
	}{
		{"首次", 10},
		{"Ctrl-C", 12},
		{"拒绝", 12},
	}
	for _, c := range cases {
		got := padRight(c.s, c.w)
		if lipglossWidth(got) != c.w {
			t.Errorf("padRight(%q, %d) 宽度 = %d", c.s, c.w, lipglossWidth(got))
		}
	}
}

func TestTwoColsNarrowClips(t *testing.T) {
	got := twoCols(strings.Repeat("a", 40), "right", 20)
	if lipglossWidth(got) > 20 {
		t.Errorf("twoCols 超宽: %d > 20", lipglossWidth(got))
	}
}

func TestListViewHidesBundleID(t *testing.T) {
	m := load(newTestModel())
	m.cursor = 0
	v := m.View()
	if !strings.Contains(v, "EXT") || !strings.Contains(v, "APP") {
		t.Errorf("缺少表头:\n%s", v)
	}
	if strings.Contains(v, "com.apple.TextEdit") {
		t.Errorf("未选中项的 bundleID 不应出现在列表:\n%s", v)
	}
	m.cursor = 1
	v = m.View()
	if !strings.Contains(v, "com.apple.TextEdit") {
		t.Errorf("选中项详情行应显示 bundleID:\n%s", v)
	}
}

func TestWriteRefocusesItemAfterReload(t *testing.T) {
	m := load(newTestModel())
	m.cursor = 1 // 先停在 .txt
	target := m.items[0].Target

	u, _ := m.Update(setDoneMsg{
		target: target,
		app:    domain.App{BundleID: "com.microsoft.VSCode"},
		res:    domain.Result{Outcome: domain.OutcomeAppliedVerified},
	})
	m = u.(Model)
	u, _ = m.Update(loadedMsg{items: testBindings()})
	m = u.(Model)

	cur, ok := m.current()
	if !ok || cur.Target != target {
		t.Fatalf("写入后光标应回到目标项 %v, got %v", target, cur.Target)
	}
}

func TestCandidatesSortedByName(t *testing.T) {
	m := load(newTestModel())
	// 当前 app（.md -> com.microsoft.VSCode, 名称 Code）排序后不在首位，验证光标仍定位到它
	u, _ := m.Update(candidatesMsg{
		target: m.items[0].Target,
		apps: []domain.App{
			{BundleID: "z.app", Name: "Zed"},
			{BundleID: "empty.app", Name: ""},
			{BundleID: "com.microsoft.VSCode", Name: "Code"},
			{BundleID: "a.app", Name: "Aaa"},
		},
	})
	m = u.(Model)
	if len(m.candidates) != 4 {
		t.Fatalf("candidates = %d", len(m.candidates))
	}
	gotNames := []string{m.candidates[0].Name, m.candidates[1].Name, m.candidates[2].Name, m.candidates[3].Name}
	if gotNames[0] != "Aaa" || gotNames[1] != "Code" || gotNames[2] != "Zed" || gotNames[3] != "" {
		t.Errorf("候选排序不对: %v", gotNames)
	}
	if m.candCursor != 1 || m.candidates[m.candCursor].BundleID != "com.microsoft.VSCode" {
		t.Errorf("排序后光标应停在当前 app(Code, index 1)，got %d -> %q", m.candCursor, m.candidates[m.candCursor].BundleID)
	}
}

func TestAllViewsFitWidth(t *testing.T) {
	for _, w := range []int{10, 40, 56, 80, 120} {
		m := load(newTestModel())
		m.width, m.height = w, 24
		check := func(name, v string) {
			for i, l := range strings.Split(strings.TrimSuffix(v, "\n"), "\n") {
				if lipglossWidth(l) > w {
					t.Errorf("%s @%d 列: 第 %d 行超宽 (%d): %q", name, w, i, lipglossWidth(l), l)
				}
			}
		}
		check("list", m.View())

		// 过滤无结果的空列表状态（提示行也必须被 clip）
		u, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
		m2 := u.(Model)
		u, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
		m2 = u.(Model)
		u, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
		m2 = u.(Model)
		u, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
		m2 = u.(Model)
		check("list-empty", m2.View())
		u, _ = m2.Update(tea.KeyMsg{Type: tea.KeyEsc})
		m = u.(Model)

		u, _ = m.Update(candidatesMsg{
			target: m.items[0].Target,
			apps: []domain.App{
				{BundleID: "com.microsoft.VSCode", Name: "Code", Path: "/Applications/Visual Studio Code.app"},
				{BundleID: "com.apple.TextEdit", Name: "TextEdit", Path: "/System/Applications/TextEdit.app"},
			},
		})
		mm := u.(Model)
		check("candidates", mm.View())

		u, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		m = u.(Model)
		m.showHelp = true
		check("help", m.View())
	}
}

func TestShortPath(t *testing.T) {
	cases := map[string]string{
		"/Applications/Visual Studio Code.app":                          "Applications",
		"/System/Applications/Utilities/Console.app":                    "Utilities",
		"/Applications/Xcode.app/Contents/Applications/Instruments.app": "Applications",
		"": "-",
	}
	for in, want := range cases {
		if got := shortPath(in); got != want {
			t.Errorf("shortPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCandidatesViewShowsHeader(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(candidatesMsg{
		target: m.items[0].Target,
		apps:   []domain.App{{BundleID: "com.microsoft.VSCode", Name: "Code", Path: "/Applications/Visual Studio Code.app"}},
	})
	m = u.(Model)
	v := m.View()
	for _, want := range []string{"选择应用", "NAME", "BUNDLE ID", "WHERE", "Applications"} {
		if !strings.Contains(v, want) {
			t.Errorf("候选页缺少 %q:\n%s", want, v)
		}
	}
}

func TestFooterStaysAtBottom(t *testing.T) {
	cases := []struct {
		name  string
		items []domain.Binding
	}{
		{"many", testBindings()},
		{"one", testBindings()[:1]},
		{"empty", nil},
	}
	for _, c := range cases {
		m := newTestModel()
		u, _ := m.Update(loadedMsg{items: c.items})
		m = u.(Model)
		lines := strings.Split(m.View(), "\n")
		if len(lines) != m.height {
			t.Errorf("%s: 行数 %d != height %d", c.name, len(lines), m.height)
		}
		if !strings.Contains(lines[len(lines)-1], "退出") {
			t.Errorf("%s: 底栏未贴底, last=%q", c.name, lines[len(lines)-1])
		}
		if strings.TrimSpace(lines[len(lines)-2]) != "" {
			t.Errorf("%s: 提示行上方应为空行, got %q", c.name, lines[len(lines)-2])
		}
		if !strings.Contains(lines[len(lines)-3], "共 ") {
			t.Errorf("%s: 状态行应在空行上一行, got %q", c.name, lines[len(lines)-3])
		}
	}
}

func TestFooterStaysAtBottomWithSearchLine(t *testing.T) {
	m := load(newTestModel())
	m.query = "md"
	m.applyFilter()
	lines := strings.Split(m.View(), "\n")
	if len(lines) != m.height {
		t.Fatalf("过滤态行数 %d != height %d", len(lines), m.height)
	}
	if !strings.Contains(lines[len(lines)-1], "退出") {
		t.Errorf("底栏未贴底: %q", lines[len(lines)-1])
	}
}

func TestCandidateSearch(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(candidatesMsg{
		target: m.items[0].Target,
		apps: []domain.App{
			{BundleID: "com.microsoft.VSCode", Name: "Code"},
			{BundleID: "com.apple.TextEdit", Name: "TextEdit"},
			{BundleID: "dev.zed.Zed", Name: "Zed"},
		},
	})
	m = u.(Model)

	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = u.(Model)
	if !m.candFiltering {
		t.Fatal("候选页按 / 应进入过滤输入")
	}
	for _, r := range "zed" {
		u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = u.(Model)
	}
	if len(m.candView) != 1 || m.candView[0].BundleID != "dev.zed.Zed" {
		t.Fatalf("过滤后 candView=%v", m.candView)
	}
	// 过滤输入状态下 Enter = 确认过滤，不应触发写入
	u, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = u.(Model)
	if m.candFiltering {
		t.Error("Enter 后应退出过滤输入")
	}
	if m.syncing || cmd != nil {
		t.Error("确认过滤的 Enter 不应触发写入")
	}
	if len(m.candView) != 1 {
		t.Fatalf("确认后过滤结果丢失: %v", m.candView)
	}
	// 候选导航状态下的 Enter 才应用，且应用的是过滤后的那一项
	u, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = u.(Model)
	if cmd == nil || !m.syncing {
		t.Fatal("候选导航状态 Enter 应触发写入")
	}
	if got := m.candView[m.candCursor].BundleID; got != "dev.zed.Zed" {
		t.Errorf("应应用过滤后的候选, got %s", got)
	}

	// Esc 在过滤输入中：清空过滤并保留全部候选
	u, _ = m.Update(setDoneMsg{target: m.candTarget, app: domain.App{BundleID: "dev.zed.Zed"}, res: domain.Result{Outcome: domain.OutcomeAppliedVerified}})
	m = u.(Model)
	u, _ = m.Update(candidatesMsg{target: m.items[0].Target, apps: []domain.App{
		{BundleID: "com.microsoft.VSCode", Name: "Code"},
		{BundleID: "dev.zed.Zed", Name: "Zed"},
	}})
	m = u.(Model)
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = u.(Model)
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	m = u.(Model)
	if len(m.candView) != 1 {
		t.Fatalf("过滤 z 后应剩 1 项, got %d", len(m.candView))
	}
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = u.(Model)
	if m.candFiltering || m.candQuery != "" || len(m.candView) != 2 {
		t.Errorf("Esc 应清空过滤: filtering=%v q=%q view=%d", m.candFiltering, m.candQuery, len(m.candView))
	}
}

func TestCandidatesViewHasSearchHint(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(candidatesMsg{target: m.items[0].Target, apps: []domain.App{{BundleID: "a.b", Name: "App"}}})
	m = u.(Model)
	v := m.View()
	if !strings.Contains(v, "搜索") {
		t.Errorf("候选页提示行应包含 / 搜索:\\n%s", v)
	}
}

func TestCandidatesFooterAtBottomAndHeight(t *testing.T) {
	for _, h := range []int{24, 20} {
		m := load(newTestModel())
		m.width, m.height = 80, h
		u, _ := m.Update(candidatesMsg{
			target: m.items[0].Target,
			apps: []domain.App{
				{BundleID: "a.app", Name: "A"},
				{BundleID: "b.app", Name: "B"},
			},
		})
		m = u.(Model)
		// 带过滤行（candQuery 非空）
		m.candQuery = "a"
		m.applyCandFilter()
		v := m.View()
		lines := strings.Split(v, "\n")
		if len(lines) != h {
			t.Errorf("h=%d: 候选页行数 %d != %d", h, len(lines), h)
		}
		if !strings.Contains(lines[len(lines)-1], "返回") {
			t.Errorf("h=%d: 候选页提示行未贴底: %q", h, lines[len(lines)-1])
		}
	}
}

func TestCandidateEmptyFilterEnterDoesNothing(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(candidatesMsg{
		target: m.items[0].Target,
		apps:   []domain.App{{BundleID: "a.app", Name: "A"}},
	})
	m = u.(Model)
	m.candQuery = "zzzz"
	m.applyCandFilter()
	if len(m.candView) != 0 {
		t.Fatalf("precondition: candView=%d", len(m.candView))
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("过滤结果为空时 Enter 不应触发写入")
	}
}

func TestCandidateFilteringTypingQ(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(candidatesMsg{
		target: m.items[0].Target,
		apps:   []domain.App{{BundleID: "q.app", Name: "Qux"}},
	})
	m = u.(Model)
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = u.(Model)
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = u.(Model)
	if m.mode != modeCandidates || !m.candFiltering {
		t.Error("过滤输入状态下按 q 应作为字符输入，不应退出")
	}
	if !strings.Contains(m.search.Value(), "q") {
		t.Errorf("过滤输入框应包含 q, got %q", m.search.Value())
	}
}

func TestCandidateFilteringSyncingEscStays(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(candidatesMsg{
		target: m.items[0].Target,
		apps:   []domain.App{{BundleID: "a.app", Name: "A"}},
	})
	m = u.(Model)
	m.syncing = true
	m.candFiltering = true
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = u.(Model)
	if m.candFiltering {
		t.Error("Esc 应退出过滤输入态")
	}
	if m.mode != modeCandidates {
		t.Errorf("Esc 在过滤态只退出输入，不应离开候选页, mode=%v", m.mode)
	}
}

func TestHeaderBarContent(t *testing.T) {
	m := load(newTestModel())
	m.width, m.height = 100, 24
	lines := strings.Split(m.View(), "\n")
	if !strings.Contains(lines[0], "OpenWith") || !strings.Contains(lines[0], "config-only") {
		t.Errorf("标题栏缺内容: %q", lines[0])
	}
	if !strings.Contains(lines[0], "? 帮助") {
		t.Errorf("标题栏右侧提示缺失: %q", lines[0])
	}
	if lipglossWidth(lines[0]) > m.contentWidth() {
		t.Errorf("标题栏超宽: %d > %d", lipglossWidth(lines[0]), m.contentWidth())
	}
	// 候选页、帮助页同样有标题栏
	u, _ := m.Update(candidatesMsg{target: m.items[0].Target, apps: []domain.App{{BundleID: "a.b", Name: "App"}}})
	mm := u.(Model)
	if l := strings.Split(mm.View(), "\n")[0]; !strings.Contains(l, "OpenWith") || !strings.Contains(l, "选择应用") {
		t.Errorf("候选页标题栏缺内容: %q", l)
	}
	mm.showHelp = true
	if l := strings.Split(mm.View(), "\n")[0]; !strings.Contains(l, "OpenWith") || !strings.Contains(l, "快捷键") {
		t.Errorf("帮助页标题栏缺内容: %q", l)
	}
}

func TestHeaderBarNarrow(t *testing.T) {
	for _, w := range []int{10, 20, 30} {
		for _, tc := range []struct{ left, right string }{
			{"uti-private", "/ 搜索   ? 帮助"},
			{"选择应用", ""},
			{"快捷键", "Esc 关闭"},
			{"", "x"},
		} {
			got := headerBar(w, tc.left, tc.right)
			if lipglossWidth(got) > w {
				t.Errorf("w=%d left=%q: 超宽 %d > %d", w, tc.left, lipglossWidth(got), w)
			}
			if !strings.Contains(got, "OpenWith") && w >= 10 {
				t.Errorf("w=%d left=%q: 标题被完全丢弃 %q", w, tc.left, got)
			}
		}
		// 候选页在窄宽度下仍能看到「选择应用」
		m := load(newTestModel())
		m.width, m.height = w, 24
		u, _ := m.Update(candidatesMsg{target: m.items[0].Target, apps: []domain.App{{BundleID: "a.b", Name: "App"}}})
		mm := u.(Model)
		first := strings.Split(mm.View(), "\n")[0]
		if lipglossWidth(first) > w {
			t.Errorf("w=%d 候选页标题栏超宽: %d", w, lipglossWidth(first))
		}
	}
}

func TestHelpFooterAtBottomAndHeight(t *testing.T) {
	for _, h := range []int{24, 20, 12} {
		m := load(newTestModel())
		m.width, m.height = 80, h
		m.showHelp = true
		lines := strings.Split(m.View(), "\n")
		if len(lines) != h {
			t.Errorf("h=%d: 帮助页行数 %d != %d", h, len(lines), h)
		}
		if !strings.Contains(lines[len(lines)-1], "关闭") {
			t.Errorf("h=%d: 帮助底栏未贴底: %q", h, lines[len(lines)-1])
		}
	}
}

func TestNoMiddleDotAndColHeader(t *testing.T) {
	m := load(newTestModel())
	m.width, m.height = 120, 24
	v := m.View()
	if strings.Contains(v, "·") {
		t.Errorf("列表页仍有中点分隔符:\n%s", v)
	}
	lines := strings.Split(v, "\n")
	hdrLine := -1
	for i, l := range lines {
		if strings.Contains(l, "EXT") && strings.Contains(l, "APP") {
			hdrLine = i
		}
	}
	if hdrLine < 0 {
		t.Errorf("缺少列头:\n%s", v)
	}
	if hdrLine+1 >= len(lines) || strings.Contains(lines[hdrLine+1], "──") {
		t.Errorf("列头下不应再有额外分隔线")
	}
	u, _ := m.Update(candidatesMsg{target: m.items[0].Target, apps: []domain.App{{BundleID: "a.b", Name: "App", Path: "/Applications/App.app"}}})
	mm := u.(Model)
	if strings.Contains(mm.View(), "·") {
		t.Errorf("候选页仍有中点分隔符:\n%s", mm.View())
	}
	cv := mm.View()
	if !strings.Contains(cv, "NAME") || !strings.Contains(cv, "BUNDLE ID") {
		t.Errorf("候选页缺少列头:\n%s", cv)
	}
	mm.showHelp = true
	if strings.Contains(mm.View(), "·") {
		t.Errorf("帮助页仍有中点分隔符:\n%s", mm.View())
	}

	// 20 行终端下列表仍恰好占满高度且底栏贴底
	m20 := load(newTestModel())
	m20.width, m20.height = 80, 20
	l20 := strings.Split(m20.View(), "\n")
	if len(l20) != 20 {
		t.Errorf("20 行终端: 行数 %d != 20", len(l20))
	}
	if !strings.Contains(l20[19], "退出") {
		t.Errorf("20 行终端: 底栏未贴底 %q", l20[19])
	}
}

func TestListColumnsAligned(t *testing.T) {
	items := []domain.Binding{
		{Target: domain.Target{Kind: domain.KindUTI, Value: "public.md"}, UTI: "public.md", Extensions: []string{"md"}, BundleID: "x.y", AppName: "Code", AppPath: "/Applications/Code.app"},
		{Target: domain.Target{Kind: domain.KindUTI, Value: "com.apple.accessoryinfo"}, UTI: "com.apple.accessoryinfo", Extensions: []string{"accessoryinfo"}, BundleID: "a.b", AppName: "TextEdit", AppPath: "/Applications/TextEdit.app"},
		{Target: domain.Target{Kind: domain.KindUTI, Value: "public.long"}, UTI: "public.long", Extensions: []string{"averyveryverylongextensionname"}, BundleID: "c.d", AppName: "LongApp", AppPath: "/Applications/LongApp.app"},
	}
	m := newTestModel()
	m.width, m.height = 100, 24
	u, _ := m.Update(loadedMsg{items: items})
	m = u.(Model)
	lines := strings.Split(m.View(), "\n")
	want := []struct{ ext, app string }{
		{".md", "Code"},
		{".accessoryinfo", "TextEdit"},
		{".averyvery", "LongApp"}, // 超长扩展名会被截断
	}
	col := -1
	for _, w := range want {
		found := false
		for _, l := range lines {
			if strings.Contains(l, w.ext) && strings.Contains(l, w.app) {
				idx := strings.Index(l, w.app)
				disp := lipglossWidth(l[:idx])
				if col == -1 {
					col = disp
				} else if disp != col {
					t.Errorf("APP 列未对齐: %q 的 %q 在第 %d 列, 期望 %d", l, w.app, disp, col)
				}
				found = true
				break
			}
		}
		if !found {
			t.Errorf("找不到行 %q / %q:\n%s", w.ext, w.app, strings.Join(lines, "\n"))
		}
	}
	if col < 0 {
		t.Fatal("未能定位 APP 列")
	}
}

func TestListColumnsAlignedVariousWidths(t *testing.T) {
	items := []domain.Binding{
		{Target: domain.Target{Kind: domain.KindUTI, Value: "public.md"}, UTI: "public.md", Extensions: []string{"md"}, BundleID: "x.y", AppName: "Code", AppPath: "/Applications/Code.app"},
		{Target: domain.Target{Kind: domain.KindUTI, Value: "com.apple.accessoryinfo"}, UTI: "com.apple.accessoryinfo", Extensions: []string{"accessoryinfo"}, BundleID: "a.b", AppName: "TextEdit", AppPath: "/Applications/TextEdit.app"},
		{Target: domain.Target{Kind: domain.KindUTI, Value: "public.long"}, UTI: "public.long", Extensions: []string{"averyveryverylongextensionname"}, BundleID: "c.d", AppName: "LongApp", AppPath: "/Applications/LongApp.app"},
	}
	for _, w := range []int{20, 40, 100} {
		m := newTestModel()
		m.width, m.height = w, 24
		u, _ := m.Update(loadedMsg{items: items})
		m = u.(Model)
		lines := strings.Split(m.View(), "\n")
		if len(lines) != 24 {
			t.Errorf("w=%d: 行数 %d != 24", w, len(lines))
		}
		for _, l := range lines {
			if lipglossWidth(l) > m.contentWidth() {
				t.Errorf("w=%d 行超宽 %d: %q", w, lipglossWidth(l), l)
			}
		}
		// 仅当内容宽度足够显示完整 APP 名时验证对齐
		if m.contentWidth() >= 40 {
			col := -1
			for _, app := range []string{"Code", "TextEdit", "LongApp"} {
				for _, l := range lines {
					if idx := strings.Index(l, app); idx >= 0 && !strings.Contains(l, "详情") {
						d := lipglossWidth(l[:idx])
						if col == -1 {
							col = d
						} else if d != col {
							t.Errorf("w=%d: %q 在第 %d 列, 期望 %d", w, app, d, col)
						}
						break
					}
				}
			}
		}
	}
}

func TestListHeightWithSearchLine(t *testing.T) {
	for _, h := range []int{20, 24} {
		m := load(newTestModel())
		m.width, m.height = 80, h
		m.query = "md"
		m.applyFilter()
		lines := strings.Split(m.View(), "\n")
		if len(lines) != h {
			t.Errorf("h=%d 带搜索行: 行数 %d != %d", h, len(lines), h)
		}
		if !strings.Contains(lines[len(lines)-1], "退出") {
			t.Errorf("h=%d 带搜索行: 底栏未贴底 %q", h, lines[len(lines)-1])
		}
	}
}

func TestCandidatesHeightAtWidths(t *testing.T) {
	for _, w := range []int{20, 40, 80} {
		for _, h := range []int{20, 24} {
			m := load(newTestModel())
			m.width, m.height = w, h
			u, _ := m.Update(candidatesMsg{
				target: m.items[0].Target,
				apps:   []domain.App{{BundleID: "com.microsoft.VSCode", Name: "Code", Path: "/Applications/Code.app"}},
			})
			mm := u.(Model)
			lines := strings.Split(mm.View(), "\n")
			if len(lines) != h {
				t.Errorf("w=%d h=%d: 行数 %d != %d", w, h, len(lines), h)
			}
			for _, l := range lines {
				if lipglossWidth(l) > mm.contentWidth() {
					t.Errorf("w=%d h=%d: 超宽 %d: %q", w, h, lipglossWidth(l), l)
				}
			}
			if w >= 40 && !strings.Contains(lines[len(lines)-1], "返回") {
				t.Errorf("w=%d h=%d: 底栏未贴底 %q", w, h, lines[len(lines)-1])
			}
			if !strings.Contains(lines[len(lines)-1], "↑↓") {
				t.Errorf("w=%d h=%d: 底栏缺少提示 %q", w, h, lines[len(lines)-1])
			}
		}
	}
}

func TestSlashPrefillsExistingQuery(t *testing.T) {
	m := load(newTestModel())
	m.query = "md"
	m.applyFilter()
	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = u.(Model)
	if m.mode != modeSearch {
		t.Fatal("应进入搜索模式")
	}
	if got := m.search.Value(); got != "md" {
		t.Errorf("搜索框应预填当前过滤词 md, got %q", got)
	}
}

func TestEscInListClearsFilter(t *testing.T) {
	m := load(newTestModel())
	m.query = "md"
	m.applyFilter()
	if len(m.items) != 1 {
		t.Fatalf("precondition items=%d", len(m.items))
	}
	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = u.(Model)
	if m.query != "" || len(m.items) != 2 {
		t.Errorf("列表态 Esc 应清空过滤: q=%q items=%d", m.query, len(m.items))
	}
	// 没有过滤时 Esc 无操作
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = u.(Model)
	if m.mode != modeList {
		t.Error("Esc 不应切换模式")
	}
}

func TestCandidateEnterOnCurrentAppShortCircuits(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(candidatesMsg{
		target: m.items[0].Target,
		apps:   []domain.App{{BundleID: "com.microsoft.VSCode", Name: "Code"}, {BundleID: "other.app", Name: "Other"}},
	})
	m = u.(Model)
	// 先过滤一下，验证短路后过滤状态也被清理
	m.candQuery = "code"
	m.applyCandFilter()
	u, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = u.(Model)
	if cmd != nil {
		t.Error("选中当前已是的 app 不应发起写入")
	}
	if m.syncing {
		t.Error("不应进入 syncing")
	}
	if m.mode != modeList {
		t.Errorf("应回到列表, mode=%v", m.mode)
	}
	if !strings.Contains(m.status, "已一致") {
		t.Errorf("状态应提示已一致: %q", m.status)
	}
	if len(m.candidates) != 0 || len(m.candView) != 0 || m.candQuery != "" || m.candFiltering {
		t.Errorf("短路后未清理候选状态: candidates=%d view=%d q=%q filtering=%v",
			len(m.candidates), len(m.candView), m.candQuery, m.candFiltering)
	}
}

func TestSearchEscRestoresPreviousFilter(t *testing.T) {
	m := load(newTestModel())
	m.query = "md"
	m.applyFilter()
	if len(m.items) != 1 {
		t.Fatalf("precondition items=%d", len(m.items))
	}
	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = u.(Model)
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = u.(Model) // "mdx" 无匹配
	if len(m.items) != 0 {
		t.Fatalf("输入 x 后应无匹配, got %d", len(m.items))
	}
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = u.(Model)
	if m.mode != modeList || m.query != "md" || len(m.items) != 1 {
		t.Errorf("搜索态 Esc 应恢复进入前的过滤词: mode=%v q=%q items=%d", m.mode, m.query, len(m.items))
	}
}

func TestHelpLineCountWithConfigPath(t *testing.T) {
	m := load(newTestModel())
	c0 := m.helpLineCount()
	m.configPath = "/tmp/ow-demo-config.yaml"
	c1 := m.helpLineCount()
	if c0 != c1 {
		t.Errorf("配置文件行应始终占 1 行: %d vs %d", c0, c1)
	}
	m.width, m.height = 80, 24
	m.showHelp = true
	if lines := strings.Split(m.View(), "\n"); len(lines) != 24 {
		t.Errorf("带 configPath 帮助页行数 %d != 24", len(lines))
	}
	// 滚到底后能看到配置文件路径
	for i := 0; i < 30; i++ {
		u, _ := m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
		m = u.(Model)
	}
	if !strings.Contains(m.View(), "/tmp/ow-demo-config.yaml") {
		t.Errorf("帮助页滚到底应显示配置文件路径:\n%s", m.View())
	}
}

func TestFitWideCharsAndTinyWidths(t *testing.T) {
	for _, w := range []int{1, 2, 3, 6, 9} {
		for _, s := range []string{"abc", "中文中文中文", "a中b文c"} {
			got := fit(s, w)
			if lipglossWidth(got) != w {
				t.Errorf("fit(%q,%d) 宽度=%d, want %d (got %q)", s, w, lipglossWidth(got), w, got)
			}
		}
	}
}

func TestFitAddsEllipsis(t *testing.T) {
	got := fit("averyverylongname", 8)
	if lipglossWidth(got) != 8 {
		t.Fatalf("width=%d want 8", lipglossWidth(got))
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("截断应带省略号: %q", got)
	}
	if got != "averyve…" {
		t.Errorf("截断结果应为 averyve…, got %q", got)
	}
}

func TestSearchHintBarShownInSearchMode(t *testing.T) {
	m := load(newTestModel())
	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = u.(Model)
	v := m.View()
	if !strings.Contains(v, "确认") || !strings.Contains(v, "取消") {
		t.Errorf("搜索态提示栏应显示搜索提示:\\n%s", v)
	}
}

func TestDetailShowsStaleMarker(t *testing.T) {
	items := testBindings()
	for i := range items {
		items[i].Stale = true
	}
	m := newTestModel()
	u, _ := m.Update(loadedMsg{items: items})
	m = u.(Model)
	if v := m.View(); !strings.Contains(v, "已失效") {
		t.Errorf("详情行应标注已失效:\\n%s", v)
	}
}

func TestHelpTinyHeightKeepsHints(t *testing.T) {
	m := load(newTestModel())
	m.width, m.height = 60, 4
	m.showHelp = true
	lines := strings.Split(m.View(), "\n")
	if len(lines) != 4 {
		t.Fatalf("行数 %d != 4", len(lines))
	}
	if !strings.Contains(lines[0], "快捷键") {
		t.Errorf("第 0 行应为标题: %q", lines[0])
	}
	if !strings.Contains(lines[3], "返回") || !strings.Contains(lines[3], "关闭") {
		t.Errorf("最后一行应为提示行且不被裁掉: %q", lines[3])
	}
}

func TestListHintHasBlankLineAbove(t *testing.T) {
	m := load(newTestModel())
	m.width, m.height = 80, 24
	lines := strings.Split(m.View(), "\n")
	if strings.TrimSpace(lines[len(lines)-2]) != "" {
		t.Errorf("提示行上方应为空行: %q", lines[len(lines)-2])
	}
	if !strings.Contains(lines[len(lines)-1], "退出") {
		t.Errorf("最后一行应为提示行: %q", lines[len(lines)-1])
	}
}
