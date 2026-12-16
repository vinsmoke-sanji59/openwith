package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinsmoke-sanji59/openwith/internal/platform"
)

// Run 启动 TUI（备用屏幕，Ctrl-C / q 退出）。
func Run(ctx context.Context, mgr platform.HandlerManager, configPath string) error {
	m := NewModel(mgr, configPath)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx))
	_, err := p.Run()
	return err
}
