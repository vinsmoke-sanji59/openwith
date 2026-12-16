package tui

import (
	"context"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinsmoke-sanji59/openwith/internal/config"
	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/engine"
	"github.com/vinsmoke-sanji59/openwith/internal/platform"
)

type mode int

const (
	modeList mode = iota
	modeSearch
	modeCandidates
)

type (
	loadedMsg struct {
		items  []domain.Binding
		expect map[string]string // uti -> 配置期望 bundle id
		err    error
	}
	candidatesMsg struct {
		target domain.Target
		apps   []domain.App
		err    error
	}
	setDoneMsg struct {
		target domain.Target
		app    domain.App
		res    domain.Result
	}
)

// Model 是 TUI 状态机。Update 不直接做系统调用：写入/查询都通过 tea.Cmd 异步执行。
type Model struct {
	mgr        platform.HandlerManager
	configPath string
	caps       platform.Capabilities

	all    []domain.Binding
	items  []domain.Binding
	cursor int
	offset int

	width  int
	height int

	mode   mode
	query  string
	search textinput.Model

	candTarget    domain.Target
	candidates    []domain.App // 全部候选（已排序）
	candView      []domain.App // 过滤后的可见候选
	candCursor    int
	candQuery     string
	candFiltering bool

	loading bool
	syncing bool
	spin    spinner.Model

	// expect 是配置里的期望值（启动/刷新时在 tea.Cmd 中预加载，主循环内不做 IO）。
	expect map[string]string

	// keepWriteStatus：写入结果不能被紧随其后的 reload 覆盖。
	keepWriteStatus bool
	// showHelp / helpOffset：? 打开的帮助面板与滚动位置。
	showHelp   bool
	helpOffset int

	// pendingFocus：写入/刷新后要把光标定位到该 target（按 target.String() 匹配）。
	pendingFocus string

	// searchPrev：进入搜索输入前的过滤词；Esc 取消时恢复它（而不是清空）。
	searchPrev string

	status    string
	statusErr bool
}

// NewModel 构造 TUI 模型。
func NewModel(mgr platform.HandlerManager, configPath string) Model {
	ti := textinput.New()
	ti.Placeholder = "搜索扩展名 / UTI / app"
	ti.CharLimit = 64
	ti.Width = 32

	sp := spinner.New()
	sp.Spinner = spinner.Dot

	caps, _ := mgr.Capabilities(context.Background())

	return Model{
		mgr:        mgr,
		configPath: configPath,
		caps:       caps,
		search:     ti,
		spin:       sp,
		loading:    true,
		width:      80,
		height:     24,
		expect:     map[string]string{},
	}
}

// Init 启动时加载绑定列表。
func (m Model) Init() tea.Cmd {
	return tea.Batch(loadBindings(m.mgr, m.configPath), m.spin.Tick)
}

// loadBindings 在后台 goroutine 中同时读取系统关联与配置期望。
func loadBindings(mgr platform.HandlerManager, configPath string) tea.Cmd {
	return func() tea.Msg {
		bs, err := mgr.ListBindings(context.Background())
		if err != nil {
			return loadedMsg{err: err}
		}
		return loadedMsg{items: bs, expect: loadExpectations(configPath)}
	}
}

// loadExpectations 把配置文件转成 uti -> 期望 bundle id 的映射（只在 tea.Cmd 中调用）。
func loadExpectations(configPath string) map[string]string {
	out := map[string]string{}
	if configPath == "" {
		return out
	}
	cfg, err := config.Load(configPath)
	if err != nil || cfg.Validate() != nil {
		return out
	}
	for _, e := range cfg.Handlers {
		kind, ok := domain.ParseTargetKind(e.Type)
		if !ok {
			continue
		}
		switch kind {
		case domain.KindUTI:
			out[strings.TrimPrefix(e.Value, ".")] = e.App
		case domain.KindExtension:
			if uti, err := platform.UTIForExtension(strings.TrimPrefix(e.Value, ".")); err == nil {
				out[uti] = e.App
			}
		case domain.KindURLScheme:
			// ListBindings 目前只产出 UTI 绑定，TUI 不展示 scheme 行；这里保留键以便未来扩展。
			out["scheme:"+e.Value] = e.App
		}
	}
	return out
}

