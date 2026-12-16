package platform

import (
	"context"
	"errors"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

// EnumerateMode 说明当前使用的枚举来源。
type EnumerateMode string

const (
	ModePrivateUTI    EnumerateMode = "uti-private"
	ModeLsregisterDmp EnumerateMode = "lsregister-dump"
	ModeConfigOnly    EnumerateMode = "config-only"
)

// Capabilities 是本机能力探测结果。
type Capabilities struct {
	OSVersion      string
	EnumerateMode  EnumerateMode
	WriteSupported bool
	HelperPath     string
	HelperErr      string
	RoleWritable   bool
}

// ErrUnsupported 表示该操作在此环境/目标上不受支持。
var ErrUnsupported = errors.New("unsupported")

// HandlerManager 是所有系统调用的唯一入口。
type HandlerManager interface {
	Capabilities(ctx context.Context) (Capabilities, error)
	ListBindings(ctx context.Context) ([]domain.Binding, error)
	Get(ctx context.Context, t domain.Target) (domain.Handler, error)
	Candidates(ctx context.Context, t domain.Target) ([]domain.App, error)
	Set(ctx context.Context, t domain.Target, app domain.App) error
}
