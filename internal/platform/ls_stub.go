//go:build !darwin || !cgo

package platform

import (
	"context"
	"fmt"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

type stubManager struct{}

// NewManager 在非 darwin / 无 cgo 环境下返回不可用实现。
func NewManager(opts Options) HandlerManager { return stubManager{} }

func (stubManager) Capabilities(ctx context.Context) (Capabilities, error) {
	return Capabilities{EnumerateMode: ModeConfigOnly}, nil
}

func (stubManager) ListBindings(ctx context.Context) ([]domain.Binding, error) {
	return nil, fmt.Errorf("%w: 只读枚举需要 macOS + cgo", ErrUnsupported)
}

func (stubManager) Get(ctx context.Context, t domain.Target) (domain.Handler, error) {
	return domain.Handler{}, fmt.Errorf("%w: 查询系统关联需要 macOS + cgo", ErrUnsupported)
}

func (stubManager) Candidates(ctx context.Context, t domain.Target) ([]domain.App, error) {
	return nil, fmt.Errorf("%w: 候选应用查询需要 macOS + cgo", ErrUnsupported)
}

func (stubManager) Set(ctx context.Context, t domain.Target, app domain.App) error {
	return fmt.Errorf("%w: 写入需要 macOS + cgo + helper", ErrUnsupported)
}

// UTIForExtension 在非 macOS 环境下不可用。
func UTIForExtension(ext string) (string, error) {
	return "", fmt.Errorf("%w: UTI 解析需要 macOS", ErrUnsupported)
}
