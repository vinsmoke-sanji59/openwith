package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SnapshotVersion 是快照格式版本，恢复前必须校验。
const SnapshotVersion = 1

// Entry 是单个目标的原始状态。
type Entry struct {
	Target   string `json:"target"` // 例如 extension:md / uti:public.json
	Kind     string `json:"kind"`
	Value    string `json:"value"`
	Handler  string `json:"handler"` // 空串表示「原本没有默认处理程序」
	AppName  string `json:"app_name,omitempty"`
	AppPath  string `json:"app_path,omitempty"`
	Readable bool   `json:"readable"` // false 表示读取失败，恢复时不得猜测
}

// Snapshot 是一次备份。
type Snapshot struct {
	Version int       `json:"version"`
	Created time.Time `json:"created"`
	OS      string    `json:"os"`
	Entries []Entry   `json:"entries"`
}

// DefaultDir 返回备份目录。
func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "backups"
	}
	return filepath.Join(home, "Library", "Application Support", "openwith", "backups")
}

// DefaultPath 按时间生成默认快照文件名。
func DefaultPath(t time.Time) string {
	return filepath.Join(DefaultDir(), t.Format("2006-01-02T15-04-05")+".json")
}

// Validate 校验快照版本与完整性。
func (s *Snapshot) Validate() error {
	if s.Version != SnapshotVersion {
		return fmt.Errorf("不支持的快照版本 %d（当前支持 %d）", s.Version, SnapshotVersion)
	}
	if len(s.Entries) == 0 {
		return fmt.Errorf("快照为空")
	}
	for i, e := range s.Entries {
		if e.Kind == "" || e.Value == "" {
			return fmt.Errorf("entries[%d]: kind/value 缺失", i)
		}
		if e.Target == "" {
			return fmt.Errorf("entries[%d]: target 缺失", i)
		}
	}
	return nil
}

// Save 以 0600 权限写入快照。
func Save(path string, s *Snapshot) error {
	// 先补齐版本与时间，再校验：否则调用方传零值 Snapshot 会被 Validate 拒绝。
	s.Version = SnapshotVersion
	if s.Created.IsZero() {
		s.Created = time.Now()
	}
	if err := s.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".snapshot-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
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
	return os.Rename(name, path)
}

// Load 读取并校验快照。
func Load(path string) (*Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("快照解析失败: %w", err)
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// Restorable 报告该条目能否自动恢复，并给出原因。
func (e Entry) Restorable() (bool, string) {
	if !e.Readable {
		return false, "备份时读取失败，状态未知"
	}
	if e.Handler == "" {
		return false, "原本没有默认处理程序，无法自动恢复"
	}
	return true, ""
}

// ParseTarget 把快照条目还原成 kind/value（不做 domain 依赖）。
func (e Entry) KindValue() (string, string) {
	return strings.ToLower(e.Kind), strings.TrimPrefix(e.Value, ".")
}
