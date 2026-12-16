package app

import (
	"strings"
	"testing"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

func TestMatchOnly(t *testing.T) {
	md := domain.Target{Kind: domain.KindExtension, Value: "md"}
	png := domain.Target{Kind: domain.KindExtension, Value: "png"}
	json := domain.Target{Kind: domain.KindUTI, Value: "public.json"}

	cases := []struct {
		pattern string
		target  domain.Target
		want    bool
	}{
		{"", md, true},
		{"md", md, true},
		{".md", md, true},
		{"extension:md", md, true},
		{"*.png", png, true},
		{"*.png", md, false},
		{"public.*", json, true},
		{"png", md, false},
	}
	for _, c := range cases {
		if got := matchOnly(c.pattern, c.target); got != c.want {
			t.Errorf("matchOnly(%q, %v) = %v, want %v", c.pattern, c.target, got, c.want)
		}
	}
}

func TestFilterPlan(t *testing.T) {
	plan := &domain.Plan{
		Changes: []domain.Change{
			{Target: domain.Target{Kind: domain.KindExtension, Value: "md"}},
			{Target: domain.Target{Kind: domain.KindExtension, Value: "png"}},
		},
		Skipped: []domain.Skip{
			{Target: domain.Target{Kind: domain.KindExtension, Value: "png"}, Reason: "test"},
		},
		Warnings: []string{"w"},
	}
	got := filterPlan(plan, "png")
	if len(got.Changes) != 1 || got.Changes[0].Target.Value != "png" {
		t.Fatalf("unexpected changes: %+v", got.Changes)
	}
	if len(got.Skipped) != 1 {
		t.Fatalf("unexpected skips: %+v", got.Skipped)
	}
	joined := strings.Join(got.Warnings, "|")
	if !strings.Contains(joined, "w") {
		t.Errorf("warnings should be preserved, got %v", got.Warnings)
	}
	if !strings.Contains(joined, "将修改 1 项") {
		t.Errorf("warning count should be recomputed, got %v", got.Warnings)
	}
	if len(plan.Changes) != 2 {
		t.Error("original plan mutated")
	}
}
