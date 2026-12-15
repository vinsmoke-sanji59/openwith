package tui

// hint 是底部提示栏的一项：按键 + 一句话说明。
type hint struct {
	key  string
	desc string
}

// 列表页只展示最常用的 5 个键，其余收进 ? 帮助面板（新手不至于一眼看到十个键发懵）。
var listHints = []hint{
	{"↑↓", "移动"},
	{"/", "搜索"},
	{"Enter", "选择应用"},
	{"?", "帮助"},
	{"q", "退出"},
}

var searchHints = []hint{
	{"输入", "筛选"},
	{"Enter", "确认"},
	{"Esc", "取消"},
}

var candidateHints = []hint{
	{"↑↓", "移动"},
	{"/", "搜索"},
	{"Enter", "应用"},
	{"Esc", "返回"},
}

var helpHints = []hint{
	{"↑↓", "滚动"},
	{"Esc", "返回"},
	{"q", "关闭"},
}

// helpSection 是帮助面板里的一组快捷键。
type helpSection struct {
	title string
	items []([2]string)
}

var helpSections = []helpSection{
	{"导航", [][2]string{
		{"↑ ↓", "移动选择"},
		{"PgUp PgDn", "翻页"},
		{"/", "搜索（列表与候选页都可用；Esc 取消，Enter 保留）"},
		{"r", "重新查询系统状态"},
	}},
	{"修改", [][2]string{
		{"Enter", "打开候选应用列表（可再按 / 搜索），选中后写入"},
		{"d", "查看该类型在配置里的期望值（只读）"},
		{"a", "按配置应用当前项（会触发系统确认框）"},
	}},
	{"其他", [][2]string{
		{"?", "打开/关闭本帮助"},
		{"q", "退出（帮助面板内先关闭帮助；正在写入时会被拦下）"},
		{"Ctrl-C", "强制退出（写入中也可）"},
	}},
	{"提示", [][2]string{
		{"首次", "写入会弹出系统确认框，点「Use …」允许"},
		{"之后", "同一 helper 的写入会静默完成"},
		{"拒绝", "在弹窗点「Keep …」= 本次不生效"},
	}},
}
