package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

// SupportedVersion 是当前支持的配置版本。未知版本只允许 validate。
const SupportedVersion = 2

type Defaults struct {
	RequireConfirm   bool `yaml:"require_confirm" json:"require_confirm"`
	StopOnDenied     bool `yaml:"stop_on_denied" json:"stop_on_denied"`
	VerifyAfterApply bool `yaml:"verify_after_apply" json:"verify_after_apply"`
}

type Entry struct {
	Type  string `yaml:"type" json:"type"`
	Value string `yaml:"value" json:"value"`
	App   string `yaml:"app" json:"app"`
}

type Config struct {
	Version  int      `yaml:"version" json:"version"`
	Defaults Defaults `yaml:"defaults" json:"defaults"`
	Handlers []Entry  `yaml:"handlers" json:"handlers"`
}

func DefaultsDefault() Defaults {
	return Defaults{RequireConfirm: true, StopOnDenied: true, VerifyAfterApply: true}
}

// Path 按顺序查找配置文件：$OPENWITH_CONFIG → XDG → ~/.config → Application Support。
func Path() string {
	if p := os.Getenv("OPENWITH_CONFIG"); p != "" {
		return p
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "openwith", "config.yaml")
	}
	if home, err := os.UserHomeDir(); err == nil {
		xdg := filepath.Join(home, ".config", "openwith", "config.yaml")
		if _, err := os.Stat(xdg); err == nil {
			return xdg
		}
		return filepath.Join(home, "Library", "Application Support", "openwith", "config.yaml")
	}
	return "config.yaml"
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

func Parse(data []byte) (*Config, error) {
	// 先预置默认值：yaml.v3 只覆盖出现的键，
	// 这样 defaults: {stop_on_denied: false} 不会把其余字段一起冲成零值。
	c := Config{Defaults: DefaultsDefault()}
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(false)
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("解析 YAML 失败: %w", err)
	}
	return &c, nil
}

// Validate 只做与系统状态无关的结构校验。
func (c *Config) Validate() error {
	if c.Version == 0 {
		return errors.New("缺少 version 字段")
	}
	if c.Version != SupportedVersion {
		return fmt.Errorf("不支持的配置版本 %d（当前支持 %d）", c.Version, SupportedVersion)
	}
	seen := map[string]int{}
	for i, e := range c.Handlers {
		kind, ok := domain.ParseTargetKind(e.Type)
		if !ok {
			return fmt.Errorf("handlers[%d]: 未知 type %q", i, e.Type)
		}
		t := domain.Target{Kind: kind, Value: strings.TrimPrefix(e.Value, ".")}
		if !t.Valid() {
			return fmt.Errorf("handlers[%d]: 非法 value %q", i, e.Value)
		}
		if e.App == "" {
			return fmt.Errorf("handlers[%d]: 缺少 app", i)
		}
		key := string(kind) + ":" + t.Value
		if prev, dup := seen[key]; dup {
			return fmt.Errorf("handlers[%d] 与 handlers[%d] 重复声明 %s", i, prev, key)
		}
		seen[key] = i
	}
	return nil
}

func (c *Config) Targets() ([]domain.Target, error) {
	out := make([]domain.Target, 0, len(c.Handlers))
	for i, e := range c.Handlers {
		kind, ok := domain.ParseTargetKind(e.Type)
		if !ok {
			return nil, fmt.Errorf("handlers[%d]: 未知 type %q", i, e.Type)
		}
		t := domain.Target{Kind: kind, Value: strings.TrimPrefix(e.Value, ".")}
		out = append(out, t)
	}
	return out, nil
}

// Write 以 0600 权限原子写入配置文件。
func Write(path string, c *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.yaml")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func Example() *Config {
	return &Config{
		Version:  SupportedVersion,
		Defaults: DefaultsDefault(),
		Handlers: []Entry{
			{Type: "extension", Value: "md", App: "com.microsoft.VSCode"},
			{Type: "uti", Value: "public.json", App: "com.apple.dt.Xcode"},
		},
	}
}
