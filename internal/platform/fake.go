package platform

import (
	"context"
	"sort"
	"sync"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

// FakeManager 是测试与离线调试用的 HandlerManager 实现。
type FakeManager struct {
	mu            sync.Mutex
	Bindings      []domain.Binding
	Handlers      map[string]domain.Handler
	CandidatesMap map[string][]domain.App
	SetErr        error
	SetHook       func(domain.Target, domain.App) error
	Sets          []domain.Target
}

func NewFakeManager() *FakeManager {
	return &FakeManager{
		Handlers:      map[string]domain.Handler{},
		CandidatesMap: map[string][]domain.App{},
	}
}

func (f *FakeManager) Capabilities(ctx context.Context) (Capabilities, error) {
	return Capabilities{OSVersion: "fake", EnumerateMode: ModeConfigOnly, WriteSupported: true}, nil
}

func (f *FakeManager) ListBindings(ctx context.Context) ([]domain.Binding, error) {
	out := make([]domain.Binding, len(f.Bindings))
	copy(out, f.Bindings)
	sort.Slice(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	return out, nil
}

func (f *FakeManager) Get(ctx context.Context, t domain.Target) (domain.Handler, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if h, ok := f.Handlers[t.String()]; ok {
		return h, nil
	}
	return domain.Handler{Target: t, Source: domain.SourceNone}, nil
}

func (f *FakeManager) Candidates(ctx context.Context, t domain.Target) ([]domain.App, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.App(nil), f.CandidatesMap[t.String()]...), nil
}

func (f *FakeManager) Set(ctx context.Context, t domain.Target, app domain.App) error {
	if f.SetErr != nil {
		return f.SetErr
	}
	f.mu.Lock()
	f.Sets = append(f.Sets, t)
	f.Handlers[t.String()] = domain.Handler{Target: t, BundleID: app.BundleID, AppName: app.Name, AppPath: app.Path, Source: domain.SourceUser}
	f.mu.Unlock()
	// SetHook 在写入之后执行，用来模拟「系统返回成功但状态不一致」。
	if f.SetHook != nil {
		return f.SetHook(t, app)
	}
	return nil
}