func loadCandidates(mgr platform.HandlerManager, t domain.Target) tea.Cmd {
	return func() tea.Msg {
		apps, err := mgr.Candidates(context.Background(), t)
		return candidatesMsg{target: t, apps: apps, err: err}
	}
}

func applySet(mgr platform.HandlerManager, t domain.Target, app domain.App) tea.Cmd {
	return func() tea.Msg {
		res := engine.Applier{Mgr: mgr}.ApplyOne(context.Background(),
			domain.Change{Target: t, After: app}, engine.ApplyOptions{Verify: true})
		return setDoneMsg{target: t, app: app, res: res}
	}
}

func (m Model) current() (domain.Binding, bool) {
	if m.cursor < 0 || m.cursor >= len(m.items) {
		return domain.Binding{}, false
	}
	return m.items[m.cursor], true
}

func (m *Model) sortAndFilter() {
	ext := func(b domain.Binding) string {
		if len(b.Extensions) > 0 {
			return b.Extensions[0]
		}
		return ""
	}
	sort.SliceStable(m.all, func(i, j int) bool {
		ei, ej := ext(m.all[i]), ext(m.all[j])
		if (ei == "") != (ej == "") {
			return ei != ""
		}
		if ei != ej {
			return ei < ej
		}
		return m.all[i].UTI < m.all[j].UTI
	})
	m.applyFilter()
}

func (m *Model) applyFilter() {
	q := strings.ToLower(strings.TrimSpace(m.query))
	if q == "" {
		m.items = m.all
	} else {
		out := make([]domain.Binding, 0, len(m.all))
		for _, b := range m.all {
			if bindingMatches(b, q) {
				out = append(out, b)
			}
		}
		m.items = out
	}
	if m.cursor >= len(m.items) {
		m.cursor = len(m.items) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.offset > len(m.items) {
		m.offset = len(m.items)
	}
	m.ensureVisible()
}

func bindingMatches(b domain.Binding, q string) bool {
	if strings.Contains(strings.ToLower(b.UTI), q) ||
		strings.Contains(strings.ToLower(b.BundleID), q) ||
		strings.Contains(strings.ToLower(b.AppName), q) ||
		strings.Contains(strings.ToLower(b.Value), q) {
		return true
	}
	for _, e := range b.Extensions {
		if strings.Contains(strings.ToLower(e), q) {
			return true
		}
	}
	return false
}

// expectedFor 返回某条绑定在配置里的期望 bundle id。
func (m Model) expectedFor(b domain.Binding) (string, bool) {
	app, ok := m.expect[b.UTI]
	return app, ok
}

// visibleRows 是列表区能放的行数：总高度减去固定开销（标题/空行/表头 + footer 5 行 + 搜索行）。
func (m Model) visibleRows() int {
	overhead := 8
	if m.hasSearchLine() {
		overhead++
	}
	rows := m.height - overhead
	if rows < 1 {
		rows = 1
	}
	return rows
}

func (m Model) hasSearchLine() bool {
	return m.mode == modeSearch || m.query != ""
}

// applyCandFilter 按 candQuery 过滤候选应用（匹配名称 / bundle id / 路径）。
func (m *Model) applyCandFilter() {
	q := strings.ToLower(strings.TrimSpace(m.candQuery))
	if q == "" {
		m.candView = m.candidates
	} else {
		out := make([]domain.App, 0, len(m.candidates))
		for _, a := range m.candidates {
			if strings.Contains(strings.ToLower(a.Name), q) ||
				strings.Contains(strings.ToLower(a.BundleID), q) ||
				strings.Contains(strings.ToLower(a.Path), q) {
				out = append(out, a)
			}
		}
		m.candView = out
	}
	if m.candCursor >= len(m.candView) {
		m.candCursor = len(m.candView) - 1
	}
	if m.candCursor < 0 {
		m.candCursor = 0
	}
}

func (m *Model) ensureVisible() {
	rows := m.visibleRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}
