package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinsmoke-sanji59/openwith/internal/helperasset"
)

func requireEmbedded(t *testing.T) {
	t.Helper()
	if !helperasset.Available() {
		t.Skip("未构建 helper（make helper 后才有内嵌产物）")
	}
}

func TestExtractEmbeddedHelperIdempotent(t *testing.T) {
	requireEmbedded(t)
	base := t.TempDir()
	exe, err := extractEmbeddedHelper(base)
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(exe)
	if err != nil || st.IsDir() {
		t.Fatalf("释放后的可执行文件不存在: %v", err)
	}
	if st.Mode().Perm()&0o111 == 0 {
		t.Errorf("可执行位缺失: %v", st.Mode())
	}
	finalDir := filepath.Join(base, helperasset.Root)
	// 哈希标注必须在 .app 外面（bundle 根目录多文件会破坏 codesign）
	if _, err := os.Stat(filepath.Join(finalDir, ".embed-hash")); err == nil {
		t.Error("哈希标注不应写进 .app 根目录")
	}
	b, err := os.ReadFile(embedHashPath(base))
	if err != nil || strings.TrimSpace(string(b)) != helperasset.Hash() {
		t.Fatalf("哈希标注不对: %q (%v)", string(b), err)
	}

	// 幂等
	exe2, err := extractEmbeddedHelper(base)
	if err != nil || exe2 != exe {
		t.Errorf("重复释放应幂等: %q vs %q (%v)", exe, exe2, err)
	}

	// 缓存过期 → 重新释放并刷新标注
	if err := os.WriteFile(embedHashPath(base), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe3, err := extractEmbeddedHelper(base)
	if err != nil || exe3 != exe {
		t.Errorf("重新释放失败: %q (%v)", exe3, err)
	}
	if b, _ := os.ReadFile(embedHashPath(base)); strings.TrimSpace(string(b)) != helperasset.Hash() {
		t.Errorf("哈希标注未刷新: %q", string(b))
	}
}

func TestExtractedAppKeepsSignature(t *testing.T) {
	requireEmbedded(t)
	if _, err := exec.LookPath("codesign"); err != nil {
		t.Skip("codesign 不可用")
	}
	base := t.TempDir()
	exe, err := extractEmbeddedHelper(base)
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe))) // .../OpenWithHelper.app
	// all: 前缀保证 _CodeSignature/CodeResources 也被嵌入并释放
	if _, err := os.Stat(filepath.Join(app, "Contents", "_CodeSignature", "CodeResources")); err != nil {
		t.Fatalf("释放后的 .app 缺少 CodeResources（go:embed 是否漏了 all: 前缀？）: %v", err)
	}
	out, err := exec.Command("codesign", "--verify", "--strict", app).CombinedOutput()
	if err != nil {
		t.Fatalf("释放后的 .app 未通过 codesign --verify --strict: %v\n%s", err, out)
	}
}

func TestExtractEmbeddedHelperConcurrent(t *testing.T) {
	requireEmbedded(t)
	base := t.TempDir()
	const n = 8
	results := make([]string, n)
	errs := make([]error, n)
	done := make(chan struct{}, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer func() { done <- struct{}{} }()
			results[i], errs[i] = extractEmbeddedHelper(base)
		}(i)
	}
	for i := 0; i < n; i++ {
		<-done
	}
	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Errorf("goroutine %d: %v", i, errs[i])
			continue
		}
		if results[i] != results[0] {
			t.Errorf("路径不一致: %q vs %q", results[i], results[0])
		}
	}
	if _, err := os.Stat(results[0]); err != nil {
		t.Errorf("并发释放后产物不可用: %v", err)
	}
	// 只剩 .app、哈希标注与常驻 flock 锁文件（临时目录应已清理）
	entries, _ := os.ReadDir(base)
	if len(entries) != 3 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("baseDir 应只剩 .app、哈希标注与 .extract.lock, got %v", names)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Errorf("临时目录未清理: %s", e.Name())
		}
	}
}

