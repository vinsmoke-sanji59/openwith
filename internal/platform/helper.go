package platform

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/helperasset"
)

// ErrDenied 表示用户在系统确认框中拒绝（-128 userCanceledErr）。
var ErrDenied = errors.New("user denied")

// ErrConsentTimeout 表示系统确认框在超时前没有结果。
var ErrConsentTimeout = errors.New("consent timeout")

// Options 控制 HandlerManager 的构造。
type Options struct {
	// HelperPath 是 helper 可执行文件路径；为空时自动查找。
	HelperPath string
	// DisableWrite 强制只读模式。
	DisableWrite bool
}

type helperReq struct {
	ID    int    `json:"id"`
	Op    string `json:"op"`
	Kind  string `json:"kind,omitempty"`
	Value string `json:"value,omitempty"`
	App   string `json:"app,omitempty"`
}

type helperResp struct {
	ID     int    `json:"id"`
	OK     bool   `json:"ok"`
	Code   int    `json:"code,omitempty"`
	Reason string `json:"reason,omitempty"`
	Error  string `json:"error,omitempty"`
}

type helperClient struct {
	// path 为外部 helper 路径；为空且 embedded 为 true 表示使用内嵌 helper（首次写入时才释放）。
	path     string
	embedded bool
	mu       sync.Mutex
}

func newHelperClient(explicit string) (*helperClient, error) {
	p := explicit
	if p == "" {
		p = os.Getenv("OPENWITH_HELPER")
	}
	if p == "" {
		p = discoverExternalHelper()
	}
	if p != "" {
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return nil, fmt.Errorf("helper not executable: %s", p)
		}
		return &helperClient{path: p}, nil
	}
	// 没有外部 helper：如果构建时嵌入了，就走延迟释放（只读命令不产生磁盘写副作用）
	if helperasset.Available() {
		return &helperClient{embedded: true}, nil
	}
	return nil, errors.New("helper not found")
}

// displayPath 用于 doctor 展示：外部路径 / 已释放的缓存路径 / 内嵌说明。
// 只读探测缓存，不触发释放。
func (h *helperClient) displayPath() string {
	h.mu.Lock()
	p := h.path
	h.mu.Unlock()
	if p != "" {
		return p
	}
	base := cacheBase()
	final := filepath.Join(base, helperasset.Root)
	if cachedHelperOK(base, final) {
		return helperExePath(final)
	}
	return "内嵌（首次写入时释放到 " + base + "）"
}

// resolvePath 在真正写入前解析可执行文件路径：内嵌模式在此才释放 helper。
// 调用方需已持有 h.mu。
func (h *helperClient) resolvePathLocked() (string, error) {
	if h.path != "" {
		return h.path, nil
	}
	if !h.embedded {
		return "", errors.New("helper not available")
	}
	p, err := embeddedHelper()
	if err != nil {
		return "", fmt.Errorf("释放内嵌 helper 失败: %w", err)
	}
	h.path = p
	return p, nil
}

// discoverExternalHelper 只在外部位置找 helper（不做内嵌释放）。
func discoverExternalHelper() string {
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "helper", "OpenWithHelper.app", "Contents", "MacOS", "OpenWithHelper"),
			filepath.Join(dir, "OpenWithHelper.app", "Contents", "MacOS", "OpenWithHelper"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "helper", "OpenWithHelper.app", "Contents", "MacOS", "OpenWithHelper"),
			filepath.Join(wd, "build", "OpenWithHelper.app", "Contents", "MacOS", "OpenWithHelper"),
		)
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// Set 发起一次写入；helper 会触发系统确认框。
func (h *helperClient) Set(ctx context.Context, kind, value, bundleID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	path, err := h.resolvePathLocked()
	if err != nil {
		return err
	}
	// 不用 CommandContext：先按协议关 stdin 让 helper 收尾，宽限期后再强制结束，
	// 避免 SIGKILL 截断「已提交给系统」的写入。
	cmd := exec.Command(path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return ErrConsentTimeout
		}
		return err
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	}()

	req := helperReq{ID: 1, Op: "set", Kind: kind, Value: value, App: bundleID}
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := stdin.Write(append(payload, '\n')); err != nil {
		if ctx.Err() != nil {
			return ErrConsentTimeout
		}
		return fmt.Errorf("helper: write: %w", err)
	}

	type readResult struct {
		line string
		err  error
	}
	ch := make(chan readResult, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
		if sc.Scan() {
			ch <- readResult{line: sc.Text()}
			return
		}
		if err := sc.Err(); err != nil {
			ch <- readResult{err: err}
			return
		}
		ch <- readResult{err: errors.New("helper closed stdout")}
	}()

	select {
	case <-ctx.Done():
		// 协议约定：关闭 stdin 让 helper 收尾，2s 宽限后才强杀。
		_ = stdin.Close()
		select {
		case <-ch:
		case <-time.After(2 * time.Second):
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
		}
		return ErrConsentTimeout
	case r := <-ch:
		if r.err != nil {
			return fmt.Errorf("helper: %w", r.err)
		}
		var resp helperResp
		if err := json.Unmarshal([]byte(r.line), &resp); err != nil {
			return fmt.Errorf("helper: bad response %q", r.line)
		}
		if resp.OK {
			return nil
		}
		switch {
		case resp.Code == -128 || resp.Reason == "userCanceled":
			return ErrDenied
		case resp.Reason == "timeout":
			return ErrConsentTimeout
		default:
			msg := resp.Error
			if msg == "" {
				msg = resp.Reason
			}
			return fmt.Errorf("helper set failed: %s", msg)
		}
	}
}

// defaultConsentTimeout 是等待系统确认框的时间（实测弹窗 7~11s 自动消失）。
const defaultConsentTimeout = 60 * time.Second

// WithConsentTimeout 给 Set 加上默认超时。
func WithConsentTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, defaultConsentTimeout)
}

var _ = domain.KindUTI
