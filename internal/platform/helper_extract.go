package platform

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vinsmoke-sanji59/openwith/internal/helperasset"
)

// lockWaitTimeout 等待其他进程释放释放锁的最长时间。
const lockWaitTimeout = 10 * time.Second

// cacheBase 是释放内嵌 helper 的根目录（可用 OPENWITH_CACHE_DIR 覆盖，测试用）。
func cacheBase() string {
	if d := os.Getenv("OPENWITH_CACHE_DIR"); d != "" {
		return d
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "Library", "Caches", "openwith")
	}
	return filepath.Join(os.TempDir(), "openwith")
}

// embeddedHelper 把内嵌的 OpenWithHelper.app 释放到缓存目录并返回其可执行文件路径。
func embeddedHelper() (string, error) {
	if !helperasset.Available() {
		return "", os.ErrNotExist
	}
	return extractEmbeddedHelper(cacheBase())
}

func helperExePath(finalDir string) string {
	return filepath.Join(finalDir, filepath.FromSlash(helperasset.ExecRel))
}

// embedHashPath 是缓存校验文件，放在 .app 外面（bundle 根目录出现额外文件会导致
// codesign --verify --strict 报 unsealed contents in bundle root）。
func embedHashPath(baseDir string) string {
	return filepath.Join(baseDir, ".openwith-helper.embed-hash")
}

// cachedHelperOK 检查缓存是否可用：哈希标注与当前内嵌内容一致且可执行文件存在。
func cachedHelperOK(baseDir, finalDir string) bool {
	b, err := os.ReadFile(embedHashPath(baseDir))
	if err != nil || strings.TrimSpace(string(b)) != helperasset.Hash() {
		return false
	}
	st, err := os.Stat(helperExePath(finalDir))
	return err == nil && !st.IsDir()
}

// extractEmbeddedHelper 按内容哈希幂等地释放内嵌 helper。
// 进程内/进程间都用 flock 互斥，先写唯一临时目录再持锁替换，避免并发互相删目录。
func extractEmbeddedHelper(baseDir string) (string, error) {
	finalDir := filepath.Join(baseDir, helperasset.Root)
	exe := helperExePath(finalDir)

	// 快路径：无需加锁
	if cachedHelperOK(baseDir, finalDir) {
		return exe, nil
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return "", err
	}

	lock, ok, err := acquireFileLock(filepath.Join(baseDir, ".extract.lock"), lockWaitTimeout)
	if err != nil {
		return "", err
	}
	if !ok {
		// 等锁超时：通常另一个进程已经释放好了，再确认一次
		if cachedHelperOK(baseDir, finalDir) {
			return exe, nil
		}
		return "", errors.New("timeout waiting for helper extract lock")
	}
	defer lock.Release()

	// 拿到锁后再查一遍（上一个持锁者可能刚写完）
	if cachedHelperOK(baseDir, finalDir) {
		return exe, nil
	}

	tmp, err := os.MkdirTemp(baseDir, ".tmp-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)

	hash := helperasset.Hash()
	root := helperasset.Root
	err = fs.WalkDir(helperasset.FS(), root, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, root), "/")
		target := filepath.Join(tmp, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		f, err := helperasset.FS().Open(p)
		if err != nil {
			return err
		}
		data, rerr := io.ReadAll(f)
		_ = f.Close()
		if rerr != nil {
			return rerr
		}
		mode := os.FileMode(0o644)
		if p == root+"/"+helperasset.ExecRel {
			mode = 0o755
		}
		if err := os.WriteFile(target, data, mode); err != nil {
			return err
		}
		if mode == 0o755 {
			_ = os.Chmod(target, 0o755)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	// 持锁状态下替换：先移走旧目录再 rename（rename 到非空目录会失败）
	if err := os.RemoveAll(finalDir); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, finalDir); err != nil {
		return "", err
	}
	// 哈希标注写在 .app 外面，避免破坏 bundle 签名校验
	if err := os.WriteFile(embedHashPath(baseDir), []byte(hash), 0o644); err != nil {
		return "", err
	}
	return exe, nil
}
