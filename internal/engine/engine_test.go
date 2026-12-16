package engine

import (
	"context"
	"testing"

	"github.com/vinsmoke-sanji59/openwith/internal/config"
	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/platform"
)

func testConfig() *config.Config {
	return &config.Config{
		Version:  config.SupportedVersion,
		Defaults: config.DefaultsDefault(),
		Handlers: []config.Entry{
			{Type: "extension", Value: "md", App: "com.microsoft.VSCode"},
			{Type: "extension", Value: "txt", App: "com.apple.TextEdit"},
		},
	}
}

func TestPlannerSkipsAlreadySynced(t *testing.T) {
	fake := platform.NewFakeManager()
	fake.Handlers["extension:md"] = domain.Handler{Target: domain.Target{Kind: domain.KindExtension, Value: "md"}, BundleID: "com.microsoft.VSCode"}
	fake.Handlers["extension:txt"] = domain.Handler{Target: domain.Target{Kind: domain.KindExtension, Value: "txt"}, BundleID: "com.apple.TextEdit"}
	fake.CandidatesMap["extension:md"] = []domain.App{{BundleID: "com.microsoft.VSCode"}}
	fake.CandidatesMap["extension:txt"] = []domain.App{{BundleID: "com.apple.TextEdit"}}

	plan, err := Planner{Mgr: fake}.Build(context.Background(), testConfig(), PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Empty() {
		t.Fatalf("expected empty plan, got %+v", plan.Changes)
	}
	if len(plan.Skipped) != 0 {
		t.Fatalf("unexpected skips: %+v", plan.Skipped)
	}
}

func TestPlannerRejectsUnknownCandidate(t *testing.T) {
	fake := platform.NewFakeManager()
	fake.CandidatesMap["extension:md"] = []domain.App{{BundleID: "com.apple.TextEdit"}}
	fake.CandidatesMap["extension:txt"] = []domain.App{{BundleID: "com.apple.TextEdit"}}

	plan, err := Planner{Mgr: fake}.Build(context.Background(), testConfig(), PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 1 || plan.Changes[0].Target.Value != "txt" {
		t.Fatalf("unexpected changes: %+v", plan.Changes)
	}
	if len(plan.Skipped) != 1 {
		t.Fatalf("expected 1 skip, got %+v", plan.Skipped)
	}
	if len(plan.Warnings) == 0 {
		t.Error("expected consent warning")
	}
}

func TestPlannerForce(t *testing.T) {
	fake := platform.NewFakeManager()
	plan, err := Planner{Mgr: fake}.Build(context.Background(), testConfig(), PlanOptions{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 2 {
		t.Fatalf("expected 2 changes, got %d", len(plan.Changes))
	}
}

func TestApplierOutcomes(t *testing.T) {
	cases := []struct {
		name   string
		setErr error
		mutate func(*platform.FakeManager)
		want   domain.Outcome
	}{
		{name: "verified", setErr: nil, want: domain.OutcomeAppliedVerified},
		{name: "denied", setErr: platform.ErrDenied, want: domain.OutcomeDenied},
		{name: "timeout", setErr: platform.ErrConsentTimeout, want: domain.OutcomeTimeout},
		{
			name:   "unverified",
			setErr: nil,
			mutate: func(f *platform.FakeManager) {
				// 系统返回成功但读回不变：模拟另一个进程改回去
				f.SetHook = func(t domain.Target, a domain.App) error {
					f.Handlers[t.String()] = domain.Handler{Target: t, BundleID: "someone.else"}
					return nil
				}
			},
			want: domain.OutcomeAppliedUnverified,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := platform.NewFakeManager()
			fake.SetErr = c.setErr
			if c.mutate != nil {
				c.mutate(fake)
			}
			plan := &domain.Plan{Changes: []domain.Change{{
				Target: domain.Target{Kind: domain.KindExtension, Value: "md"},
				Before: domain.Handler{},
				After:  domain.App{BundleID: "com.microsoft.VSCode"},
			}}}
			res := Applier{Mgr: fake}.Apply(context.Background(), plan, ApplyOptions{Verify: true}, nil)
			if len(res) != 1 {
				t.Fatalf("expected 1 result, got %d", len(res))
			}
			if res[0].Outcome != c.want {
				t.Fatalf("outcome = %s, want %s", res[0].Outcome, c.want)
			}
		})
	}
}

func TestApplierTimeoutButApplied(t *testing.T) {
	// helper 超时返回，但系统实际已完成修改：结果应为 applied-verified，而不是 timeout。
	fake := platform.NewFakeManager()
	fake.SetErr = platform.ErrConsentTimeout
	fake.SetHook = nil
	// 直接构造「系统已生效」的状态
	fake.Handlers["extension:md"] = domain.Handler{Target: domain.Target{Kind: domain.KindExtension, Value: "md"}, BundleID: "com.microsoft.VSCode"}
	plan := &domain.Plan{Changes: []domain.Change{{
		Target: domain.Target{Kind: domain.KindExtension, Value: "md"},
		After:  domain.App{BundleID: "com.microsoft.VSCode"},
	}}}
	res := Applier{Mgr: fake}.Apply(context.Background(), plan, ApplyOptions{Verify: true}, nil)
	if res[0].Outcome != domain.OutcomeAppliedVerified {
		t.Fatalf("outcome = %s, want applied-verified", res[0].Outcome)
	}
}

func TestApplierStopsOnDenied(t *testing.T) {
	fake := platform.NewFakeManager()
	fake.SetErr = platform.ErrDenied
	plan := &domain.Plan{Changes: []domain.Change{
		{Target: domain.Target{Kind: domain.KindExtension, Value: "a"}, After: domain.App{BundleID: "x"}},
		{Target: domain.Target{Kind: domain.KindExtension, Value: "b"}, After: domain.App{BundleID: "y"}},
	}}
	res := Applier{Mgr: fake}.Apply(context.Background(), plan, ApplyOptions{StopOnDenied: true}, nil)
	if len(res) != 2 {
		t.Fatalf("expected 2 results, got %d", len(res))
	}
	if res[0].Outcome != domain.OutcomeDenied || res[1].Outcome != domain.OutcomeSkipped {
		t.Fatalf("unexpected outcomes: %s / %s", res[0].Outcome, res[1].Outcome)
	}
}

func TestApplierContextCanceled(t *testing.T) {
	fake := platform.NewFakeManager()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	plan := &domain.Plan{Changes: []domain.Change{
		{Target: domain.Target{Kind: domain.KindExtension, Value: "a"}, After: domain.App{BundleID: "x"}},
		{Target: domain.Target{Kind: domain.KindExtension, Value: "b"}, After: domain.App{BundleID: "y"}},
	}}
	res := Applier{Mgr: fake}.Apply(ctx, plan, ApplyOptions{Verify: true}, nil)
	if len(res) != 2 {
		t.Fatalf("expected 2 results, got %d", len(res))
	}
	for _, r := range res {
		if r.Outcome != domain.OutcomeSkipped {
			t.Fatalf("expected all skipped, got %s", r.Outcome)
		}
	}
	if len(fake.Sets) != 0 {
		t.Fatalf("no write should happen after cancel, got %d", len(fake.Sets))
	}
}

func TestApplierPartialCancel(t *testing.T) {
	fake := platform.NewFakeManager()
	ctx, cancel := context.WithCancel(context.Background())
	fake.SetHook = func(t2 domain.Target, a domain.App) error {
		cancel() // 第一次写入后中断
		return nil
	}
	plan := &domain.Plan{Changes: []domain.Change{
		{Target: domain.Target{Kind: domain.KindExtension, Value: "a"}, After: domain.App{BundleID: "x"}},
		{Target: domain.Target{Kind: domain.KindExtension, Value: "b"}, After: domain.App{BundleID: "y"}},
	}}
	res := Applier{Mgr: fake}.Apply(ctx, plan, ApplyOptions{Verify: true}, nil)
	if len(res) != 2 {
		t.Fatalf("expected 2 results, got %d", len(res))
	}
	if res[0].Outcome != domain.OutcomeAppliedVerified {
		t.Fatalf("first should be applied, got %s", res[0].Outcome)
	}
	if res[1].Outcome != domain.OutcomeSkipped {
		t.Fatalf("second should be skipped, got %s", res[1].Outcome)
	}
}

func TestPlannerSkipsSensitiveScheme(t *testing.T) {
	fake := platform.NewFakeManager()
	cfg := &config.Config{
		Version:  config.SupportedVersion,
		Defaults: config.DefaultsDefault(),
		Handlers: []config.Entry{
			{Type: "url_scheme", Value: "https", App: "com.google.Chrome"},
		},
	}
	plan, err := Planner{Mgr: fake}.Build(context.Background(), cfg, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 0 || len(plan.Skipped) != 1 {
		t.Fatalf("敏感 scheme 应被默认跳过，got changes=%d skipped=%d", len(plan.Changes), len(plan.Skipped))
	}

	forced, err := Planner{Mgr: fake}.Build(context.Background(), cfg, PlanOptions{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(forced.Changes) != 1 {
		t.Fatalf("--force 应放行，got %d", len(forced.Changes))
	}
}
