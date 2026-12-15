package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseAndValidate(t *testing.T) {
	cfg, err := Parse([]byte(`
version: 2
handlers:
  - type: extension
    value: md
    app: com.microsoft.VSCode
  - type: uti
    value: public.json
    app: com.apple.dt.Xcode
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	targets, err := cfg.Targets()
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 || targets[0].Value != "md" || targets[1].Value != "public.json" {
		t.Fatalf("unexpected targets: %+v", targets)
	}
	if !cfg.Defaults.StopOnDenied {
		t.Error("defaults not applied")
	}
}

func TestValidateRejectsDuplicate(t *testing.T) {
	cfg, err := Parse([]byte(`
version: 2
handlers:
  - {type: extension, value: md, app: a.b}
  - {type: extension, value: md, app: a.b}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestValidateRejectsVersion(t *testing.T) {
	cfg, _ := Parse([]byte("version: 9\nhandlers: []\n"))
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected version error")
	}
}

func TestWriteRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := Write(path, Example()); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("perm = %v, want 0600", st.Mode().Perm())
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Handlers) != len(Example().Handlers) {
		t.Errorf("round trip lost handlers")
	}
}

func TestPartialDefaultsNotClobbered(t *testing.T) {
	cfg, err := Parse([]byte(`
version: 2
defaults:
  stop_on_denied: false
handlers: []
`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Defaults.StopOnDenied {
		t.Error("显式 stop_on_denied: false 被覆盖成 true")
	}
	if !cfg.Defaults.RequireConfirm {
		t.Error("未声明的 require_confirm 应保持默认 true")
	}
	if !cfg.Defaults.VerifyAfterApply {
		t.Error("未声明的 verify_after_apply 应保持默认 true")
	}
}
