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

	"github.com/guanzilan/openwith/internal/domain"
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
	path string
	mu   sync.Mutex
}

func newHelperClient(explicit string) (*helperClient, error) {
	p := explicit
	if p == "" {
		p = os.Getenv("OPENWITH_HELPER")
	}
	if p == "" {
		p = discoverHelper()
	}
	if p == "" {
		return nil, errors.New("helper not found")
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return nil, fmt.Errorf("helper not executable: %s", p)
	}
	return &helperClient{path: p}, nil
}

// discoverHelper 按顺序查找 helper 可执行文件。
func discoverHelper() string {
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

	// 不用 CommandContext：先按协议关 stdin 让 helper 收尾，宽限期后再强制结束，
	// 避免 SIGKILL 截断「已提交给系统」的写入。
	cmd := exec.Command(h.path)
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