func TestHelperFileLockTimeoutAndRelease(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, ".extract.lock")

	l1, ok, err := acquireFileLock(lockPath, time.Second)
	if err != nil || !ok {
		t.Fatalf("首次拿锁失败: ok=%v err=%v", ok, err)
	}
	_, ok2, err := acquireFileLock(lockPath, 100*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if ok2 {
		t.Error("锁被占用时不应拿到锁")
	}
	l1.Release()
	l2, ok, err := acquireFileLock(lockPath, time.Second)
	if err != nil || !ok {
		t.Fatalf("释放后应能拿到锁: ok=%v err=%v", ok, err)
	}
	l2.Release()
}

func TestLazyExtractionOnClientResolve(t *testing.T) {
	requireEmbedded(t)
	// 用不存在的子路径，才能发现「只读路径偷偷 MkdirAll 缓存目录」的回归
	cache := filepath.Join(t.TempDir(), "cache")
	t.Setenv("OPENWITH_CACHE_DIR", cache)
	t.Setenv("OPENWITH_HELPER", "")

	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	if err := os.Chdir(empty); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)

	c, err := newHelperClient("")
	if err != nil {
		t.Fatal(err)
	}
	if !c.embedded || c.path != "" {
		t.Fatalf("应走内嵌延迟模式: embedded=%v path=%q", c.embedded, c.path)
	}
	// 构造 client（只读命令的路径）不应触发释放 / 甚至不应创建缓存目录
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Errorf("构造 client 不应创建缓存目录: %v", err)
	}
	// doctor 的展示不触发释放
	_ = c.displayPath()
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Errorf("displayPath 不应创建缓存目录: %v", err)
	}
	// 真正写入前 resolve 才释放
	p, err := c.resolvePathLocked()
	if err != nil || p == "" {
		t.Fatalf("resolvePathLocked: %q %v", p, err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Errorf("释放后路径不可用: %v", err)
	}
	if !strings.HasPrefix(p, cache) {
		t.Errorf("应在缓存目录: %q", p)
	}
	// 第二次 resolve 返回缓存路径
	p2, err := c.resolvePathLocked()
	if err != nil || p2 != p {
		t.Errorf("重复 resolve 应一致: %q vs %q (%v)", p, p2, err)
	}
}

func TestExternalHelperTakesPrecedence(t *testing.T) {
	requireEmbedded(t)
	dir := t.TempDir()
	ext := filepath.Join(dir, "OpenWithHelper")
	if err := os.WriteFile(ext, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// 1) 显式参数
	c, err := newHelperClient(ext)
	if err != nil {
		t.Fatal(err)
	}
	if c.embedded || c.path != ext {
		t.Errorf("显式外部 helper 应优先: embedded=%v path=%q", c.embedded, c.path)
	}
	if got := c.displayPath(); got != ext {
		t.Errorf("displayPath = %q, want %q", got, ext)
	}

	// 2) OPENWITH_HELPER 环境变量
	t.Setenv("OPENWITH_HELPER", ext)
	c, err = newHelperClient("")
	if err != nil {
		t.Fatal(err)
	}
	if c.embedded || c.path != ext {
		t.Errorf("OPENWITH_HELPER 应优先于内嵌: embedded=%v path=%q", c.embedded, c.path)
	}
	t.Setenv("OPENWITH_HELPER", "")

	// 3) cwd 下的 build/OpenWithHelper.app（同目录外部 helper）
	t.Setenv("OPENWITH_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	wd := t.TempDir()
	helperExe := filepath.Join(wd, "build", "OpenWithHelper.app", "Contents", "MacOS", "OpenWithHelper")
	if err := os.MkdirAll(filepath.Dir(helperExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helperExe, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(wd); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	c, err = newHelperClient("")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(helperExe) // macOS /tmp → /private/var 符号链接
	if c.embedded || c.path != want {
		t.Errorf("cwd 外部 helper 应优先于内嵌: embedded=%v path=%q want %q", c.embedded, c.path, want)
	}
}
